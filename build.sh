#!/bin/sh
set -eu
cd "$(dirname "$0")"
export CGO_ENABLED=0
go test -count=1 ./...
go vet ./...
node tests/web.mjs
node tests/view.mjs
for f in pkg/init pkg/install.sh pkg/remove.sh; do sh -n "$f"; done
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
GOOS=linux GOARCH=arm64 go build -buildvcs=false -trimpath -ldflags='-s -w -buildid=' -o "$stage/campuslink" .
python3 package.py "$stage/campuslink"
