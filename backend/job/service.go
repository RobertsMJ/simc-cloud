package job

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/RobertsMJ/simc-cloud/backend/models"
	"github.com/RobertsMJ/simc-cloud/backend/simc"
	"github.com/RobertsMJ/simc-cloud/backend/transport/queue"
)

type GearsetCounter interface {
	CountGearsets(baseline simc.Loadout, options models.Candidates) int
}

type Service struct {
	log            *slog.Logger
	config         *Config
	repo           Repo
	publisher      queue.Publisher[models.GenerateGearsets]
	gearsetService GearsetCounter
}

func NewService(
	log *slog.Logger,
	config *Config,
	repo Repo,
	publisher queue.Publisher[models.GenerateGearsets],
	gearsetService GearsetCounter,
) *Service {
	return &Service{
		log:            log,
		config:         config,
		repo:           repo,
		publisher:      publisher,
		gearsetService: gearsetService,
	}
}

func (s *Service) Create(ctx context.Context, id string, spec models.JobSpec) (models.Job, bool, error) {
	if count := s.gearsetService.CountGearsets(spec.Base, spec.Options); count > s.config.MaxGearsets {
		return models.Job{}, false, fmt.Errorf("%w: %d", ErrTooManyGearsets, count)
	}

	job, created, err := s.repo.Create(ctx, models.Job{
		ID:     id,
		Status: models.StatusPending,
		Spec:   spec,
	})
	if err != nil {
		return models.Job{}, false, err
	}

	// Republishing a replayed pending job lets a client's retry recover a failed publish.
	if job.Status == models.StatusPending {
		if err := s.publisher.Publish(ctx, models.GenerateGearsets{JobID: job.ID, Spec: job.Spec}); err != nil {
			return models.Job{}, false, err
		}
	}
	return job, created, nil
}

func (s *Service) FindByID(ctx context.Context, id string) (models.Job, error) {
	return s.repo.FindByID(ctx, id)
}
