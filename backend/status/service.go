package status

import (
	"context"
	"log/slog"

	"github.com/RobertsMJ/simc-cloud/backend/models"
	"github.com/RobertsMJ/simc-cloud/backend/transport/queue"
)

type Service struct {
	log       *slog.Logger
	repo      Repo
	statusPub queue.Publisher[models.JobStatusChanged]
}

func NewService(log *slog.Logger, repo Repo, statusPub queue.Publisher[models.JobStatusChanged]) *Service {
	return &Service{
		log:       log,
		repo:      repo,
		statusPub: statusPub,
	}
}

var _ queue.Handler[models.SimStatusChanged] = (*Service)(nil)

func (s *Service) Handle(ctx context.Context, evt models.SimStatusChanged) error {
	s.log.Info("handling sim status change", "job_id", evt.JobID, "status", evt.Status)

	var err error
	switch evt.Status {
	case models.StatusInProgress:
		err = s.repo.StartJob(ctx, evt.JobID)
	case models.StatusError:
		err = s.repo.FailJob(ctx, models.JobResult{
			JobID:  evt.JobID,
			Status: evt.Status,
			Error:  evt.ErrorMessage,
		})
	case models.StatusDone:
		gs := make([]models.GearsetResult, 0, len(evt.Result.Sim.Profilesets.Results))
		for _, res := range evt.Result.Sim.Profilesets.Results {
			gs = append(gs, models.GearsetResult{
				JobID:     evt.JobID,
				ID:        res.Name,
				Loadout:   evt.Gearsets[res.Name],
				DPS:       res.Mean,
				DPSStdErr: res.MeanStdDev,
			})
		}

		err = s.repo.CompleteJob(ctx, models.JobResult{
			JobID:             evt.JobID,
			Status:            evt.Status,
			Error:             evt.ErrorMessage,
			SimcVersion:       &evt.Result.GitRevision,
			BaselineDPS:       &evt.Result.Sim.Statistics.RaidDPS.Mean,
			BaselineDPSStdErr: &evt.Result.Sim.Statistics.RaidDPS.MeanStdDev,
			Gearsets:          gs,
		})
	default:
		s.log.Error("unhandled sim status", "status", evt.Status)
		err = queue.ErrFatal
	}

	if err == nil {
		return s.statusPub.Publish(ctx, models.JobStatusChanged{
			JobID:  evt.JobID,
			Status: evt.Status,
			Error:  evt.ErrorMessage,
		})
	}

	return err
}
