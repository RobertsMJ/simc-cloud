# syntax=docker/dockerfile:1

FROM golang:1.27-alpine3.23 AS build-deps
WORKDIR /app

COPY go.mod .
COPY go.sum .

RUN go mod download


FROM build-deps AS build
ARG SERVICE
ARG REVISION
COPY . .

RUN --mount=type=cache,target=/root/.cache/go-build CGO_ENABLED=0 \
    GOOS=linux \
    go build \
    -ldflags="-s -w" \
    -o main ./cmd/${SERVICE}/

# gamedata is GPL-3.0, derived from simc's game data: a binary that links it, or a package under it, is conveyed
# under the GPLv3 as a whole, which requires the license and directions to the corresponding source. Binaries that
# don't link it get none.
# `go list "$pkg"` fails the build if gamedata moves, rather than silently shipping no notice.
RUN pkg=github.com/RobertsMJ/simc-cloud/backend/gamedata && \
    mkdir /licenses && \
    go list "$pkg" > /dev/null && \
    go list -deps ./cmd/${SERVICE}/ > /tmp/deps && \
    if grep -qE "^$pkg(/|\$)" /tmp/deps; then \
      if [ -z "$REVISION" ] || [ "$REVISION" = unknown ]; then \
        echo "REVISION must name the commit this image is built from" >&2; exit 1; \
      fi && \
      cp gamedata/COPYING gamedata/NOTICE /licenses/ && \
      printf '%s\n' \
        "This binary includes GPL-3.0 material derived from SimulationCraft; see NOTICE and COPYING." \
        "" \
        "Corresponding source: https://github.com/RobertsMJ/simc-cloud/tree/${REVISION}" \
        "Built by backend/Taskfile.yaml, backend/docker-bake.hcl and backend/Dockerfile at that commit, with build argument SERVICE=${SERVICE}." \
        "Third-party Go modules linked into it are the versions pinned in backend/go.sum at that commit, available from https://proxy.golang.org." \
        > /licenses/SOURCE; \
    fi

# simc is a named context supplied by docker-bake.hcl.
FROM simc AS prod-simc

WORKDIR /app
COPY --from=build /app/main main
COPY --from=build /licenses /usr/share/licenses/simc-cloud
ENTRYPOINT ["./main"]
EXPOSE 8081

# For services that don't use simc at runtime
FROM alpine:3.25 AS prod

WORKDIR /app
COPY --from=build /app/main main
COPY --from=build /licenses /usr/share/licenses/simc-cloud
ENTRYPOINT ["./main"]
EXPOSE 8081
