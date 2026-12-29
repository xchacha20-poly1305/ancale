#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
export CGO_ENABLED=0
version=${VERSION:-$(git describe --tags --always --dirty 2>/dev/null || echo dev)}
version=${version#v}
mkdir -p artifacts
go run dist/assets.go
go mod graph > artifacts/modules.txt
go list -m all >> artifacts/modules.txt
if grep -E '(^| )tailscale\.com(@| |$)' artifacts/modules.txt; then exit 1; fi
build() {
 GOOS=$1 GOARCH=$2 go build -trimpath -ldflags "-X main.version=$version" -o "$3" ./cmd/ancale
 go version -m "$3" > "artifacts/$1-$2.txt"
 grep -F 'CGO_ENABLED=0' "artifacts/$1-$2.txt"
 if grep -F 'tailscale.com' "artifacts/$1-$2.txt"; then exit 1; fi
}
build linux amd64 artifacts/ancale
cp dist/{ancale.desktop,Trayscale-LICENSE} artifacts/
for arch in arm64 amd64; do
 bundle=artifacts/darwin-$arch/Ancale.app/Contents
 mkdir -p "$bundle"/{MacOS,Resources}
 cp dist/Info.plist "$bundle/"
 cp artifacts/ancale.icns dist/Trayscale-LICENSE "$bundle/Resources/"
 go run dist/ghostty_lib.go "darwin-$arch" "$bundle/Resources/libghostty-vt.dylib"
 build darwin "$arch" "$bundle/MacOS/ancale"
done
