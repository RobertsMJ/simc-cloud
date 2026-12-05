package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/RobertsMJ/simc-cloud/backend/api"
	"github.com/RobertsMJ/simc-cloud/backend/job"
	"github.com/RobertsMJ/simc-cloud/backend/models"
	"github.com/RobertsMJ/simc-cloud/backend/platform/httpx"
	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"
	"github.com/stretchr/testify/suite"
)

const jobID = "0b6f4a7e-3c1d-4f7a-9e2b-5d8c1a6f3e90"

var createdAt = time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)

type fakeJobService struct {
	job     models.Job
	created bool
	err     error

	calls   int
	gotID   string
	gotSpec models.JobSpec
}

var _ api.JobService = (*fakeJobService)(nil)

func (s *fakeJobService) Create(_ context.Context, id string, spec models.JobSpec) (models.Job, bool, error) {
	s.calls++
	s.gotID, s.gotSpec = id, spec
	return s.job, s.created, s.err
}

func (s *fakeJobService) FindByID(_ context.Context, id string) (models.Job, error) {
	s.calls++
	s.gotID = id
	return s.job, s.err
}

type fakeJobSubscriber struct {
	c   chan models.JobStatusChanged
	err error
}

func (s *fakeJobSubscriber) Subscribe(_ context.Context, _ string) (<-chan models.JobStatusChanged, error) {
	if s.err != nil {
		return nil, s.err
	}
	s.c = make(chan models.JobStatusChanged)
	return s.c, nil
}

type JobHandlerTestSuite struct {
	suite.Suite

	Api     humatest.TestAPI
	svc     *fakeJobService
	sub     *fakeJobSubscriber
	reqBody []byte
}

func TestJobHandlerTestSuite(t *testing.T) {
	suite.Run(t, new(JobHandlerTestSuite))
}

func (s *JobHandlerTestSuite) SetupTest() {
	_, s.Api = humatest.New(s.T(), api.HumaConfig(&api.Config{Name: "test", Version: "test"}, slog.Default()))
	s.svc = &fakeJobService{}
	s.sub = &fakeJobSubscriber{}
	api.NewJobHandler(slog.Default(), s.svc, s.sub, httpx.NewDraining()).RegisterHandler(s.Api)

	var err error
	s.reqBody, err = os.ReadFile("testdata/create-job-request.json")
	s.Require().NoError(err)
}

func (s *JobHandlerTestSuite) SetupSubTest() { s.SetupTest() }

func (s *JobHandlerTestSuite) putJob(body []byte) *http.Response {
	return s.Api.Put("/jobs/"+jobID, strings.NewReader(string(body))).Result()
}

func (s *JobHandlerTestSuite) getJob() *http.Response {
	return s.Api.Get("/jobs/" + jobID).Result()
}

func (s *JobHandlerTestSuite) decode(resp *http.Response, v any) {
	s.Require().NoError(json.NewDecoder(resp.Body).Decode(v))
}

func (s *JobHandlerTestSuite) streamJobStatus() string {
	return s.Api.Get("/jobs/" + jobID + "/status").Body.String()
}

// jobErrorEvent decodes the data of the stream's job_error event.
func (s *JobHandlerTestSuite) jobErrorEvent(stream string) api.JobStatusErrorEvent {
	_, after, found := strings.Cut(stream, "event: job_error\ndata: ")
	s.Require().True(found, "stream has no job_error event: %q", stream)
	data, _, _ := strings.Cut(after, "\n")
	var evt api.JobStatusErrorEvent
	s.Require().NoError(json.Unmarshal([]byte(data), &evt))
	return evt
}

func (s *JobHandlerTestSuite) TestCreateJob_New() {
	s.svc.job = models.Job{ID: jobID, Status: models.StatusPending, CreatedAt: createdAt}
	s.svc.created = true

	resp := s.putJob(s.reqBody)

	s.Equal(http.StatusCreated, resp.StatusCode)
	var body api.JobView
	s.decode(resp, &body)
	s.Equal(api.JobView{ID: jobID, Status: models.StatusPending, CreatedAt: createdAt}, body)

	var wantSpec models.JobSpec
	s.Require().NoError(json.Unmarshal(s.reqBody, &wantSpec))
	s.Equal(jobID, s.svc.gotID)
	s.Equal(wantSpec, s.svc.gotSpec)
}

func (s *JobHandlerTestSuite) TestCreateJob_ReplayReturnsStoredJob() {
	s.svc.job = models.Job{ID: jobID, Status: models.StatusDone, CreatedAt: createdAt}
	s.svc.created = false

	resp := s.putJob(s.reqBody)

	s.Equal(http.StatusOK, resp.StatusCode)
	var body api.JobView
	s.decode(resp, &body)
	s.Equal(api.JobView{ID: jobID, Status: models.StatusDone, CreatedAt: createdAt}, body)
}

func (s *JobHandlerTestSuite) TestInvalidID() {
	routes := map[string]func(path string) *http.Response{
		"create": func(path string) *http.Response {
			return s.Api.Put(path, strings.NewReader(string(s.reqBody))).Result()
		},
		"find": func(path string) *http.Response {
			return s.Api.Get(path).Result()
		},
	}
	for route, call := range routes {
		s.Run(route, func() {
			resp := call("/jobs/not-a-uuid")

			s.Equal(http.StatusUnprocessableEntity, resp.StatusCode)
			s.Zero(s.svc.calls, "service should not be called")
		})
	}
}

