package api

import (
	"context"
	"log/slog"
	"net/http"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
)

type Handler interface {
	RegisterHandler(api huma.API)
}

const BasePath = "/api"

type Request[ReqBody any] struct {
	Body ReqBody
}

type Response[RespBody any] struct {
	Body RespBody
}

func NewLogMiddleware(log *slog.Logger) func(ctx huma.Context, next func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		log.Info("handling request",
			"method", ctx.Method(), "path", ctx.URL().Path, "request_id", requestID(ctx.Context()))
		next(ctx)
	}
}

const requestIDHeader = "X-Request-ID"

type requestIDKey struct{}

// assignRequestID reuses the X-Request-ID that Istio's gateway sets, so API logs
// line up with the gateway's access logs.
func assignRequestID(ctx huma.Context, next func(huma.Context)) {
	id, err := uuid.Parse(ctx.Header(requestIDHeader))
	if err != nil {
		id = uuid.NewV7()
	}
	ctx.SetHeader(requestIDHeader, id.String())
	next(huma.WithValue(ctx, requestIDKey{}, id.String()))
}

func requestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

func HumaConfig(config *Config, log *slog.Logger) huma.Config {
	cfg := huma.DefaultConfig(config.Name, config.Version)
	cfg.Transformers = append(cfg.Transformers, errorResponses(log))
	return cfg
}

// errorResponses tags every error with its request ID, so a client's report can
// be matched to the logs. 5xx details are logged instead of sent, because huma
// fills them with a handler's error text.
func errorResponses(log *slog.Logger) huma.Transformer {
	return func(ctx huma.Context, _ string, v any) (any, error) {
		em, ok := v.(*huma.ErrorModel)
		if !ok {
			return v, nil
		}
		out := *em
		id := requestID(ctx.Context())
		if id != "" {
			out.Instance = "urn:uuid:" + id
		}
		if em.Status >= http.StatusInternalServerError {
			var causes []string
			for _, d := range em.Errors {
				if d != nil {
					causes = append(causes, d.Message)
				}
			}
			log.ErrorContext(ctx.Context(), "request failed", "request_id", id,
				"operation", ctx.Operation().OperationID, "status", em.Status, "detail", em.Detail, "causes", causes)
			out.Errors = nil
		}
		return &out, nil
	}
}

func NewAPI(config *Config, log *slog.Logger, handlers []Handler) http.Handler {
	router := http.NewServeMux()

	api := humago.NewWithPrefix(router, BasePath, HumaConfig(config, log))
	api.UseMiddleware(assignRequestID, NewLogMiddleware(log))

	for _, handler := range handlers {
		handler.RegisterHandler(api)
	}

	return router
}
