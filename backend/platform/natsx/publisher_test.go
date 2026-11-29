//go:build integration

package natsx_test

import (
	"context"
	"log/slog"
	"testing"

	"github.com/RobertsMJ/simc-cloud/backend/platform/natsx"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/suite"
	"github.com/testcontainers/testcontainers-go"
	natstc "github.com/testcontainers/testcontainers-go/modules/nats"
)

const (
	streamName = "test-stream"
	subject    = "test.publish"
)

type keyedPayload struct{ ID string }

func (p keyedPayload) MessageID() string { return p.ID }

type PublisherTestSuite struct {
	suite.Suite

	container *natstc.NATSContainer
	conn      *nats.Conn
	js        jetstream.JetStream
}

func TestPublisherTestSuite(t *testing.T) {
	suite.Run(t, new(PublisherTestSuite))
}

func (s *PublisherTestSuite) SetupSuite() {
	ctx := context.Background()

	var err error
	s.container, err = natstc.Run(ctx, "nats:2.15.3-alpine")
	s.Require().NoError(err)
	url, err := s.container.ConnectionString(ctx)
	s.Require().NoError(err)
	s.conn, err = nats.Connect(url)
	s.Require().NoError(err)
	s.js, err = jetstream.New(s.conn)
	s.Require().NoError(err)
}

func (s *PublisherTestSuite) TearDownSuite() {
	if s.conn != nil {
		s.conn.Close()
	}
	s.NoError(testcontainers.TerminateContainer(s.container))
}

func (s *PublisherTestSuite) SetupTest() {
	ctx := context.Background()
	_ = s.js.DeleteStream(ctx, streamName)
	_, err := s.js.CreateStream(ctx, jetstream.StreamConfig{Name: streamName, Subjects: []string{subject}})
	s.Require().NoError(err)
}

func (s *PublisherTestSuite) storedMessages() uint64 {
	stream, err := s.js.Stream(context.Background(), streamName)
	s.Require().NoError(err)
	info, err := stream.Info(context.Background())
	s.Require().NoError(err)
	return info.State.Msgs
}

func newPublisher[T any](s *PublisherTestSuite) *natsx.Publisher[T] {
	cfg := &natsx.PublisherConfig{StreamName: streamName, Subject: subject}
	return natsx.NewPublisher[T](slog.Default(), cfg, s.js, natsx.NewMetrics(prometheus.NewRegistry()))
}

func (s *PublisherTestSuite) TestPublish_IdentifiableMessagesDeduplicate() {
	pub := newPublisher[keyedPayload](s)

	s.Require().NoError(pub.Publish(context.Background(), keyedPayload{ID: "job-1"}))
	s.Require().NoError(pub.Publish(context.Background(), keyedPayload{ID: "job-1"}))
	s.Require().NoError(pub.Publish(context.Background(), keyedPayload{ID: "job-2"}))

	s.Equal(uint64(2), s.storedMessages())
}
