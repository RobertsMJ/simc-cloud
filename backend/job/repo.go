package job

import (
	"context"

	"github.com/RobertsMJ/simc-cloud/backend/models"
)

type Repo interface {
	// Create stores job, or returns the stored job when one with the same ID and
	// an identical spec exists; created reports which. A different spec is ErrConflict.
	Create(ctx context.Context, job models.Job) (stored models.Job, created bool, err error)
	// FindByID returns ErrNotFound when no job has id.
	FindByID(ctx context.Context, id string) (models.Job, error)
}
