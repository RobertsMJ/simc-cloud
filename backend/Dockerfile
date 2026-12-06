# syntax=docker/dockerfile:1

FROM golang:1.27-alpine3.23 AS build-deps
WORKDIR /app

COPY go.mod .
COPY go.sum .

RUN go mod download


FROM build-deps AS build
ARG SERVICE
COPY . .

RUN --mount=type=cache,target=/root/.cache/go-build CGO_ENABLED=0 \
    GOOS=linux \
    go build \
    -ldflags="-s -w" \
    -o main ./cmd/${SERVICE}/


# simc is a named context supplied by docker-bake.hcl: the simc image, with its runtime libraries and licenses.
FROM simc AS prod-simc

WORKDIR /app
COPY --from=build /app/main main
ENTRYPOINT ["./main"]
EXPOSE 8081

# For services that don't use simc at runtime
FROM alpine:3.25 AS prod

WORKDIR /app
COPY --from=build /app/main main
ENTRYPOINT ["./main"]
EXPOSE 8081
