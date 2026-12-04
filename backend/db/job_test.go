//go:build integration

package db_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"testing"
	"time"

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

func (s *JobRepositoryTestSuite) SetupSubTest() {
	s.SetupTest()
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

// seed stores a job in from with raw SQL, so seeding doesn't depend on the code under test.
func (s *JobRepositoryTestSuite) seed(from models.Status) models.Job {
	ctx := context.Background()
	_, _, err := s.underTest.Create(ctx, newJob("kestw"))
	s.Require().NoError(err)
	_, err = s.pool.Exec(ctx,
		`UPDATE jobs SET
			status = $2,
			started_at = CASE WHEN $2 <> 'pending' THEN now() - interval '1 minute' END,
			completed_at = CASE WHEN $2 IN ('done', 'error') THEN now() - interval '1 minute' END,
			error = CASE WHEN $2 = 'error' THEN 'seeded failure' END
		WHERE id = $1`,
		jobID, string(from))
	s.Require().NoError(err)
	if from == models.StatusDone {
		_, err = s.pool.Exec(ctx,
			`INSERT INTO gearset_results (job_id, gearset_id, loadout, dps, dps_std_err) VALUES ($1, 'seeded-gs', '{}', 100000, 10)`, jobID)
		s.Require().NoError(err)
	}

	stored, err := s.underTest.FindByID(ctx, jobID)
	s.Require().NoError(err)
	return stored
}

func newUpdate(to models.Status) models.JobResult {
	update := models.JobResult{JobID: jobID, Status: to}
	switch to {
	case models.StatusDone:
		update.SimcVersion = new("abc123")
		update.BaselineDPS = new(150000.0)
		update.BaselineDPSStdErr = new(12.5)
		update.Gearsets = []models.GearsetResult{
			{JobID: jobID, ID: "gs-1", DPS: 151000, DPSStdErr: 11},
			{JobID: jobID, ID: "gs-2", DPS: 149000, DPSStdErr: 13},
		}
	case models.StatusError:
		update.Error = new("simc exited with status 1")
	}
	return update
}

func (s *JobRepositoryTestSuite) startedAt() *time.Time {
	var startedAt *time.Time
	s.Require().NoError(s.pool.QueryRow(context.Background(),
		`SELECT started_at FROM jobs WHERE id = $1`, jobID).Scan(&startedAt))
	return startedAt
}

func gearsetIDs(gearsets []models.GearsetResult) []string {
	ids := make([]string, 0, len(gearsets))
	for _, g := range gearsets {
		ids = append(ids, g.ID)
	}
	return ids
}

func (s *JobRepositoryTestSuite) TestJobs_Transitions() {
	cases := []struct {
		from, to, expected models.Status
	}{
		{models.StatusPending, models.StatusInProgress, models.StatusInProgress},
		// The started event can be lost or processed after the completion.
		{models.StatusPending, models.StatusDone, models.StatusDone},
		{models.StatusPending, models.StatusError, models.StatusError},
		{models.StatusInProgress, models.StatusInProgress, models.StatusInProgress},
		{models.StatusInProgress, models.StatusDone, models.StatusDone},
		{models.StatusInProgress, models.StatusError, models.StatusError},
		{models.StatusDone, models.StatusInProgress, models.StatusDone},
		{models.StatusDone, models.StatusDone, models.StatusDone},
		{models.StatusDone, models.StatusError, models.StatusDone},
		{models.StatusError, models.StatusInProgress, models.StatusError},
		{models.StatusError, models.StatusDone, models.StatusError},
		{models.StatusError, models.StatusError, models.StatusError},
	}
	for _, tc := range cases {
		s.Run(fmt.Sprintf("%s to %s", tc.from, tc.to), func() {
			s.seed(tc.from)

			var err error
			switch tc.to {
			case models.StatusInProgress:
				err = s.underTest.StartJob(context.Background(), jobID)
			case models.StatusDone:
				err = s.underTest.CompleteJob(context.Background(), newUpdate(tc.to))
			case models.StatusError:
				err = s.underTest.FailJob(context.Background(), newUpdate(tc.to))
			default:
				err = fmt.Errorf("unsupported transition to %s", tc.to)
			}

			s.Require().NoError(err)
			after, err := s.underTest.FindByID(context.Background(), jobID)
			s.Require().NoError(err)
			s.Equal(tc.expected, after.Status)
		})
	}
}

func (s *JobRepositoryTestSuite) TestStartJob_StartRecordsStartedAt() {
	s.seed(models.StatusPending)

	err := s.underTest.StartJob(context.Background(), jobID)

	s.Require().NoError(err)
	got, err := s.underTest.FindByID(context.Background(), jobID)
	s.Require().NoError(err)
	s.NotNil(s.startedAt())
	s.Nil(got.CompletedAt, "a started job isn't completed")
}

func (s *JobRepositoryTestSuite) TestFinishJob_DoneRecordsResults() {
	s.seed(models.StatusInProgress)
	startedAt := s.startedAt()
	update := newUpdate(models.StatusDone)

	err := s.underTest.CompleteJob(context.Background(), update)

	s.Require().NoError(err)
	got, err := s.underTest.FindByID(context.Background(), jobID)
	s.Require().NoError(err)
	s.NotNil(got.CompletedAt)
	s.Equal(update.SimcVersion, got.SimcVersion)
	s.Equal(update.BaselineDPS, got.BaselineDPS)
	s.Equal(update.BaselineDPSStdErr, got.BaselineDPSStdErr)
	s.Nil(got.Error)
	s.ElementsMatch(gearsetIDs(update.Gearsets), gearsetIDs(got.Gearsets))
	s.Equal(startedAt, s.startedAt(), "completion keeps when the job started")
}

func (s *JobRepositoryTestSuite) TestFinishJob_ErrorRecordsMessage() {
	s.seed(models.StatusInProgress)
	update := newUpdate(models.StatusError)

	err := s.underTest.FailJob(context.Background(), update)

	s.Require().NoError(err)
	got, err := s.underTest.FindByID(context.Background(), jobID)
	s.Require().NoError(err)
	s.NotNil(got.CompletedAt)
	s.Equal(update.Error, got.Error)
	s.Empty(got.Gearsets)
}

func (s *JobRepositoryTestSuite) TestFinishJob_UnknownJob() {
	err := s.underTest.CompleteJob(context.Background(), newUpdate(models.StatusDone))

	s.NoError(err)
}

func (s *JobRepositoryTestSuite) TestFinishJob_ConcurrentDuplicateCompletionsApplyOnce() {
	s.seed(models.StatusInProgress)
	const n = 20
	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		errs []error
	)
	for range n {
		wg.Go(func() {
			err := s.underTest.CompleteJob(context.Background(), newUpdate(models.StatusDone))
			mu.Lock()
			defer mu.Unlock()
			errs = append(errs, err)
		})
	}
	wg.Wait()

	s.NoError(errors.Join(errs...))
	got, err := s.underTest.FindByID(context.Background(), jobID)
	s.Require().NoError(err)
	s.Len(got.Gearsets, 2)
}
