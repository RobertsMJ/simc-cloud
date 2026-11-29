package api_test

import (
	"context"
	"log/slog"
	"testing"

	"github.com/RobertsMJ/simc-cloud/backend/api"
	"github.com/RobertsMJ/simc-cloud/backend/models"
	"github.com/danielgtaylor/huma/v2/humatest"
	"github.com/stretchr/testify/suite"
)

type stubJobService struct{}

var _ api.JobService = (*stubJobService)(nil)

func (s *stubJobService) Create(ctx context.Context, id string, spec models.JobSpec) (models.Job, error) {
	return models.Job{ID: id}, nil
}

func (s *stubJobService) FindByID(ctx context.Context, id string) (models.Job, error) {
	return models.Job{ID: id}, nil
}

type JobHandlerTestSuite struct {
	suite.Suite

	Api humatest.TestAPI
}

func TestJobHandlerTestSuite(t *testing.T) {
	suite.Run(t, new(JobHandlerTestSuite))
}

func (suite *JobHandlerTestSuite) SetupTest() {
	_, suite.Api = humatest.New(suite.T())
	log := slog.Default()
	jobSvc := &stubJobService{}
	handler := api.NewJobHandler(log, jobSvc)
	handler.RegisterHandler(suite.Api)
}
