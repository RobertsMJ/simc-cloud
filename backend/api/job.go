package api

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"time"

	"github.com/RobertsMJ/simc-cloud/backend/job"
	"github.com/RobertsMJ/simc-cloud/backend/models"
	"github.com/RobertsMJ/simc-cloud/backend/simc"
	"github.com/danielgtaylor/huma/v2"
)

type JobService interface {
	Create(ctx context.Context, id string, spec models.JobSpec) (job models.Job, created bool, err error)
	FindByID(ctx context.Context, id string) (models.Job, error)
}

type JobHandler struct {
	jobService JobService
}

var _ Handler = (*JobHandler)(nil)

func NewJobHandler(jobService JobService) *JobHandler {
	return &JobHandler{jobService: jobService}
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
}

// JobView is separate from models.Job so the API doesn't change with the database schema.
type JobView struct {
	ID                string        `json:"id" format:"uuid"`
	Status            models.Status `json:"status" enum:"pending,done,error"`
	CreatedAt         time.Time     `json:"created_at"`
	CompletedAt       *time.Time    `json:"completed_at,omitempty"`
	SimcVersion       *string       `json:"simc_version,omitempty"`
	BaselineDPS       *float64      `json:"baseline_dps,omitempty"`
	BaselineDPSStdErr *float64      `json:"baseline_dps_std_err,omitempty"`
	Error             *string       `json:"error,omitempty"`
	Gearsets          []GearsetView `json:"gearsets,omitempty"`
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
		gearsets = append(gearsets, GearsetView{ID: g.ID, Loadout: g.Loadout, DPS: g.DPS, DPSStdErr: g.DPSStdErr})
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
