package status

import (
	"context"

	"github.com/RobertsMJ/simc-cloud/backend/models"
)

type Repo interface {
	StartJob(ctx context.Context, id string) error
	CompleteJob(ctx context.Context, result models.JobResult) error
	FailJob(ctx context.Context, result models.JobResult) error
}
