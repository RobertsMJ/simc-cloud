# syntax=docker/dockerfile:1
ARG TARGETARCH

# The upstream simc image is amd64-only, so other architectures build the same commit from source.
FROM scratch AS simc-amd64
COPY --from=simulationcraftorg/simc:1215-2026-10-23-73a372b /app/SimulationCraft/simc /simc

# No PGO, unlike simc's own Dockerfile: it doubled build time with no measurable runtime gain.
FROM alpine:3.24 AS simc-arm64
ARG SIMC_COMMIT=73a372b76188c703e48729caded3258cdc5b726b
RUN apk --no-cache add clang-dev curl-dev g++ make
ADD --unpack=true https://github.com/simulationcraft/simc/archive/${SIMC_COMMIT}.tar.gz /src
WORKDIR /src/simc-${SIMC_COMMIT}
RUN make -C engine release CXX=clang++ -j "$(nproc)" LTO_THIN=1 OPTS+="-Os -mtune=generic" && \
    cp engine/simc /simc

FROM simc-${TARGETARCH} AS simc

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


FROM alpine:3.25 AS simc-runtime
WORKDIR /app
RUN \
    apk --no-cache add  \
    libcurl \
    libgcc \
    libstdc++
COPY --from=simc /simc simc


FROM simc-runtime AS prod-simc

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
