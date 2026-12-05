package httpx_test

import (
	"context"
	"testing"
	"testing/synctest"

	"github.com/RobertsMJ/simc-cloud/backend/platform/httpx"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
)

type DrainingTestSuite struct {
	suite.Suite
}

func TestDrainingTestSuite(t *testing.T) {
	suite.Run(t, new(DrainingTestSuite))
}

// Draining cancels derived contexts from an AfterFunc goroutine, so these tests run in a synctest
// bubble and synctest.Wait for that goroutine instead of polling. Assertions inside a bubble use
// the bubble's t, not the suite's.

func (s *DrainingTestSuite) TestStartCancelsExistingContexts() {
	synctest.Test(s.T(), func(t *testing.T) {
		draining := httpx.NewDraining()
		ctx, cancel := draining.WithContext(context.Background())
		defer cancel()
		require.NoError(t, ctx.Err(), "draining has not started")

		draining.Start()
		synctest.Wait()

		require.ErrorIs(t, ctx.Err(), context.Canceled)
	})
}

func (s *DrainingTestSuite) TestContextsCreatedAfterStartAreCancelled() {
	synctest.Test(s.T(), func(t *testing.T) {
		draining := httpx.NewDraining()
		draining.Start()

		// A stream opened while the server is shutting down must end straight away.
		ctx, cancel := draining.WithContext(context.Background())
		defer cancel()
		synctest.Wait()

		require.ErrorIs(t, ctx.Err(), context.Canceled)
	})
}

func (s *DrainingTestSuite) TestParentCancellationPropagates() {
	draining := httpx.NewDraining()
	parent, cancelParent := context.WithCancel(context.Background())
	ctx, cancel := draining.WithContext(parent)
	defer cancel()

	cancelParent()

	s.ErrorIs(ctx.Err(), context.Canceled)
}

func (s *DrainingTestSuite) TestCancelDoesNotStartDraining() {
	draining := httpx.NewDraining()
	finished, cancelFinished := draining.WithContext(context.Background())
	cancelFinished() // a request that ended normally

	other, cancelOther := draining.WithContext(context.Background())
	defer cancelOther()

	s.ErrorIs(finished.Err(), context.Canceled)
	s.NoError(other.Err(), "one request finishing must not cancel the others")
}

func (s *DrainingTestSuite) TestStartIsIdempotent() {
	draining := httpx.NewDraining()

	s.NotPanics(func() {
		draining.Start()
		draining.Start()
	})
}
