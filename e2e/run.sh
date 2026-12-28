#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
[[ $(go env GOOS)/$(go env GOARCH) == linux/amd64 ]] || { echo "E2E requires Linux AMD64" >&2; exit 1; }
export CGO_ENABLED=0
mkdir -p artifacts/e2e
work=$(mktemp -d "$PWD/artifacts/e2e/build-XXXXXXXX")
trap 'rm -rf "$work"' EXIT
case $# in
    0)
        go build -o "$work/ancale" ./cmd/ancale
        go version -m "$work/ancale" > "$work/build-info"
        ;;
    1)
        cp -- "$1" "$work/ancale.deb"
        sha256sum -- "$1" > "$work/build-info"
        printf './e2e/run.sh %q\n' "$1" > "$work/reproduce.txt"
        ;;
    *) echo "Usage: ./e2e/run.sh [amd64.deb]" >&2; exit 1 ;;
esac
cd e2e
go run . "$work"
