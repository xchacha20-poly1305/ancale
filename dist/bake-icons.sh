#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."

if ! command -v rsvg-convert >/dev/null 2>&1; then
	echo "rsvg-convert is required to bake icons from SVG" >&2
	exit 1
fi

out="internal/icon/baked"
mkdir -p "$out"

for size in 32 64 128 256 512 1024; do
	rsvg-convert -w "$size" -h "$size" internal/icon/online.svg -o "$out/online_${size}.png"
done

for size in 32 64; do
	rsvg-convert -w "$size" -h "$size" internal/icon/offline.svg -o "$out/offline_${size}.png"
done
