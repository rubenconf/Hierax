#!/usr/bin/env bash
root=$(cd "$(dirname "$0")" && pwd -W 2>/dev/null || pwd); t=$root/.tools
export GOFLAGS=-trimpath CGO_ENABLED=0
[ -x "$t/go/bin/go" ] || [ -x "$t/go/bin/go.exe" ] || exec go "$@"
export GOROOT=$t/go GOPATH=$t/gopath GOCACHE=$t/cache GOENV=off GOTOOLCHAIN=local APPDATA=$t/config
exec "$t/go/bin/go" "$@"
