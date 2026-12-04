package db

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/RobertsMJ/simc-cloud/backend/job"
	"github.com/RobertsMJ/simc-cloud/backend/models"
	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type JobRepository struct {
	log  *slog.Logger
	pool *pgxpool.Pool
}

func NewJobRepository(log *slog.Logger, pool *pgxpool.Pool) *JobRepository {
	return &JobRepository{
		log:  log,
		pool: pool,
	}
}

// Create inserts a new job into the database. If a job with the same spec already exists, it returns an error.
func (r *JobRepository) Create(ctx context.Context, j models.Job) (models.Job, bool, error) {
	// The no-op update makes a replay return a row; its WHERE makes a different spec return none.
	var created bool
	err := r.pool.QueryRow(ctx,
		`INSERT INTO jobs (id, status, spec) VALUES ($1, $2, $3)
		ON CONFLICT (id) DO UPDATE SET id = EXCLUDED.id WHERE jobs.spec = EXCLUDED.spec
		RETURNING old.id IS NULL`,
		j.ID, j.Status, j.Spec,
	).Scan(&created)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.Job{}, false, job.ErrConflict
	}
	if err != nil {
		return models.Job{}, false, invalidInput(err)
	}

	stored, err := r.FindByID(ctx, j.ID)
	return stored, created, err
}

// FindByID retrieves a job by its ID, including its associated gearset results. Returns an error if no job is found.
func (r *JobRepository) FindByID(ctx context.Context, id string) (models.Job, error) {
	rows, err := r.pool.Query(
		ctx,
		`SELECT
			j.id,
			j.status,
			j.spec,
			j.created_at,
			j.completed_at,
			j.simc_version,
			j.baseline_dps,
			j.baseline_dps_std_err,
			j.error,
			json_agg(gs ORDER BY gs.dps DESC) FILTER (WHERE gs.job_id IS NOT NULL) AS gearsets
		FROM jobs j
		LEFT JOIN gearset_results gs ON gs.job_id = j.id
		WHERE id = $1
		GROUP BY j.id`,
		id,
	)
	if err != nil {
		return models.Job{}, invalidInput(err)
	}
	defer rows.Close()

	j, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[models.Job])
	if errors.Is(err, pgx.ErrNoRows) {
		return models.Job{}, job.ErrNotFound
	}
	return j, invalidInput(err)
}

func invalidInput(err error) error {
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgerrcode.IsDataException(pgErr.Code) {
		return fmt.Errorf("%w: %w", job.ErrInvalidInput, err)
	}
	return err
}

// StartJob sets the status of a job to 'in_progress' and records the start time.
func (r *JobRepository) StartJob(ctx context.Context, id string) error {
	_, err := r.pool.Exec(
		ctx,
		`UPDATE jobs
			SET
				status='in_progress',
				started_at=now()
			WHERE id=@id AND status = 'pending'`,
		pgx.NamedArgs{
			"id":     id,
			"status": models.StatusInProgress,
		},
	)
	return err
}

// CompleteJob sets the status of a job to 'done', records the completion time, and stores the simulation results. It also inserts the associated gearset results.
func (r *JobRepository) CompleteJob(ctx context.Context, result models.JobResult) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(
			ctx,
			`UPDATE jobs
			SET
				status=@status,
				completed_at=now(),
				simc_version=@simc_version,
				baseline_dps=@baseline_dps,
				baseline_dps_std_err=@baseline_dps_std_err
			WHERE id=@id AND status IN ('pending', 'in_progress')`,
			pgx.NamedArgs{
				"id":                   result.JobID,
				"status":               models.StatusDone,
				"simc_version":         result.SimcVersion,
				"baseline_dps":         result.BaselineDPS,
				"baseline_dps_std_err": result.BaselineDPSStdErr,
			},
		)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return nil
		} // already recorded

		if len(result.Gearsets) == 0 {
			return nil
		}

		_, err = tx.CopyFrom(
			ctx,
			pgx.Identifier{"gearset_results"},
			[]string{
				"job_id",
				"gearset_id",
				"loadout",
				"dps",
				"dps_std_err",
			},
			pgx.CopyFromSlice(len(result.Gearsets), func(i int) ([]interface{}, error) {
				gearset := result.Gearsets[i]
				return []interface{}{
					gearset.JobID,
					gearset.ID,
					gearset.Loadout,
					gearset.DPS,
					gearset.DPSStdErr,
				}, nil
			}),
		)

		return err
	})
}

// FailJob sets the status of a job to 'error', records the completion time, and stores the error message
func (r *JobRepository) FailJob(ctx context.Context, result models.JobResult) error {
	_, err := r.pool.Exec(
		ctx,
		`UPDATE jobs
			SET
				status=@status,
				completed_at=now(),
				error=@error
			WHERE id=@id AND status IN ('pending', 'in_progress')`,
		pgx.NamedArgs{
			"id":     result.JobID,
			"status": models.StatusError,
			"error":  result.Error,
		},
	)
	return err
}
