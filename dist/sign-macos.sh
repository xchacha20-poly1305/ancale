#!/bin/bash
set -euo pipefail
cd artifacts/release
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
for arch in amd64 arm64; do
    archives=(ancale_*_darwin_"$arch".tar.gz)
    archive=${archives[0]}
    version=${archive#ancale_}
    version=${version%_darwin_*}
    version=${version%%[-+]*}
    stage=$work/$arch
    app=$stage/Ancale.app
    contents=$app/Contents
    resources=$contents/Resources
    mkdir -p "$contents/MacOS" "$resources"
    tar -xzf "$archive" -C "$stage"
    mv "$stage/ancale" "$contents/MacOS/"
    mv "$stage/dist/Info.plist" "$contents/"
    mv "$stage/dist/"*-LICENSE "$stage/artifacts/ancale.icns" "$stage/libghostty-vt.dylib" "$resources/"
    plutil -replace CFBundleShortVersionString -string "$version" "$contents/Info.plist"
    plutil -replace CFBundleVersion -string "$GITHUB_RUN_NUMBER" "$contents/Info.plist"
    codesign --force --sign - "$resources/libghostty-vt.dylib"
    codesign --force --sign - "$app"
    codesign --verify --deep --strict "$app"
    ditto -c -k --keepParent "$app" "${archive%.tar.gz}.app.zip"
done
