package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"reflect"
	"time"

	"github.com/RobertsMJ/simc-cloud/backend/job"
	"github.com/RobertsMJ/simc-cloud/backend/models"
	"github.com/RobertsMJ/simc-cloud/backend/platform/httpx"
	"github.com/RobertsMJ/simc-cloud/backend/simc"
	"github.com/RobertsMJ/simc-cloud/backend/transport/queue"
	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/sse"
)

type JobService interface {
	Create(ctx context.Context, id string, spec models.JobSpec) (job models.Job, created bool, err error)
	FindByID(ctx context.Context, id string) (models.Job, error)
}

// JobView is separate from models.Job so the API doesn't change with the database schema.
type JobView struct {
	ID                string        `json:"id" format:"uuid"`
	Status            models.Status `json:"status" enum:"pending,in_progress,done,error"`
	CreatedAt         time.Time     `json:"created_at"`
	CompletedAt       *time.Time    `json:"completed_at,omitempty"`
	SimcVersion       *string       `json:"simc_version,omitempty"`
	BaselineDPS       *float64      `json:"baseline_dps,omitempty"`
	BaselineDPSStdErr *float64      `json:"baseline_dps_std_err,omitempty"`
	Error             *string       `json:"error,omitempty"`
	Gearsets          []GearsetView `json:"gearsets,omitempty" nullable:"false"`
}

type GearsetView struct {
	ID        string       `json:"id"`
	Loadout   simc.Loadout `json:"loadout"`
	DPS       float64      `json:"dps"`
	DPSStdErr float64      `json:"dps_std_err"`
}

func newJobView(j models.Job) JobView {
	var gearsets []GearsetView
	for _, g := range j.Gearsets {
		gearsets = append(gearsets, GearsetView{ID: g.ID, Loadout: newLoadoutView(g.Loadout), DPS: g.DPS, DPSStdErr: g.DPSStdErr})
	}
	return JobView{
		ID:                j.ID,
		Status:            j.Status,
		CreatedAt:         j.CreatedAt,
		CompletedAt:       j.CompletedAt,
		SimcVersion:       j.SimcVersion,
		BaselineDPS:       j.BaselineDPS,
		BaselineDPSStdErr: j.BaselineDPSStdErr,
		Error:             j.Error,
		Gearsets:          gearsets,
	}
}

// newLoadoutView drops empty items, so a client sees an empty slot only as a missing key.
func newLoadoutView(l simc.Loadout) simc.Loadout {
	items := make(map[simc.ItemSlot]simc.Item, len(l.Items))
	for slot, item := range l.Items {
		if !item.IsEmpty() {
			items[slot] = item
		}
	}
	l.Items = items
	return l
}

type JobHandler struct {
	log        *slog.Logger
	jobService JobService
	jobEvents  queue.Subscriber[models.JobStatusChanged]

	draining *httpx.Draining
}

var _ Handler = (*JobHandler)(nil)

func NewJobHandler(log *slog.Logger, jobService JobService, jobEvents queue.Subscriber[models.JobStatusChanged], draining *httpx.Draining) *JobHandler {
	return &JobHandler{
		log:        log,
		jobService: jobService,
		jobEvents:  jobEvents,
		draining:   draining,
	}
}

func (h *JobHandler) RegisterHandler(api huma.API) {
	replayed := &huma.Response{
		Description: "The job already exists with this spec",
		Content: map[string]*huma.MediaType{
			"application/json": {Schema: api.OpenAPI().Components.Schemas.Schema(reflect.TypeFor[JobView](), true, "")},
		},
	}
	huma.Register(api, huma.Operation{
		OperationID:   "create-job",
		Method:        http.MethodPut,
		Path:          "/jobs/{id}",
		DefaultStatus: http.StatusCreated,
		Responses:     map[string]*huma.Response{"200": replayed},
		Errors:        []int{http.StatusConflict, http.StatusUnprocessableEntity},
	}, h.HandleCreateJob)
	huma.Register(api, huma.Operation{
		OperationID: "find-job-by-id",
		Method:      http.MethodGet,
		Path:        "/jobs/{id}",
		Errors:      []int{http.StatusNotFound, http.StatusUnprocessableEntity},
	}, h.HandleFindJobByID)
	sse.Register(
		api,
		huma.Operation{
			OperationID: "job-status-events",
			Method:      http.MethodGet,
			Path:        "/jobs/{id}/status",
			Description: jobStatusEventsDescription,
		},
		map[string]any{
			"message":   JobStatusEvent{},
			"job_error": JobStatusErrorEvent{},
		},
		h.HandleJobStatusEvents,
	)
}

type CreateJobRequest struct {
	ID   string `path:"id" format:"uuid"`
	Body models.JobSpec
}
type CreateJobResponse struct {
	Status int
	Body   JobView
}

