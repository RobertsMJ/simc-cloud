#!/bin/sh
# Runs the simc from the last `task backend:build`.
tmp="${TMPDIR:-/tmp}"
exec docker run --rm --init --entrypoint simc --user "$(id -u):$(id -g)" -v "$tmp:$tmp" \
  registry.localhost:5000/simc/target-dummy:dev "$@"
