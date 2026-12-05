package httpx_test

import (
	"context"
	"log/slog"
	"net/http"
	"testing"
	"testing/synctest"

	"github.com/RobertsMJ/simc-cloud/backend/platform/httpx"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
)

type HttpxTestSuite struct {
	suite.Suite
}

func TestHttpxTestSuite(t *testing.T) {
	suite.Run(t, new(HttpxTestSuite))
}

type stubHandler struct{}

func (stubHandler) ServeHTTP(http.ResponseWriter, *http.Request) {}

func (s *HttpxTestSuite) TestShutdown() {
	ctx := context.Background()
	server := httpx.NewServer(
		&httpx.Config{},
		slog.Default(),
		httpx.NewDraining(),
		stubHandler{},
	)

	s.Require().NoError(server.Start())
	s.NoError(server.Stop(ctx))
	s.NoError(server.Stop(ctx))
}

// Shutdown waits for every open request, so Stop must start draining or SSE streams hold it open.
// The server is never started: with no open connections Shutdown returns at once, so a missing
// Start fails this test instead of hanging it.
func (s *HttpxTestSuite) TestStopStartsDraining() {
	synctest.Test(s.T(), func(t *testing.T) {
		draining := httpx.NewDraining()
		server := httpx.NewServer(&httpx.Config{}, slog.Default(), draining, stubHandler{})
		stream, cancel := draining.WithContext(context.Background())
		defer cancel()

		require.NoError(t, server.Stop(context.Background()))
		synctest.Wait()

		require.ErrorIs(t, stream.Err(), context.Canceled)
	})
}
