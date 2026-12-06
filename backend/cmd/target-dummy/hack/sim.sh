#!/bin/sh
set -e
tmp="${TMPDIR:-/tmp}"
image=$(task --silent --dir "$(dirname "$0")/../../.." simc:ref)
exec docker run --rm --init --platform linux/amd64 --user "$(id -u):$(id -g)" -v "$tmp:$tmp" \
  "$image" "$@"
