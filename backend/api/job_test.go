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
	"testing/synctest"
	"time"

	"github.com/RobertsMJ/simc-cloud/backend/api"
	"github.com/RobertsMJ/simc-cloud/backend/job"
	"github.com/RobertsMJ/simc-cloud/backend/models"
	"github.com/RobertsMJ/simc-cloud/backend/platform/httpx"
	"github.com/RobertsMJ/simc-cloud/backend/simc"
	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"
	"github.com/stretchr/testify/suite"
)

const jobID = "0b6f4a7e-3c1d-4f7a-9e2b-5d8c1a6f3e90"

var createdAt = time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)

type fakeJobService struct {
	job        models.Job
	created    bool
	err        error
	beforeFind func()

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
	if s.beforeFind != nil {
		s.beforeFind()
	}
	s.calls++
	s.gotID = id
	return s.job, s.err
}

// fakeJobSubscriber returns a channel preloaded with events, so a stream's whole lifetime runs
// inside one synchronous request. The channel is closed after the events unless open is set.
type fakeJobSubscriber struct {
	events []models.JobStatusChanged
	open   bool
	err    error

	gotKey string
}

func (s *fakeJobSubscriber) Subscribe(_ context.Context, key string) (<-chan models.JobStatusChanged, error) {
	s.gotKey = key
	if s.err != nil {
		return nil, s.err
	}
	c := make(chan models.JobStatusChanged, len(s.events))
	for _, evt := range s.events {
		c <- evt
	}
	if !s.open {
		close(c)
	}
	return c, nil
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

type sseEvent struct{ name, data string }

// parseSSE splits a recorded stream into events, skipping comment-only blocks such as pings.
func parseSSE(stream string) []sseEvent {
	var events []sseEvent
	for block := range strings.SplitSeq(strings.TrimSpace(stream), "\n\n") {
		evt := sseEvent{name: "message"}
		for line := range strings.SplitSeq(block, "\n") {
			if name, ok := strings.CutPrefix(line, "event: "); ok {
				evt.name = name
			}
			if data, ok := strings.CutPrefix(line, "data: "); ok {
				evt.data = data
			}
		}
		if evt.data != "" {
			events = append(events, evt)
		}
	}
	return events
}

func (s *JobHandlerTestSuite) statusMessages(stream string) []api.JobStatusEvent {
	var got []api.JobStatusEvent
	for _, evt := range parseSSE(stream) {
		s.Require().Equal("message", evt.name, "unexpected event: %s", evt.data)
		var msg api.JobStatusEvent
		s.Require().NoError(json.Unmarshal([]byte(evt.data), &msg))
		got = append(got, msg)
	}
	return got
}

func (s *JobHandlerTestSuite) jobErrorEvent(stream string) api.JobStatusErrorEvent {
	events := parseSSE(stream)
	s.Require().Len(events, 1, "stream: %q", stream)
	s.Require().Equal("job_error", events[0].name)
	var evt api.JobStatusErrorEvent
	s.Require().NoError(json.Unmarshal([]byte(events[0].data), &evt))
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

func (s *JobHandlerTestSuite) TestCreateJob_OptionWithoutSlot() {
	cases := map[string]func(option map[string]any){
		"missing": func(option map[string]any) { delete(option, "slot") },
		"empty":   func(option map[string]any) { option["slot"] = "" },
	}
	for name, breakSlot := range cases {
		s.Run(name, func() {
			var body map[string]any
			s.Require().NoError(json.Unmarshal(s.reqBody, &body))
			breakSlot(body["options"].(map[string]any)["items"].([]any)[0].(map[string]any))
			withoutSlot, err := json.Marshal(body)
			s.Require().NoError(err)

			resp := s.putJob(withoutSlot)

			s.Equal(http.StatusUnprocessableEntity, resp.StatusCode)
			s.Zero(s.svc.calls, "service should not be called")
		})
	}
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
		Gearsets: []api.GearsetView{{
			ID:        "gs-1",
			Loadout:   simc.Loadout{Items: map[simc.ItemSlot]simc.Item{}},
			DPS:       130000,
			DPSStdErr: 12.5,
		}},
	}, body)
}