func (s *JobHandlerTestSuite) TestCreateJob_MissingCharacter() {
	var body map[string]any
	s.Require().NoError(json.Unmarshal(s.reqBody, &body))
	delete(body, "character")
	withoutCharacter, err := json.Marshal(body)
	s.Require().NoError(err)

	resp := s.putJob(withoutCharacter)

	s.Equal(http.StatusUnprocessableEntity, resp.StatusCode)
	s.Zero(s.svc.calls, "service should not be called")
}

func (s *JobHandlerTestSuite) TestServiceErrors() {
	wrapped := func(err error) error { return fmt.Errorf("create %s: %w", jobID, err) }
	cases := map[string]struct {
		call       func() *http.Response
		err        error
		wantStatus int
		wantDetail string
	}{
		"create/too many gearsets": {
			call: func() *http.Response { return s.putJob(s.reqBody) },
			err:  fmt.Errorf("%w: 900", job.ErrTooManyGearsets), wantStatus: http.StatusUnprocessableEntity,
		},
		"create/conflict": {
			call: func() *http.Response { return s.putJob(s.reqBody) },
			err:  wrapped(job.ErrConflict), wantStatus: http.StatusConflict,
			wantDetail: "job already exists with a different spec",
		},
		"create/invalid input": {
			call: func() *http.Response { return s.putJob(s.reqBody) },
			err:  wrapped(job.ErrInvalidInput), wantStatus: http.StatusUnprocessableEntity,
			wantDetail: "invalid job input",
		},
		"find/not found": {
			call: s.getJob,
			err:  wrapped(job.ErrNotFound), wantStatus: http.StatusNotFound,
			wantDetail: "job not found",
		},
		"find/invalid input": {
			call: s.getJob,
			err:  wrapped(job.ErrInvalidInput), wantStatus: http.StatusUnprocessableEntity,
			wantDetail: "invalid job input",
		},
	}
	for name, tc := range cases {
		s.Run(name, func() {
			s.svc.err = tc.err

			resp := tc.call()

			s.Equal(tc.wantStatus, resp.StatusCode)
			if tc.wantDetail != "" {
				var body huma.ErrorModel
				s.decode(resp, &body)
				s.Equal(tc.wantDetail, body.Detail, "detail should be fixed, not the wrapped error text")
			}
		})
	}
}

func (s *JobHandlerTestSuite) TestFindJobByID_Found() {
	dps := 123456.7
	s.svc.job = models.Job{
		ID:          jobID,
		Status:      models.StatusDone,
		CreatedAt:   createdAt,
		BaselineDPS: &dps,
		Gearsets: []models.GearsetResult{
			{JobID: jobID, ID: "gs-1", DPS: 130000, DPSStdErr: 12.5},
		},
	}

	resp := s.getJob()

	s.Equal(http.StatusOK, resp.StatusCode)
	s.Equal(jobID, s.svc.gotID)
	var body api.JobView
	s.decode(resp, &body)
	s.Equal(api.JobView{
		ID:          jobID,
		Status:      models.StatusDone,
		CreatedAt:   createdAt,
		BaselineDPS: &dps,
		Gearsets:    []api.GearsetView{{ID: "gs-1", DPS: 130000, DPSStdErr: 12.5}},
	}, body)
}

func (s *JobHandlerTestSuite) TestUnexpectedServiceError() {
	const secret = "connection to 10.0.0.5 refused"
	routes := map[string]func() *http.Response{
		"create": func() *http.Response { return s.putJob(s.reqBody) },
		"find":   s.getJob,
	}
	for route, call := range routes {
		s.Run(route, func() {
			s.svc.err = errors.New(secret)

			resp := call()

			s.Equal(http.StatusInternalServerError, resp.StatusCode)
			var body map[string]any
			s.decode(resp, &body)
			raw, _ := json.Marshal(body)
			s.NotContains(string(raw), secret, "internal error details must not reach the client")
		})
	}
}

func (s *JobHandlerTestSuite) TestJobStatusErrors() {
	const secret = "connection to 10.0.0.5 refused"
	unavailable := api.JobStatusErrorEvent{
		JobID:   jobID,
		Code:    api.JobStatusUnavailable,
		Message: "job status is temporarily unavailable",
	}
	cases := map[string]struct {
		subErr  error
		findErr error
		want    api.JobStatusErrorEvent
	}{
		"subscribe fails": {subErr: errors.New(secret), want: unavailable},
		"find fails":      {findErr: errors.New(secret), want: unavailable},
		"not found": {
			findErr: fmt.Errorf("find %s: %w", jobID, job.ErrNotFound),
			want:    api.JobStatusErrorEvent{JobID: jobID, Code: api.JobStatusNotFound, Message: "job not found"},
		},
	}
	for name, tc := range cases {
		s.Run(name, func() {
			s.sub.err = tc.subErr
			s.svc.err = tc.findErr

			stream := s.streamJobStatus()

			s.Equal(tc.want, s.jobErrorEvent(stream))
			s.NotContains(stream, secret, "internal error details must not reach the client")
		})
	}
}

func (s *JobHandlerTestSuite) TestOpenAPIDocumentsReplay() {
	replay := s.Api.OpenAPI().Paths["/jobs/{id}"].Put.Responses["200"]

	s.Require().NotNil(replay)
	s.Require().Contains(replay.Content, "application/json")
	s.Equal("#/components/schemas/JobView", replay.Content["application/json"].Schema.Ref)
}
