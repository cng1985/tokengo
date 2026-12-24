#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
node scripts/build-frontend.mjs all
pkg=github.com/cng1985/tokengo/internal/app
CGO_ENABLED=0 go build -tags nomsgpack -ldflags "-X $pkg.Version=${VERSION:-dev} -X $pkg.Commit=$(git rev-parse --short HEAD) -X $pkg.Built=$(date -u +%FT%TZ)" -o tokengo ./cmd/server
