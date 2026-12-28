//go:generate ../../dist/bake-icons.sh

package icon

import _ "embed"

var (
	//go:embed baked/online_32.png
	online32 []byte
	//go:embed baked/online_64.png
	online64 []byte
	//go:embed baked/online_128.png
	online128 []byte
	//go:embed baked/online_256.png
	online256 []byte
	//go:embed baked/online_512.png
	online512 []byte
	//go:embed baked/online_1024.png
	online1024 []byte

	//go:embed baked/offline_32.png
	offline32 []byte
	//go:embed baked/offline_64.png
	offline64 []byte
)

// PNG returns a pre-baked PNG icon for the requested online state and pixel size.
func PNG(online bool, size int) []byte {
	if !online {
		if size <= 32 {
			return offline32
		}
		return offline64
	}
	switch {
	case size <= 32:
		return online32
	case size <= 64:
		return online64
	case size <= 128:
		return online128
	case size <= 256:
		return online256
	case size <= 512:
		return online512
	default:
		return online1024
	}
}
