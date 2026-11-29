package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"uuid"

	"github.com/RobertsMJ/simc-cloud/backend/models"
	"github.com/danielgtaylor/huma/v2"
	"github.com/go-playground/validator/v10"
)

type JobService interface {
	Create(context.Context, string, models.JobSpec) (models.Job, error)
	FindByID(context.Context, string) (models.Job, error)
}

type JobHandler struct {
	log        *slog.Logger
	jobService JobService
}

var _ Handler = (*JobHandler)(nil)

func NewJobHandler(log *slog.Logger, jobService JobService) *JobHandler {
	return &JobHandler{
		log:        log,
		jobService: jobService,
	}
}

func (h JobHandler) RegisterHandler(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "create-job",
		Method:      http.MethodPut,
		Path:        "/jobs/{id}",
	}, h.HandleCreateJob)
	huma.Register(api, huma.Operation{
		OperationID: "find-job-by-id",
		Method:      http.MethodGet,
		Path:        "/jobs/{id}",
	}, h.HandleFindJobByID)
}

type CreateJobRequest struct {
	ID   string `path:"id"`
	Body models.JobSpec
}
type CreateJobResponseBody struct {
	Id string `json:"id"`
}
type CreateJobResponse = Response[CreateJobResponseBody]

func (h *JobHandler) HandleCreateJob(ctx context.Context, request *CreateJobRequest) (*CreateJobResponse, error) {
	// A job request should contain a character, baseline gear, and selected gear options
	// validate the request to confirm we have all expected configuration
	validate := validator.New()
	if err := validate.Struct(request.Body); err != nil {
		var validationErrors validator.ValidationErrors
		errors.As(err, &validationErrors)
		return nil, validationErrors
	}

	// job ID is required and must be a valid UUID
	// provided by the caller for idempotency
	if request.ID == "" {
		return nil, errors.New("missing job ID")
	}
	_, err := uuid.Parse(request.ID)
	if err != nil {
		return nil, errors.New("invalid job ID")
	}

	job, err := h.jobService.Create(ctx, request.ID, request.Body)
	if err != nil {
		return nil, err
	}

	return &CreateJobResponse{
		Body: CreateJobResponseBody{
			Id: job.ID,
		},
	}, nil
}

type FindJobByIDRequest struct {
	ID string `path:"id"`
}
type FindJobByIDResponse = Response[models.Job]

func (h *JobHandler) HandleFindJobByID(ctx context.Context, request *FindJobByIDRequest) (*FindJobByIDResponse, error) {
	if request.ID == "" {
		return nil, errors.New("missing job ID")
	}
	_, err := uuid.Parse(request.ID)
	if err != nil {
		return nil, errors.New("invalid job ID")
	}

	job, err := h.jobService.FindByID(ctx, request.ID)
	if err != nil {
		return nil, err
	}
	return &FindJobByIDResponse{
		Body: job,
	}, nil
}
