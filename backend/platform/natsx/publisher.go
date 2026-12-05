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
	"github.com/nats-io/nats.go/jetstream"
)

type Publisher[T any] struct {
	log     *slog.Logger
	js      jetstream.JetStream
	cfg     *PublisherConfig
	metrics publisherMetrics
}

func NewPublisher[T any](log *slog.Logger, cfg *PublisherConfig, js jetstream.JetStream, metrics *Metrics) *Publisher[T] {
	return &Publisher[T]{
		log:     log.With("stream", cfg.StreamName, "subject", cfg.Subject),
		js:      js,
		cfg:     cfg,
		metrics: metrics.forPublisher(cfg),
	}
}

func (p *Publisher[T]) Publish(ctx context.Context, msg T) error {
	start := time.Now()
	err := p.publish(ctx, msg)
	p.metrics.published.WithLabelValues(string(handlerOutcome(err))).Observe(time.Since(start).Seconds())
	return err
}

func (p *Publisher[T]) publish(ctx context.Context, msg T) error {
	data, err := json.Marshal(msg)
	if err != nil {
		p.log.Error("failed to marshal message", "error", err)
		return errors.Join(queue.ErrFatal, fmt.Errorf("failed to marshal message: %w", err))
	}

	var opts []jetstream.PublishOpt
	if m, ok := any(msg).(queue.Identifiable); ok {
		opts = append(opts, jetstream.WithMsgID(m.MessageID()))
	}

	subject := p.cfg.Subject
	if m, ok := any(msg).(queue.SubjectSuffixed); ok {
		suffix := m.SubjectSuffix()
		if !isValidSubjectSuffix(suffix) {
			return errors.Join(queue.ErrFatal, fmt.Errorf("invalid subject suffix: %s", suffix))
		}
		subject += "." + suffix
	}

	ack, err := p.js.Publish(ctx, subject, data, opts...)
	if err != nil {
		p.log.Error("failed to publish message", "error", err)
		if errors.Is(err, nats.ErrMaxPayload) {
			return errors.Join(queue.ErrFatal, err)
		}
		return err
	}

	p.log.Debug("message published", "sequence", ack.Sequence, "duplicate", ack.Duplicate)
	return nil
}
