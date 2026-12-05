package natsx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/RobertsMJ/simc-cloud/backend/transport/queue"
	"github.com/nats-io/nats.go"
)

// subscribeFlushTimeout bounds the round trip that confirms a subscription. FlushWithContext
// rejects a context without a deadline, and request contexts have none.
const subscribeFlushTimeout = 1 * time.Second

type endReason string

const (
	endContext      endReason = "ctx"
	endDisconnect   endReason = "disconnect"
	endSlowConsumer endReason = "slow_consumer"
	endClosed       endReason = "closed"
	endMalformed    endReason = "malformed"
)

type Subscriber[T any] struct {
	log  *slog.Logger
	conn *nats.Conn
	cfg  *SubscriberConfig
}

func NewSubscriber[T any](log *slog.Logger, conn *nats.Conn, cfg *SubscriberConfig) *Subscriber[T] {
	return &Subscriber[T]{
		log:  log,
		conn: conn,
		cfg:  cfg,
	}
}

func (s *Subscriber[T]) Subscribe(ctx context.Context, key string) (<-chan T, error) {
	if key == "" || !isValidSubjectSuffix(key) {
		return nil, errors.Join(queue.ErrFatal, fmt.Errorf("invalid subject key %q", key))
	}
	if !s.conn.IsConnected() {
		return nil, errors.New("nats not connected")
	}
	connStatus := s.conn.StatusChanged(nats.DISCONNECTED, nats.RECONNECTING, nats.CLOSED)

	subject := s.cfg.Subject + "." + key
	msgs := make(chan *nats.Msg, s.cfg.Buffer)
	sub, err := s.conn.ChanSubscribe(subject, msgs)
	if err != nil {
		s.conn.RemoveStatusListener(connStatus)
		return nil, fmt.Errorf("subscribe %s: %w", subject, err)
	}
	// Without the round trip, Subscribe can return before the server registers interest, and an
	// event published in between is lost to a caller that reads a snapshot next.
	flushCtx, cancel := context.WithTimeout(ctx, subscribeFlushTimeout)
	defer cancel()
	if err := s.conn.FlushWithContext(flushCtx); err != nil {
		_ = sub.Unsubscribe()
		s.conn.RemoveStatusListener(connStatus)
		return nil, fmt.Errorf("confirm subscription %s: %w", subject, err)
	}
	s.log.Debug("subscriber listening", "subject", subject)
	subStatus := sub.StatusChanged(nats.SubscriptionSlowConsumer, nats.SubscriptionClosed)
	out := make(chan T)
	go s.run(ctx, sub, msgs, subStatus, connStatus, out)
	return out, nil

}

func (s *Subscriber[T]) run(
	ctx context.Context,
	sub *nats.Subscription,
	msgs <-chan *nats.Msg,
	subStatus <-chan nats.SubStatus,
	connStatus chan nats.Status,
	out chan<- T,
) {
	reason := s.forward(ctx, msgs, subStatus, connStatus, out)

	if err := sub.Unsubscribe(); err != nil &&
		!errors.Is(err, nats.ErrBadSubscription) &&
		!errors.Is(err, nats.ErrConnectionClosed) {
		s.log.Warn("unsubscribe failed", "subject", sub.Subject, "error", err)
	}
	s.conn.RemoveStatusListener(connStatus)
	s.log.Debug("subscriber ended", "subject", sub.Subject, "reason", reason)
	close(out)
}

// forward copies messages to out until something means the stream might have missed an event.
func (s *Subscriber[T]) forward(
	ctx context.Context,
	msgs <-chan *nats.Msg,
	subStatus <-chan nats.SubStatus,
	connStatus <-chan nats.Status,
	out chan<- T,
) endReason {
	for {
		select {
		case <-ctx.Done():
			return endContext
		case <-connStatus:
			return endDisconnect
		case st, ok := <-subStatus:
			if !ok || st == nats.SubscriptionClosed {
				return endClosed
			}
			return endSlowConsumer
		case msg := <-msgs:
			var evt T
			if err := json.Unmarshal(msg.Data, &evt); err != nil {
				s.log.Error("malformed event", "subject", msg.Subject, "error", err)
				return endMalformed
			}
			select {
			case out <- evt:
			case <-ctx.Done(): // the reader is gone, don't block forever
				return endContext
			}
		}
	}
}
