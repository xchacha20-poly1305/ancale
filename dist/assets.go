//go:build ignore

// Build the platform icon files without an image toolchain.
package main

import (
	"encoding/binary"
	"os"

	"github.com/xchacha20-poly1305/ancale/internal/icon"
)

func write(path string, b []byte) {
	if err := os.WriteFile(path, b, 0644); err != nil {
		panic(err)
	}
}

func chunk(tag string, b []byte) []byte {
	return append(binary.BigEndian.AppendUint32([]byte(tag), uint32(len(b)+8)), b...)
}

func main() {
	write("artifacts/ancale.png", icon.PNG(true, 256))
	var icons []byte
	for i, tag := range []string{"ic07", "ic08", "ic09", "ic10"} {
		icons = append(icons, chunk(tag, icon.PNG(true, 128<<i))...)
	}
	write("artifacts/ancale.icns", chunk("icns", icons))
}
