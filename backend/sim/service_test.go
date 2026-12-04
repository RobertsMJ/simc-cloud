package sim_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/RobertsMJ/simc-cloud/backend/models"
	"github.com/RobertsMJ/simc-cloud/backend/sim"
	"github.com/RobertsMJ/simc-cloud/backend/simc"
	"github.com/RobertsMJ/simc-cloud/backend/transport/queue"
	"github.com/stretchr/testify/suite"
)

type ServiceTestSuite struct {
	suite.Suite

	publisher *resultPublisher
}

func TestServiceTestSuite(t *testing.T) {
	suite.Run(t, new(ServiceTestSuite))
}

func (s *ServiceTestSuite) SetupTest() {
	s.publisher = &resultPublisher{}
}

func (s *ServiceTestSuite) SetupSubTest() {
	s.SetupTest()
}

type simulatorFunc func(context.Context, sim.Input) (simc.Report, error)

func (f simulatorFunc) Run(ctx context.Context, in sim.Input) (simc.Report, error) {
	return f(ctx, in)
}

var errPublish = errors.New("publish failed")

type resultPublisher struct {
	results []models.SimStatusChanged
	failOn  models.Status
}

func (p *resultPublisher) Publish(ctx context.Context, result models.SimStatusChanged) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if result.Status == p.failOn {
		return errPublish
	}
	p.results = append(p.results, result)
	return nil
}

func (s *ServiceTestSuite) completions() []models.SimStatusChanged {
	var completions []models.SimStatusChanged
	for _, published := range s.publisher.results {
		if published.Status == models.StatusDone || published.Status == models.StatusError {
			completions = append(completions, published)
		}
	}
	return completions
}

func (s *ServiceTestSuite) completion() models.SimStatusChanged {
	completions := s.completions()
	s.Require().Len(completions, 1, "a handled sim publishes exactly one completion")
	return completions[0]
}

func (s *ServiceTestSuite) TestHandle_CallerCancellationIsReturned() {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	service := sim.NewService(
		simulatorFunc(func(ctx context.Context, _ sim.Input) (simc.Report, error) {
			return simc.Report{}, ctx.Err()
		}),
		s.publisher,
		&sim.Config{MaxRuntime: time.Second},
	)

	err := service.Handle(ctx, models.RunSim{})

	s.ErrorIs(err, context.Canceled)
	s.Empty(s.completions(), "an interrupted sim must be redelivered, not completed")
}

func (s *ServiceTestSuite) TestHandle_FinishedResultIsPublished() {
	cases := map[string]struct {
		maxRuntime time.Duration
		finish     func(simCtx context.Context, cancelHandler context.CancelFunc)
	}{
		"at the max runtime deadline": {
			maxRuntime: time.Millisecond,
			finish:     func(simCtx context.Context, _ context.CancelFunc) { <-simCtx.Done() },
		},
		"as shutdown cancels the handler": {
			maxRuntime: time.Second,
			finish:     func(_ context.Context, cancelHandler context.CancelFunc) { cancelHandler() },
		},
	}
	for name, tc := range cases {
		s.Run(name, func() {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			report := simc.Report{GitRevision: "abc123"}
			service := sim.NewService(
				simulatorFunc(func(simCtx context.Context, _ sim.Input) (simc.Report, error) {
					tc.finish(simCtx, cancel)
					return report, nil
				}),
				s.publisher,
				&sim.Config{MaxRuntime: tc.maxRuntime},
			)

			err := service.Handle(ctx, models.RunSim{})

			s.Require().NoError(err)
			completed := s.completion()
			s.Equal(models.StatusDone, completed.Status, "a sim that finished must be published as done")
			s.Equal(report, completed.Result)
		})
	}
}

func (s *ServiceTestSuite) TestHandle_SimFailurePublishesError() {
	simErr := errors.New("simc exited with code 1: unknown option")
	service := sim.NewService(
		simulatorFunc(func(context.Context, sim.Input) (simc.Report, error) {
			return simc.Report{}, simErr
		}),
		s.publisher,
		&sim.Config{MaxRuntime: time.Second},
	)

	err := service.Handle(context.Background(), models.RunSim{JobID: "job-1"})

	s.Require().NoError(err, "a failed sim is a result, not a reason to redeliver")
	completed := s.completion()
	s.Equal(models.StatusError, completed.Status)
	s.Equal("job-1", completed.JobID)
	s.Require().NotNil(completed.ErrorMessage)
	s.Contains(*completed.ErrorMessage, simErr.Error())
}

func (s *ServiceTestSuite) TestHandle_FailedStartPublishDoesNotBlockSim() {
	s.publisher.failOn = models.StatusInProgress
	report := simc.Report{GitRevision: "abc123"}
	service := sim.NewService(
		simulatorFunc(func(context.Context, sim.Input) (simc.Report, error) {
			return report, nil
		}),
		s.publisher,
		&sim.Config{MaxRuntime: time.Second},
	)

	err := service.Handle(context.Background(), models.RunSim{JobID: "job-1"})

	s.Require().NoError(err)
	completed := s.completion()
	s.Equal(models.StatusDone, completed.Status)
	s.Equal(report, completed.Result)
}

func (s *ServiceTestSuite) TestHandle_SuccessPublishesStartThenResult() {
	req := models.RunSim{
		JobID: "job-1",
		Input: "warrior=kestw",
		Gearsets: map[string]simc.Loadout{
			"gs-1": {Items: map[simc.ItemSlot]simc.Item{simc.ItemSlotHead: {ID: 212000}}},
			"gs-2": {Items: map[simc.ItemSlot]simc.Item{simc.ItemSlotHead: {ID: 212001}}},
		},
	}
	report := simc.Report{GitRevision: "abc123"}
	var startedBeforeRun bool
	service := sim.NewService(
		simulatorFunc(func(_ context.Context, in sim.Input) (simc.Report, error) {
			s.Equal(req.Input, in.Profile)
			startedBeforeRun = slices.ContainsFunc(s.publisher.results, func(published models.SimStatusChanged) bool {
				return published.JobID == req.JobID && published.Status == models.StatusInProgress
			})
			return report, nil
		}),
		s.publisher,
		&sim.Config{MaxRuntime: time.Second},
	)

	err := service.Handle(context.Background(), req)

	s.Require().NoError(err)
	s.True(startedBeforeRun, "the start event goes out before simc runs")
	completed := s.completion()
	s.Equal(models.StatusDone, completed.Status)
	s.Equal(req.JobID, completed.JobID)
	s.Equal(req.Gearsets, completed.Gearsets)
	s.Equal(report, completed.Result)
}

func (s *ServiceTestSuite) TestHandle_FailedCompletionPublishIsRetried() {
	cases := map[models.Status]error{
		models.StatusDone:  nil,
		models.StatusError: errors.New("simc exited with code 1"),
	}
	for status, simErr := range cases {
		s.Run(string(status), func() {
			s.publisher.failOn = status
			service := sim.NewService(
				simulatorFunc(func(context.Context, sim.Input) (simc.Report, error) {
					return simc.Report{}, simErr
				}),
				s.publisher,
				&sim.Config{MaxRuntime: time.Second},
			)

			err := service.Handle(context.Background(), models.RunSim{JobID: "job-1"})

			s.ErrorIs(err, errPublish, "an unpublished completion must be naked so the sim is redelivered")
			s.NotErrorIs(err, queue.ErrFatal)
		})
	}
}
