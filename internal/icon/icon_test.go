package icon

import (
	"bytes"
	"image/png"
	"testing"
)

func TestPNG(t *testing.T) {
	cases := []struct {
		on   bool
		size int
		want int
	}{
		{true, 32, 32},
		{true, 64, 64},
		{true, 128, 128},
		{true, 256, 256},
		{true, 512, 512},
		{true, 1024, 1024},
		{false, 32, 32},
		{false, 64, 64},
	}
	for _, tc := range cases {
		raw := PNG(tc.on, tc.size)
		cfg, err := png.DecodeConfig(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("PNG(on=%v, size=%d): decode failed: %v", tc.on, tc.size, err)
		}
		if cfg.Width != tc.want || cfg.Height != tc.want {
			t.Errorf("PNG(on=%v, size=%d): got %dx%d, want %dx%d", tc.on, tc.size, cfg.Width, cfg.Height, tc.want, tc.want)
		}
	}
	if bytes.Equal(PNG(true, 32), PNG(false, 32)) {
		t.Error("online and offline 32px icons must differ")
	}
}
