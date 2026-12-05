//go:build integration

package natsx_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"testing"

	"github.com/RobertsMJ/simc-cloud/backend/platform/natsx"
	"github.com/RobertsMJ/simc-cloud/backend/transport/queue"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/stretchr/testify/suite"
	"github.com/testcontainers/testcontainers-go"
	natstc "github.com/testcontainers/testcontainers-go/modules/nats"
)

const statusBase = "test.status"

type statusEvent struct {
	JobID  string `json:"job_id"`
	Status string `json:"status"`
}

// SubscriberTestSuite publishes through JetStream, as farseer does, to a stream that captures the
// subscriber's subjects: a core subscription must still see those messages.
type SubscriberTestSuite struct {
	suite.Suite

	container *natstc.NATSContainer
	url       string
	pubConn   *nats.Conn
	js        jetstream.JetStream
}

func TestSubscriberTestSuite(t *testing.T) {
	suite.Run(t, new(SubscriberTestSuite))
}

func (s *SubscriberTestSuite) SetupSuite() {
	ctx := context.Background()

	var err error
	s.container, err = natstc.Run(ctx, "nats:2.15.3-alpine")
	s.Require().NoError(err)
	s.url, err = s.container.ConnectionString(ctx)
	s.Require().NoError(err)
	s.pubConn, err = nats.Connect(s.url)
	s.Require().NoError(err)
	s.js, err = jetstream.New(s.pubConn)
	s.Require().NoError(err)
	_, err = s.js.CreateStream(ctx, jetstream.StreamConfig{Name: "status-stream", Subjects: []string{statusBase + ".>"}})
	s.Require().NoError(err)
}

func (s *SubscriberTestSuite) TearDownSuite() {
	if s.pubConn != nil {
		s.pubConn.Close()
	}
	s.NoError(testcontainers.TerminateContainer(s.container))
}

// connect opens the subscriber's own connection, closed when the current test or subtest ends.
func (s *SubscriberTestSuite) connect() *nats.Conn {
	conn, err := nats.Connect(s.url)
	s.Require().NoError(err)
	s.T().Cleanup(conn.Close)
	return conn
}

func newSubscriber(conn *nats.Conn, buffer int) *natsx.Subscriber[statusEvent] {
	cfg := &natsx.SubscriberConfig{Subject: statusBase, Buffer: buffer}
	return natsx.NewSubscriber[statusEvent](slog.Default(), conn, cfg)
}

func (s *SubscriberTestSuite) subscribe(ctx context.Context, conn *nats.Conn, key string, buffer int) <-chan statusEvent {
	events, err := newSubscriber(conn, buffer).Subscribe(ctx, key)
	s.Require().NoError(err)
	return events
}

func (s *SubscriberTestSuite) publish(key string, data []byte) {
	_, err := s.js.Publish(context.Background(), statusBase+"."+key, data)
	s.Require().NoError(err)
}

func (s *SubscriberTestSuite) publishEvent(evt statusEvent) {
	data, err := json.Marshal(evt)
	s.Require().NoError(err)
	s.publish(evt.JobID, data)
}

func drain[T any](events <-chan T) []T {
	var got []T
	for evt := range events {
		got = append(got, evt)
	}
	return got
}

func (s *SubscriberTestSuite) TestSubscribe_DeliversOnlyItsKeysEvents() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	events := s.subscribe(ctx, s.connect(), "job-1", 16)

	s.publishEvent(statusEvent{JobID: "job-2", Status: "done"})
	s.publishEvent(statusEvent{JobID: "job-1", Status: "in_progress"})
	s.publishEvent(statusEvent{JobID: "job-1", Status: "done"})

	s.Equal(statusEvent{JobID: "job-1", Status: "in_progress"}, <-events)
	s.Equal(statusEvent{JobID: "job-1", Status: "done"}, <-events)
}

// Each case is a way the subscription could miss events, or has no reader left. The channel must
// close so the stream ends and the client resyncs from a fresh snapshot.
func (s *SubscriberTestSuite) TestSubscribe_ClosesChannel() {
	cases := map[string]func(cancel context.CancelFunc, conn *nats.Conn){
		"when the context ends":          func(cancel context.CancelFunc, _ *nats.Conn) { cancel() },
		"when an event is malformed":     func(context.CancelFunc, *nats.Conn) { s.publish("job-1", []byte("not json")) },
		"when the connection is dropped": func(_ context.CancelFunc, conn *nats.Conn) { conn.Close() },
	}
	for name, trigger := range cases {
		s.Run(name, func() {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			conn := s.connect()
			events := s.subscribe(ctx, conn, "job-1", 16)

			trigger(cancel, conn)

			s.Empty(drain(events))
		})
	}
}

func (s *SubscriberTestSuite) TestSubscribe_ClosesChannelWhenReaderFallsBehind() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	conn := s.connect()
	events := s.subscribe(ctx, conn, "job-1", 1)

	// Nothing reads yet, so at most two events fit: one in the buffer, one held by the forwarding
	// goroutine. The third is dropped.
	for _, status := range []string{"pending", "in_progress", "done"} {
		s.publishEvent(statusEvent{JobID: "job-1", Status: status})
	}
	// A round trip on the subscriber's connection returns after the client has handled every
	// message the server sent before it, dropped ones included.
	s.Require().NoError(conn.Flush())

	s.Less(len(drain(events)), 3)
}

func (s *SubscriberTestSuite) TestSubscribe_Rejects() {
	closed := s.connect()
	closed.Close()
	cases := map[string]struct {
		conn    *nats.Conn
		key     string
		isFatal bool
	}{
		"a key that would change the subject": {conn: s.connect(), key: "job-1.>", isFatal: true},
		"an empty key":                        {conn: s.connect(), key: "", isFatal: true},
		"a closed connection":                 {conn: closed, key: "job-1"},
	}
	for name, tc := range cases {
		s.Run(name, func() {
			events, err := newSubscriber(tc.conn, 16).Subscribe(context.Background(), tc.key)

			s.Require().Error(err)
			s.Nil(events)
			if tc.isFatal {
				s.ErrorIs(err, queue.ErrFatal, "retrying a bad key can't succeed")
			}
		})
	}
}
