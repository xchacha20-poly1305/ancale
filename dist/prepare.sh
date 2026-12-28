#!/bin/bash
set -euo pipefail
mkdir -p artifacts
go run dist/assets.go
go mod graph > artifacts/modules.txt
go list -m all >> artifacts/modules.txt
if grep -E '(^| )tailscale\.com(@| |$)' artifacts/modules.txt; then exit 1; fi
for arch in amd64 arm64; do
    go run dist/ghostty_lib.go "linux-$arch" "artifacts/lib/$arch/libghostty-vt.so"
    go run dist/ghostty_lib.go "darwin-$arch" "artifacts/lib/$arch/libghostty-vt.dylib"
done