func (h *JobHandler) HandleCreateJob(ctx context.Context, request *CreateJobRequest) (*CreateJobResponse, error) {
	j, created, err := h.jobService.Create(ctx, request.ID, request.Body)
	if err != nil {
		return nil, jobError(err)
	}

	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	return &CreateJobResponse{Status: status, Body: newJobView(j)}, nil
}

type FindJobByIDRequest struct {
	ID string `path:"id" format:"uuid"`
}
type FindJobByIDResponse = Response[JobView]

func (h *JobHandler) HandleFindJobByID(ctx context.Context, request *FindJobByIDRequest) (*FindJobByIDResponse, error) {
	j, err := h.jobService.FindByID(ctx, request.ID)
	if err != nil {
		return nil, jobError(err)
	}
	return &FindJobByIDResponse{Body: newJobView(j)}, nil
}

func jobError(err error) error {
	switch {
	case errors.Is(err, job.ErrNotFound):
		return huma.Error404NotFound(job.ErrNotFound.Error())
	case errors.Is(err, job.ErrConflict):
		return huma.Error409Conflict(job.ErrConflict.Error())
	case errors.Is(err, job.ErrInvalidInput):
		return huma.Error422UnprocessableEntity(job.ErrInvalidInput.Error())
	case errors.Is(err, job.ErrTooManyGearsets):
		return huma.Error422UnprocessableEntity(err.Error()) // carries the gearset count
	}
	return err
}

const jobStatusEventsDescription = `Streams status changes, starting with the current status. Events may repeat.

Call close() after status "done" or "error", or a "job_error" with code "not_found". Otherwise let
EventSource reconnect. Each connection starts from the current status.`

type SubscribeJobStatusRequest struct {
	ID string `path:"id" format:"uuid"`
}

// JobStatusEvent is separate from models.JobStatusChanged so the API doesn't change with the queue message.
type JobStatusEvent struct {
	JobID  string        `json:"job_id" format:"uuid"`
	Status models.Status `json:"status" enum:"pending,in_progress,done,error"`
	Error  *string       `json:"error,omitempty"`
}

type JobStatusErrorCode string

const (
	// JobStatusNotFound is permanent, so the client should stop reconnecting.
	JobStatusNotFound JobStatusErrorCode = "not_found"
	// JobStatusUnavailable is transient, so reconnecting may succeed.
	JobStatusUnavailable JobStatusErrorCode = "unavailable"
)

// JobStatusErrorEvent carries a fixed code and message. Error details are logged under the
// request ID, never sent, matching how errorResponses treats REST errors.
type JobStatusErrorEvent struct {
	JobID     string             `json:"job_id" format:"uuid"`
	Code      JobStatusErrorCode `json:"code" enum:"not_found,unavailable"`
	Message   string             `json:"message"`
	RequestID string             `json:"request_id,omitempty"`
}

func (h *JobHandler) sendJobStatusError(ctx context.Context, send sse.Sender, jobID string, err error) {
	evt := JobStatusErrorEvent{JobID: jobID, RequestID: requestID(ctx)}
	if errors.Is(err, job.ErrNotFound) {
		evt.Code, evt.Message = JobStatusNotFound, job.ErrNotFound.Error()
	} else {
		h.log.Error("job status events failed", "job_id", jobID, "request_id", evt.RequestID, "error", err)
		evt.Code, evt.Message = JobStatusUnavailable, "job status is temporarily unavailable"
	}
	if err := send.Data(evt); err != nil {
		h.log.Warn("failed to send job status error event", "error", err)
	}
}

func (h *JobHandler) HandleJobStatusEvents(ctx context.Context, request *SubscribeJobStatusRequest, send sse.Sender) {
	ctx, cancel := h.draining.WithContext(ctx)
	defer cancel()

	events, err := h.jobEvents.Subscribe(ctx, request.ID)
	if err != nil {
		h.sendJobStatusError(ctx, send, request.ID, err)
		return
	}

	job, err := h.jobService.FindByID(ctx, request.ID)
	if err != nil {
		h.sendJobStatusError(ctx, send, request.ID, err)
		return
	}
	if err := send.Data(JobStatusEvent{
		JobID:  job.ID,
		Status: job.Status,
		Error:  job.Error,
	}); err != nil {
		// handle send error if needed
		h.log.Warn("failed to send job status changed event", "error", err)
		return
	}

	if job.Status.IsTerminal() {
		return
	}

	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case evt, ok := <-events:
			if !ok {
				return
			}
			if err := send.Data(JobStatusEvent(evt)); err != nil {
				h.log.Warn("failed to send job status changed event", "error", err)
				return
			}
			if evt.Status.IsTerminal() {
				return
			}
		case <-ctx.Done():
			h.log.Info("context done, stopping job status events")
			return
		case <-ticker.C:
			if err := send.Comment("ping"); err != nil {
				h.log.Warn("failed to send ping", "error", err)
				return
			}
		}
	}

}
