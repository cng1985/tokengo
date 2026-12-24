#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
for site in web web-admin; do
 npm --prefix "$site" ci --no-audit --no-fund
 npm --prefix "$site" run build
done
CGO_ENABLED=1 go build -tags nomsgpack -o tokengo ./cmd/server
