package db

import (
	"context"
	"log/slog"

	"github.com/RobertsMJ/simc-cloud/backend/models"
	"github.com/jackc/pgx/v5"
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

func (r *JobRepository) Create(ctx context.Context, job models.Job) error {
	_, err := r.pool.Exec(ctx, `insert into jobs (
		id,
		status,
		spec
	) values ($1, $2, $3)`, job.ID, job.Status, job.Spec)
	return err
}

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
		return models.Job{}, err
	}
	defer rows.Close()

	job, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[models.Job])

	return job, err
}

func (r *JobRepository) RecordResult(ctx context.Context, result models.JobResult) (bool, error) {
	if err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(
			ctx,
			`UPDATE jobs
			SET
				status=@status,
				completed_at=now(),
				error=@error,
				simc_version=@simc_version,
				baseline_dps=@baseline_dps,
				baseline_dps_std_err=@baseline_dps_std_err
			WHERE id=@id AND status='pending'`,
			pgx.NamedArgs{
				"id":                   result.JobID,
				"status":               result.Status,
				"error":                result.Error,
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
	}); err != nil {
		return false, err
	}
	return true, nil
}