func (s *JobHandlerTestSuite) TestFindJobByID_OmitsEmptyItems() {
	staff := simc.Item{Slot: simc.SlotGroupWeapon, ID: 1}
	stored := map[simc.ItemSlot]simc.Item{
		simc.ItemSlotMainHand: staff,
		simc.ItemSlotOffHand:  simc.EmptyItem,
		simc.ItemSlotHead:     {Slot: simc.SlotGroupHead},
	}
	s.svc.job = models.Job{
		ID:       jobID,
		Status:   models.StatusDone,
		Gearsets: []models.GearsetResult{{ID: "gs-1", Loadout: simc.Loadout{Items: stored}}},
	}

	var body api.JobView
	s.decode(s.getJob(), &body)

	s.Require().Len(body.Gearsets, 1)
	s.Equal(map[simc.ItemSlot]simc.Item{simc.ItemSlotMainHand: staff}, body.Gearsets[0].Loadout.Items)
	s.Len(stored, 3, "the job itself must not change")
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

func (s *JobHandlerTestSuite) TestJobStatusEvents() {
	simErr := "simc exited with status 1"
	changed := func(st models.Status) models.JobStatusChanged {
		return models.JobStatusChanged{JobID: jobID, Status: st}
	}
	event := func(st models.Status) api.JobStatusEvent {
		return api.JobStatusEvent{JobID: jobID, Status: st}
	}
	cases := map[string]struct {
		snapshot models.Job
		events   []models.JobStatusChanged
		want     []api.JobStatusEvent
	}{
		"finished job sends only its final status": {
			snapshot: models.Job{ID: jobID, Status: models.StatusError, Error: &simErr},
			events:   []models.JobStatusChanged{changed(models.StatusInProgress)},
			want:     []api.JobStatusEvent{{JobID: jobID, Status: models.StatusError, Error: &simErr}},
		},
		"running job streams changes until a final status": {
			snapshot: models.Job{ID: jobID, Status: models.StatusPending},
			events:   []models.JobStatusChanged{changed(models.StatusInProgress), changed(models.StatusDone), changed(models.StatusInProgress)},
			want:     []api.JobStatusEvent{event(models.StatusPending), event(models.StatusInProgress), event(models.StatusDone)},
		},
		"failure while running carries its error": {
			snapshot: models.Job{ID: jobID, Status: models.StatusInProgress},
			events:   []models.JobStatusChanged{{JobID: jobID, Status: models.StatusError, Error: &simErr}},
			want:     []api.JobStatusEvent{event(models.StatusInProgress), {JobID: jobID, Status: models.StatusError, Error: &simErr}},
		},
		"stream ends when the subscription closes": {
			snapshot: models.Job{ID: jobID, Status: models.StatusPending},
			events:   []models.JobStatusChanged{changed(models.StatusInProgress)},
			want:     []api.JobStatusEvent{event(models.StatusPending), event(models.StatusInProgress)},
		},
	}
	for name, tc := range cases {
		s.Run(name, func() {
			s.svc.job = tc.snapshot
			s.sub.events = tc.events
			s.svc.beforeFind = func() {
				s.Equal(jobID, s.sub.gotKey, "must subscribe before reading the snapshot, or a change in between is lost")
			}

			s.Equal(tc.want, s.statusMessages(s.streamJobStatus()))
		})
	}
}

// Runs in a synctest bubble so an open stream can be observed without waiting: synctest.Wait
// returns once the handler is blocked, and a handler that ignores draining leaves the bubble
// deadlocked, which fails the test.
func (s *JobHandlerTestSuite) TestJobStatusEvents_EndOnDraining() {
	synctest.Test(s.T(), func(t *testing.T) {
		_, testAPI := humatest.New(t, api.HumaConfig(&api.Config{Name: "test", Version: "test"}, slog.Default()))
		draining := httpx.NewDraining()
		svc := &fakeJobService{job: models.Job{ID: jobID, Status: models.StatusInProgress}}
		api.NewJobHandler(slog.Default(), svc, &fakeJobSubscriber{open: true}, draining).RegisterHandler(testAPI)

		ended := make(chan struct{})
		go func() {
			defer close(ended)
			testAPI.Get("/jobs/" + jobID + "/status")
		}()
		synctest.Wait()

		draining.Start()
		synctest.Wait()

		select {
		case <-ended:
		default:
			t.Fatal("stream still open after draining started")
		}
	})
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

func (s *JobHandlerTestSuite) TestOpenAPIDocumentsEverySlotGroup() {
	var want []any
	for group := range simc.SlotsByGroup {
		want = append(want, string(group))
	}
	schema := s.Api.OpenAPI().Components.Schemas.Map()["Item"]

	s.Require().NotNil(schema)
	s.ElementsMatch(want, schema.Properties["slot"].Enum)
}
