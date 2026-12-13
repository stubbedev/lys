package confined

import (
	"bytes"
	"errors"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/imagedecode/imagedecodetest"
)

// A lossless JPEG decodes to its samples; one whose scan's data ends
// before its samples do, at a marker or the data's end, fails as
// damaged rather than filling its last samples from zeros.
func TestALosslessJPEGCutShortFails(t *testing.T) {
	samples := make([]uint16, 32*16*2)
	for i := range samples {
		samples[i] = uint16(i * 37 % 4000)
	}
	full := imagedecodetest.LJ92(samples, 32, 16, 2, 14)
	j, err := decodeLJ92(full, len(samples))
	if err != nil || !slices.Equal(j.samples, samples) {
		t.Fatalf("the whole lossless JPEG: %v, its samples as coded %v", err, slices.Equal(j.samples, samples))
	}
	scan := bytes.Index(full, []byte{0xff, 0xda})
	half := scan + (len(full)-scan)/2
	marked := slices.Clone(full)
	copy(marked[half:], []byte{0xff, 0xd9})
	for name, data := range map[string][]byte{"ended by a marker": marked[:half+2], "cut short": full[:half]} {
		if _, err := decodeLJ92(data, len(samples)); !errors.Is(err, ErrDamaged) {
			t.Errorf("%s: %v, want damaged", name, err)
		}
	}
}
