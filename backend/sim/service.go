package sim

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/RobertsMJ/simc-cloud/backend/models"
	"github.com/RobertsMJ/simc-cloud/backend/transport/queue"
)

var ErrMaxRuntimeExceeded = errors.New("max runtime exceeded")

type Service struct {
	simulator Simulator
	resultPub queue.Publisher[models.SimStatusChanged]
	config    *Config
}

var _ queue.Handler[models.RunSim] = (*Service)(nil)

func NewService(simulator Simulator, resultPub queue.Publisher[models.SimStatusChanged], config *Config) *Service {
	return &Service{
		simulator: simulator,
		resultPub: resultPub,
		config:    config,
	}
}

func (s *Service) Handle(ctx context.Context, req models.RunSim) error {
	slog.Info("handling sim message", "job_id", req.JobID)

	startCtx, startCancel := context.WithTimeout(ctx, 1*time.Second)
	defer startCancel()
	// Publish that the sim has started
	if err := s.resultPub.Publish(startCtx, models.SimStatusChanged{
		JobID:  req.JobID,
		Status: models.StatusInProgress,
	}); err != nil {
		slog.Error("failed to publish sim start", "job_id", req.JobID, "error", err)
	}

	simCtx, cancel := context.WithTimeoutCause(ctx, s.config.MaxRuntime, ErrMaxRuntimeExceeded)
	defer cancel()
	out, err := s.simulator.Run(
		simCtx,
		Input{
			Profile: req.Input,
		},
	)

	simResult := models.SimStatusChanged{
		JobID: req.JobID,
	}
	switch {
	case err == nil:
		simResult.Status = models.StatusDone
		simResult.Result = out
		simResult.Gearsets = req.Gearsets
	case ctx.Err() != nil:
		return ctx.Err() // interrupted: nak and let JetStream redeliver
	default:
		slog.Error("sim error", "job_id", req.JobID, "error", err)
		simResult.Status = models.StatusError
		errMsg := err.Error()
		simResult.ErrorMessage = &errMsg
	}

	return s.resultPub.Publish(context.WithoutCancel(ctx), simResult)
}
