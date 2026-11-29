package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	"github.com/RobertsMJ/simc-cloud/backend/api"
	"github.com/danielgtaylor/huma/v2"
	"github.com/stretchr/testify/suite"
)

const internalCause = "connection to 10.0.0.5 refused"

type stubHandler struct{}

func (stubHandler) RegisterHandler(a huma.API) {
	huma.Get(a, "/ok", func(context.Context, *struct{}) (*struct{}, error) {
		return nil, nil
	})
	huma.Get(a, "/fail", func(context.Context, *struct{}) (*struct{}, error) {
		return nil, errors.New(internalCause)
	})
	huma.Get(a, "/missing", func(context.Context, *struct{}) (*struct{}, error) {
		return nil, huma.Error404NotFound("nothing here")
	})
}

type RequestIDTestSuite struct {
	suite.Suite

	logs    bytes.Buffer
	handler http.Handler
}

func TestRequestIDTestSuite(t *testing.T) {
	suite.Run(t, new(RequestIDTestSuite))
}

func (s *RequestIDTestSuite) SetupTest() {
	s.logs.Reset()
	log := slog.New(slog.NewJSONHandler(&s.logs, nil))
	s.handler = api.NewAPI(&api.Config{Name: "test", Version: "test"}, log, []api.Handler{stubHandler{}})
}

func (s *RequestIDTestSuite) SetupSubTest() { s.SetupTest() }

func (s *RequestIDTestSuite) get(path, requestID string) *http.Response {
	req := httptest.NewRequest(http.MethodGet, api.BasePath+path, nil)
	if requestID != "" {
		req.Header.Set("X-Request-ID", requestID)
	}
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, req)
	return rec.Result()
}

func (s *RequestIDTestSuite) logLines(msg string) []map[string]any {
	var lines []map[string]any
	for line := range strings.Lines(s.logs.String()) {
		var entry map[string]any
		s.Require().NoError(json.Unmarshal([]byte(line), &entry))
		if entry["msg"] == msg {
			lines = append(lines, entry)
		}
	}
	return lines
}

func (s *RequestIDTestSuite) TestGeneratesIDWhenAbsent() {
	resp := s.get("/ok", "")

	_, err := uuid.Parse(resp.Header.Get("X-Request-ID"))
	s.NoError(err, "response should carry a generated UUID")
}

func (s *RequestIDTestSuite) TestInboundID() {
	const inbound = "0b6f4a7e-3c1d-4f7a-9e2b-5d8c1a6f3e90"
	cases := map[string]struct {
		inbound string
		want    func(got string)
	}{
		"uuid is kept":          {inbound, func(got string) { s.Equal(inbound, got) }},
		"uuid is canonicalized": {strings.ToUpper(inbound), func(got string) { s.Equal(inbound, got) }},
		"non-uuid is replaced": {"abc", func(got string) {
			s.NotEqual("abc", got)
			_, err := uuid.Parse(got)
			s.NoError(err)
		}},
	}
	for name, tc := range cases {
		s.Run(name, func() {
			resp := s.get("/ok", tc.inbound)

			tc.want(resp.Header.Get("X-Request-ID"))
		})
	}
}

func (s *RequestIDTestSuite) TestRequestLogCarriesID() {
	resp := s.get("/ok", "")

	lines := s.logLines("handling request")
	s.Require().Len(lines, 1)
	s.Equal(resp.Header.Get("X-Request-ID"), lines[0]["request_id"])
}

func (s *RequestIDTestSuite) TestErrorBodyCarriesID() {
	for _, path := range []string{"/fail", "/missing"} {
		s.Run(path, func() {
			resp := s.get(path, "")

			var body huma.ErrorModel
			s.Require().NoError(json.NewDecoder(resp.Body).Decode(&body))
			s.Equal("urn:uuid:"+resp.Header.Get("X-Request-ID"), body.Instance)
		})
	}
}

func (s *RequestIDTestSuite) TestServerErrorIsLoggedNotSent() {
	resp := s.get("/fail", "")

	s.Equal(http.StatusInternalServerError, resp.StatusCode)
	var body bytes.Buffer
	_, err := body.ReadFrom(resp.Body)
	s.Require().NoError(err)
	s.NotContains(body.String(), internalCause)

	lines := s.logLines("request failed")
	s.Require().Len(lines, 1)
	s.Equal(resp.Header.Get("X-Request-ID"), lines[0]["request_id"])
	s.Contains(lines[0]["causes"], internalCause)
}
