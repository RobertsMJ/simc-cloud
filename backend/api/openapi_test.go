package api_test

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/RobertsMJ/simc-cloud/backend/api"
	"github.com/RobertsMJ/simc-cloud/backend/test"
	"github.com/stretchr/testify/suite"
)

type OpenAPITestSuite struct {
	suite.Suite

	handler http.Handler
}

func TestOpenAPITestSuite(t *testing.T) {
	suite.Run(t, new(OpenAPITestSuite))
}

func (s *OpenAPITestSuite) SetupTest() {
	log := slog.Default()
	// Registering routes never calls the services, so they can be nil.
	s.handler = api.NewAPI(&api.Config{Name: "SimC API", Version: "dev"}, log, []api.Handler{
		api.NewProfileHandler(log, nil),
		api.NewJobHandler(log, nil, nil, nil),
	})
}

func (s *OpenAPITestSuite) TestSpecMatchesGolden() {
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, api.BasePath+"/openapi.json", nil))
	s.Require().Equal(http.StatusOK, rec.Code)

	var actual map[string]any
	s.Require().NoError(json.Unmarshal(rec.Body.Bytes(), &actual))

	expected := test.GoldenValueJSON(s.T(), "openapi.json", actual)
	s.Equal(expected, actual, "API spec changed: run `task backend:test:update` and review the diff")
}
