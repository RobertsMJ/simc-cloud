package api_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"testing"

	"github.com/RobertsMJ/simc-cloud/backend/api"
	"github.com/RobertsMJ/simc-cloud/backend/profile"
	"github.com/RobertsMJ/simc-cloud/backend/simc"
	"github.com/danielgtaylor/huma/v2/humatest"
	"github.com/stretchr/testify/suite"
)

type ApiHandlerTestSuite struct {
	suite.Suite

	Api humatest.TestAPI
}

func TestApiHandlerTestSuite(t *testing.T) {
	suite.Run(t, new(ApiHandlerTestSuite))
}

func (suite *ApiHandlerTestSuite) SetupTest() {
	log := slog.Default()
	_, suite.Api = humatest.New(suite.T(), api.HumaConfig(&api.Config{Name: "test", Version: "test"}, log))
	profileSvc := profile.NewService(log)
	profileHandler := api.NewProfileHandler(log, profileSvc)
	profileHandler.RegisterHandler(suite.Api)
}

func (suite *ApiHandlerTestSuite) TestPostProfile_Stub() {

	inProfile, err := os.ReadFile("testdata/kestw.simc")
	suite.NoError(err)

	doc, err := simc.Parse(bytes.NewReader(inProfile))
	suite.NoError(err)
	expected := api.ProfileResponseBody{
		Profile: doc,
	}

	resp := suite.Api.Post("/profile", bytes.NewReader(inProfile))

	var actual api.ProfileResponseBody
	err = json.Unmarshal(resp.Body.Bytes(), &actual)
	suite.NoError(err, "should unmarshal response body")

	suite.Equal(http.StatusOK, resp.Code)
	suite.Equal(expected, actual)
}
