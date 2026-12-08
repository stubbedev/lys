package libraw_test

import (
	"testing"

	"github.com/stubbedev/lys/lib/third_party/libraw"
)

// A raw image's visible size is LibRaw 0.22.3's (raw-identify -v on ARWs
// of these models and sizes): its width less the columns its raw width
// trims, a model's own trim before its raw width's, the trim its height
// picks, its height less a model's rows; a camera of no crop shows
// whole.
func TestRawImagesCropAsLibRawCropsThem(t *testing.T) {
	for _, c := range []struct {
		model        string
		w, h         int
		wantW, wantH int
		black        bool
	}{
		{"ILCE-7S", 4288, 64, 4256, 64, false},
		{"DSLR-A350", 4600, 64, 4600, 60, true},
		{"DSLR-A290", 4600, 64, 4600, 64, true},
		{"NEX-5N", 4928, 3279, 4920, 3279, false},
		{"SLT-A99", 4928, 3300, 4928, 3300, false},
		{"DSC-RX100", 5504, 3666, 5496, 3666, false},
		{"DSC-RX100", 5504, 3664, 5472, 3664, false},
		{"ILCE-7M3", 6048, 64, 6024, 64, false},
		{"DSC-RX1", 6048, 64, 6018, 64, false},
		{"ILCE-7R", 7392, 64, 7362, 64, false},
		{"ILCE-7RM3", 8000, 64, 7968, 64, false},
		{"ILCE-7RM4", 9600, 64, 9568, 64, false},
		{"ILCE-7M4", 7168, 5120, 7028, 4688, false},
	} {
		crop, ok := libraw.CropOf("Sony", c.model, c.w, c.h)
		if !ok {
			t.Errorf("%s %dx%d has no crop", c.model, c.w, c.h)
			continue
		}
		if w, h := crop.Size(c.w, c.h); w != c.wantW || h != c.wantH || crop.SetsBlack != c.black {
			t.Errorf("%s %dx%d shows %dx%d (black %v), want %dx%d (black %v)", c.model, c.w, c.h, w, h, crop.SetsBlack, c.wantW, c.wantH, c.black)
		}
	}
	if crop, ok := libraw.CropOf("Sony", "ILCE-7M3", 64, 32); ok {
		t.Errorf("a raw image of no listed width crops as %+v", crop)
	}
	if crop, ok := libraw.CropOf("Nikon", "ILCE-7M3", 6048, 64); ok {
		t.Errorf("another maker's camera crops as %+v", crop)
	}
}
