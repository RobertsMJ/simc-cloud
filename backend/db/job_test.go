//go:build integration

package db_test

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"

	"github.com/RobertsMJ/simc-cloud/backend/cmd/migrate/migrations"
	"github.com/RobertsMJ/simc-cloud/backend/db"
	"github.com/RobertsMJ/simc-cloud/backend/job"
	"github.com/RobertsMJ/simc-cloud/backend/models"
	"github.com/RobertsMJ/simc-cloud/backend/simc"
	"github.com/golang-migrate/migrate/v4"
	pgxmigrate "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/stretchr/testify/suite"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

const jobID = "0b6f4a7e-3c1d-4f7a-9e2b-5d8c1a6f3e90"

type JobRepositoryTestSuite struct {
	suite.Suite

	container *postgres.PostgresContainer
	pool      *pgxpool.Pool
	underTest *db.JobRepository
}

func TestJobRepositoryTestSuite(t *testing.T) {
	suite.Run(t, new(JobRepositoryTestSuite))
}

func (s *JobRepositoryTestSuite) SetupSuite() {
	ctx := context.Background()

	var err error
	s.container, err = postgres.Run(ctx, "postgres:19-alpine", postgres.BasicWaitStrategies())
	s.Require().NoError(err)

	dsn, err := s.container.ConnectionString(ctx, "sslmode=disable")
	s.Require().NoError(err)
	s.pool, err = pgxpool.New(ctx, dsn)
	s.Require().NoError(err)

	source, err := iofs.New(migrations.Files, ".")
	s.Require().NoError(err)
	driver, err := pgxmigrate.WithInstance(stdlib.OpenDBFromPool(s.pool), &pgxmigrate.Config{})
	s.Require().NoError(err)
	m, err := migrate.NewWithInstance("iofs", source, "pgx5", driver)
	s.Require().NoError(err)
	s.Require().NoError(m.Up())
	srcErr, dbErr := m.Close()
	s.Require().NoError(errors.Join(srcErr, dbErr))

	s.underTest = db.NewJobRepository(slog.Default(), s.pool)
}

func (s *JobRepositoryTestSuite) TearDownSuite() {
	if s.pool != nil {
		s.pool.Close()
	}
	s.NoError(testcontainers.TerminateContainer(s.container))
}

func (s *JobRepositoryTestSuite) SetupTest() {
	_, err := s.pool.Exec(context.Background(), "TRUNCATE jobs CASCADE")
	s.Require().NoError(err)
}

func newJob(name string) models.Job {
	return models.Job{
		ID:     jobID,
		Status: models.StatusPending,
		Spec: models.JobSpec{
			Character: simc.Character{Name: name, Level: 80},
			Config:    simc.Config{Precision: 0.1},
		},
	}
}

func (s *JobRepositoryTestSuite) TestCreate_New() {
	got, created, err := s.underTest.Create(context.Background(), newJob("kestw"))

	s.Require().NoError(err)
	s.True(created)
	s.Equal(jobID, got.ID)
	s.Equal(models.StatusPending, got.Status)
	s.False(got.CreatedAt.IsZero(), "created_at should come from the database")
}

func (s *JobRepositoryTestSuite) TestCreate_ReplayReturnsStoredJob() {
	ctx := context.Background()
	_, _, err := s.underTest.Create(ctx, newJob("kestw"))
	s.Require().NoError(err)
	_, err = s.pool.Exec(ctx,
		`UPDATE jobs SET status = 'done', completed_at = now(), baseline_dps = 123456.7 WHERE id = $1`, jobID)
	s.Require().NoError(err)
	_, err = s.pool.Exec(ctx,
		`INSERT INTO gearset_results (job_id, gearset_id, loadout, dps, dps_std_err) VALUES ($1, 'gs-1', '{}', 130000, 12.5)`, jobID)
	s.Require().NoError(err)
	want, err := s.underTest.FindByID(ctx, jobID)
	s.Require().NoError(err)

	got, created, err := s.underTest.Create(ctx, newJob("kestw"))

	s.Require().NoError(err)
	s.False(created)
	s.Equal(want, got, "a replay should return the same job a GET does")
}

func (s *JobRepositoryTestSuite) TestCreate_ConflictingSpec() {
	_, _, err := s.underTest.Create(context.Background(), newJob("kestw"))
	s.Require().NoError(err)

	_, _, err = s.underTest.Create(context.Background(), newJob("someone-else"))

	s.ErrorIs(err, job.ErrConflict)
}

func (s *JobRepositoryTestSuite) TestCreate_ConcurrentReplaysCreateOnce() {
	const n = 20
	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		created int
		errs    []error
	)
	for range n {
		wg.Go(func() {
			_, c, err := s.underTest.Create(context.Background(), newJob("kestw"))
			mu.Lock()
			defer mu.Unlock()
			if c {
				created++
			}
			errs = append(errs, err)
		})
	}
	wg.Wait()

	s.NoError(errors.Join(errs...))
	s.Equal(1, created, "exactly one request should create the job")
}

func (s *JobRepositoryTestSuite) TestInvalidInput() {
	const urnID = "urn:uuid:" + jobID
	withNUL := newJob("kes\x00tw")
	withURNID := newJob("kestw")
	withURNID.ID = urnID

	cases := map[string]func() error{
		"create/urn id": func() error {
			_, _, err := s.underTest.Create(context.Background(), withURNID)
			return err
		},
		"create/NUL in spec": func() error {
			_, _, err := s.underTest.Create(context.Background(), withNUL)
			return err
		},
		"find/urn id": func() error {
			_, err := s.underTest.FindByID(context.Background(), urnID)
			return err
		},
	}
	for name, call := range cases {
		s.Run(name, func() {
			s.ErrorIs(call(), job.ErrInvalidInput)
		})
	}
}

func (s *JobRepositoryTestSuite) TestFindByID_NotFound() {
	_, err := s.underTest.FindByID(context.Background(), jobID)

	s.ErrorIs(err, job.ErrNotFound)
}

func (s *JobRepositoryTestSuite) TestFindByID_Found() {
	_, _, err := s.underTest.Create(context.Background(), newJob("kestw"))
	s.Require().NoError(err)

	got, err := s.underTest.FindByID(context.Background(), jobID)

	s.Require().NoError(err)
	s.Equal(jobID, got.ID)
	s.Equal(newJob("kestw").Spec, got.Spec)
}
