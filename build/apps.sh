#!/bin/bash
set -euo pipefail
repo=$(cd "$(dirname "$0")/.." && pwd)
mkdir -p out
docker run --rm -v "$repo/src:/src:ro" -v "$repo/fallback:/fallback:ro" -v "$repo/cmd:/cmd:ro" -v "$PWD/out:/out" -v luma-release-go:/go -v luma-release-cache:/root/.cache/go-build -e CGO_ENABLED=0 -w /src golang:1.26-alpine sh -ec '
build(){ GOARCH=arm GOARM=7 go build -trimpath -ldflags="-s -w" -o "/out/$1" "$2"; }
go test -count=1 ./...
go vet ./...
build luma .
build weather /cmd/weather/main.go
build luma-rpc /cmd/rpc/main.go
go build -trimpath -o /out/render .
cd /fallback
go test ./...
build slideshow.original .
'
