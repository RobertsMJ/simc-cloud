package job_test

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/RobertsMJ/simc-cloud/backend/job"
	"github.com/RobertsMJ/simc-cloud/backend/models"
	"github.com/RobertsMJ/simc-cloud/backend/simc"
	"github.com/RobertsMJ/simc-cloud/backend/transport/queue"
	"github.com/stretchr/testify/suite"
)

const jobID = "0b6f4a7e-3c1d-4f7a-9e2b-5d8c1a6f3e90"

type fakeRepo struct {
	job     models.Job
	created bool
	err     error

	calls int
}

func (r *fakeRepo) Create(_ context.Context, j models.Job) (models.Job, bool, error) {
	r.calls++
	if r.job.ID == "" {
		r.job = j
	}
	return r.job, r.created, r.err
}

func (r *fakeRepo) FindByID(context.Context, string) (models.Job, error) {
	return r.job, r.err
}

type fakePublisher struct {
	err       error
	published []models.GenerateGearsets
}

func (p *fakePublisher) Publish(_ context.Context, msg models.GenerateGearsets) error {
	p.published = append(p.published, msg)
	return p.err
}

type fakeCounter struct{ count int }

func (c fakeCounter) CountGearsets(simc.Loadout, models.Candidates) int { return c.count }

type JobServiceTestSuite struct {
	suite.Suite

	repo      *fakeRepo
	publisher *fakePublisher
	counter   *fakeCounter
	underTest *job.Service
}

func TestJobServiceTestSuite(t *testing.T) {
	suite.Run(t, new(JobServiceTestSuite))
}

func (s *JobServiceTestSuite) SetupTest() {
	s.repo = &fakeRepo{}
	s.publisher = &fakePublisher{}
	s.counter = &fakeCounter{count: 1}
	s.underTest = job.NewService(slog.Default(), &job.Config{MaxGearsets: 10}, s.repo, s.publisher, s.counter)
}

func (s *JobServiceTestSuite) SetupSubTest() { s.SetupTest() }

func (s *JobServiceTestSuite) TestCreate_New() {
	s.repo.created = true
	spec := models.JobSpec{Character: simc.Character{Name: "kestw"}}

	got, created, err := s.underTest.Create(context.Background(), jobID, spec)

	s.Require().NoError(err)
	s.True(created)
	s.Equal(jobID, got.ID)
	s.Equal(models.StatusPending, got.Status)
	s.Require().Len(s.publisher.published, 1)
	msg := s.publisher.published[0]
	s.Equal(models.GenerateGearsets{JobID: jobID, Spec: spec}, msg)

	keyed, ok := any(msg).(queue.Identifiable)
	s.Require().True(ok, "requests should carry an ID so republishes deduplicate")
	s.Equal("generate-gearsets/"+jobID, keyed.MessageID())
}

func (s *JobServiceTestSuite) TestCreate_Replay() {
	cases := map[string]struct {
		status      models.Status
		wantPublish int
	}{
		"pending job is republished":   {models.StatusPending, 1},
		"done job is not republished":  {models.StatusDone, 0},
		"error job is not republished": {models.StatusError, 0},
	}
	for name, tc := range cases {
		s.Run(name, func() {
			s.repo.job = models.Job{ID: jobID, Status: tc.status}

			got, created, err := s.underTest.Create(context.Background(), jobID, models.JobSpec{})

			s.Require().NoError(err)
			s.False(created)
			s.Equal(tc.status, got.Status)
			s.Len(s.publisher.published, tc.wantPublish)
		})
	}
}

func (s *JobServiceTestSuite) TestCreate_TooManyGearsets() {
	s.counter.count = 11

	_, _, err := s.underTest.Create(context.Background(), jobID, models.JobSpec{})

	s.ErrorIs(err, job.ErrTooManyGearsets)
	s.Zero(s.repo.calls, "repo should not be called")
	s.Empty(s.publisher.published)
}

func (s *JobServiceTestSuite) TestCreate_RepoError() {
	s.repo.err = job.ErrConflict

	_, _, err := s.underTest.Create(context.Background(), jobID, models.JobSpec{})

	s.ErrorIs(err, job.ErrConflict)
	s.Empty(s.publisher.published)
}

func (s *JobServiceTestSuite) TestCreate_PublishError() {
	cases := map[string]struct {
		created bool
	}{
		"new job":            {created: true},
		"replay pending job": {created: false},
	}
	for name, tc := range cases {
		s.Run(name, func() {
			s.repo.job = models.Job{ID: jobID, Status: models.StatusPending}
			s.repo.created = tc.created
			s.publisher.err = errors.New("nats unavailable")

			_, created, err := s.underTest.Create(context.Background(), jobID, models.JobSpec{})

			s.ErrorIs(err, s.publisher.err)
			s.False(created, "a failed request reports nothing as created")
		})
	}
}
