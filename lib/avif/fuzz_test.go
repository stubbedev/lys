package avif

import (
	"errors"
	"testing"
)

// The container parser fails with ErrMalformed or ErrUnsupported on any
// input it does not accept, and never panics, whatever the bytes.
func FuzzProbe(f *testing.F) {
	for _, name := range []string{"animated.avif", "grid.avif", "alpha-premultiplied.avif", "transformed.avif", "progressive.avif", "yuv400-8.avif"} {
		f.Add(fixture(f, name))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		if _, err := Probe(data); err != nil && !errors.Is(err, ErrMalformed) && !errors.Is(err, ErrUnsupported) {
			t.Fatalf("an error of neither kind: %v", err)
		}
	})
}
