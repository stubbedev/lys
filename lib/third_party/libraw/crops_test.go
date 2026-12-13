package libraw_test

import (
	"reflect"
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

// An Olympus raw image's visible size is LibRaw 0.22.3's (raw-identify
// -v on ORFs of these sizes and camera types): its raw width's trim and
// its camera type's adding up, its height's six rows at 9280 columns; a
// camera type of no trim, or none, trims nothing more, and the model
// plays no part.
func TestOlympusRawImagesCropAsLibRawCropsThem(t *testing.T) {
	for _, c := range []struct {
		cameraType   string
		w, h         int
		wantW, wantH int
	}{
		{"", 4100, 24, 4096, 24},
		{"", 4080, 24, 4056, 24},
		{"", 10400, 24, 10388, 24},
		{"", 8200, 24, 8170, 24},
		{"", 8180, 24, 8170, 24},
		{"", 9280, 30, 9274, 24},
		{"D4593", 128, 24, 102, 24},
		{"D4603", 128, 24, 102, 24},
		{"D4605", 128, 24, 102, 24},
		{"D4593", 4100, 24, 4070, 24},
		{"D4041", 128, 24, 108, 24},
		{"S0004", 128, 24, 108, 24},
		{"D4572", 128, 24, 112, 24},
		{"S0003", 128, 24, 98, 24},
		{"D4586", 128, 24, 112, 24},
		{"", 96, 48, 96, 48},
		{"D4545", 96, 48, 96, 48},
	} {
		if w, h := libraw.OlympusCrop(c.cameraType, c.w, c.h); w != c.wantW || h != c.wantH {
			t.Errorf("camera type %q %dx%d shows %dx%d, want %dx%d", c.cameraType, c.w, c.h, w, h, c.wantW, c.wantH)
		}
	}
}

// LibRaw names a camera by the model its EXIF model is an alias of, the
// model itself where it is none, and another maker's alike name as it
// is.
func TestCameraModelsNormalizeAsLibRawNormalizesThem(t *testing.T) {
	for _, c := range []struct{ maker, model, want string }{
		{"Olympus", "E-M1MarkII", "E-M1 Mark II"},
		{"Olympus", "E-M5_M3", "E-M5 Mark III"},
		{"Olympus", "STYLUS1,1s", "Stylus 1"},
		{"Olympus", "SH-3", "SH-2"},
		{"Olympus", "E-M1 Mark II", "E-M1 Mark II"},
		{"Olympus", "E-M10", "E-M10"},
		{"Panasonic", "DMC-TZ70", "DMC-ZS50"},
		{"Panasonic", "DC-ZS220DDC-TX2", "DC-ZS200"},
		{"Panasonic", "DC-G9", "DC-G9"},
		{"Sony", "E-M1MarkII", "E-M1MarkII"},
	} {
		if got := libraw.NormalizedModel(c.maker, c.model); got != c.want {
			t.Errorf("%s %q is named %q, want %q", c.maker, c.model, got, c.want)
		}
	}
}

// A Panasonic raw image's margins are identify_finetune_dcr's for its
// raw size (raw-identify gave the 3170x2367 and 3130x1743 RW2s these
// areas), none for another size.
func TestPanasonicMarginsAreLibRaws(t *testing.T) {
	for _, c := range []struct {
		w, h int
		want libraw.PanasonicMargin
	}{
		{3170, 2367, libraw.PanasonicMargin{RawWidth: 3170, RawHeight: 2367, Left: 18, Top: 13, Width: -42, Height: -21}},
		{3130, 1743, libraw.PanasonicMargin{RawWidth: 3130, RawHeight: 1743, Left: 4, Width: -6}},
		{11560, 8680, libraw.PanasonicMargin{RawWidth: 11560, RawHeight: 8680, Left: 8, Top: 8, Width: -16, Height: -16}},
	} {
		if got, ok := libraw.PanasonicMarginOf(c.w, c.h); !ok || got != c.want {
			t.Errorf("%dx%d has margins %+v, %v; want %+v", c.w, c.h, got, ok, c.want)
		}
	}
	if got, ok := libraw.PanasonicMarginOf(5248, 3920); ok {
		t.Errorf("a size of no margins has %+v", got)
	}
}

// A Pentax raw image's crop is LibRaw 0.22.3's for its camera id and
// raw size (raw-identify -v on PEFs of these): its area, the pattern it
// sets and whether its sensor is monochrome; a size of none, or a
// camera of no id, has none.
func TestPentaxRawImagesCropAsLibRawCropsThem(t *testing.T) {
	for _, c := range []struct {
		id                uint64
		w, h              int
		left, top, vw, vh int
		cfa               libraw.Pattern
		mono              bool
	}{
		{0, 3936, 2624, 0, 0, 3896, 2616, libraw.PatternNone, false},
		{0x12e76, 4992, 3284, 10, 0, 4950, 3284, libraw.PatternBGGR, false},
		{0x1322c, 6112, 4060, 54, 28, 6028, 4032, libraw.PatternNone, false},
		{0x12e08, 7424, 5552, 48, 29, 7328, 5502, libraw.PatternGRBG, false},
		{0x13092, 7392, 4950, 6, 18, 7376, 4932, libraw.PatternNone, false},
		{0x132d6, 6304, 4220, 26, 34, 6224, 4160, libraw.PatternNone, true},
	} {
		crop, ok := libraw.PentaxCropOf(c.id, c.w, c.h)
		vw, vh := crop.Size(c.w, c.h)
		if !ok || crop.Left != c.left || crop.Top != c.top || vw != c.vw || vh != c.vh || crop.CFA != c.cfa || crop.Monochrome != c.mono {
			t.Errorf("%#x %dx%d crops as %+v (%dx%d), %v", c.id, c.w, c.h, crop, vw, vh, ok)
		}
	}
	for _, c := range [][3]int{{0x12fc0, 6000, 4000}, {0, 6080, 4064}} {
		if crop, ok := libraw.PentaxCropOf(uint64(c[0]), c[1], c[2]); ok {
			t.Errorf("%#x %dx%d crops as %+v", c[0], c[1], c[2], crop)
		}
	}
}

// A Fujifilm raw image's adjustment is LibRaw 0.22.3's for its raw
// width, with RAFData's size table or not (raw-identify -v on RAFs of
// these widths), its directory's crop telling the HS50EXR's apart, its
// crop mode and model the X-Trans X-H2's, X-H2S's, X-S20's and X-T3's
// line's; a width of none has none.
func TestFujiRawImagesCropAsLibRawCropsThem(t *testing.T) {
	for _, c := range []struct {
		raw  libraw.FujiRaw
		want libraw.FujiCrop
	}{
		{libraw.FujiRaw{RAFData: true, Width: 2944}, libraw.FujiCrop{RAFData: true, RawWidths: []int{2944}, CFA: libraw.PatternBGGR}},
		{libraw.FujiRaw{RAFData: true, Width: 11808}, libraw.FujiCrop{RAFData: true, RawWidths: []int{9696, 11808}, SetsLeft: true, SetsTop: true, Top: 2, TrimWidth: 146, TrimHeight: 8, White16: true}},
		{libraw.FujiRaw{Width: 3328, InsetLeft: 8}, libraw.FujiCrop{RawWidths: []int{3328}, InsetLeft: 8, SetsLeft: true, TrimWidth: 64, CFA: libraw.PatternBGGR}},
		{libraw.FujiRaw{Width: 3328}, libraw.FujiCrop{RawWidths: []int{3328}, SetsLeft: true, Left: 34, TrimWidth: 66}},
		{libraw.FujiRaw{RAFData: true, Width: 7872, Model: "X-H2"}, libraw.FujiCrop{RAFData: true, RawWidths: []int{7872}, CropModes: []int{0}, SetsTop: true, Top: 6, SetsLeft: true, Width: 7752, Height: 5178}},
		{libraw.FujiRaw{RAFData: true, Width: 7872, CropMode: 2, Model: "X-H2"}, libraw.FujiCrop{RAFData: true, RawWidths: []int{7872}, Inset: true}},
		{libraw.FujiRaw{RAFData: true, Width: 6336, Model: "x-s20"}, libraw.FujiCrop{RAFData: true, RawWidths: []int{6336}, CropModes: []int{0}, Model: "X-S20", SetsTop: true, Top: 6, SetsLeft: true, Width: 6252, Height: 4176}},
		{libraw.FujiRaw{RAFData: true, Width: 6336, Model: "X-H2S"}, libraw.FujiCrop{RAFData: true, RawWidths: []int{6336}, CropModes: []int{0}, SetsTop: true, Top: 6, SetsLeft: true, Width: 6264, Height: 4176}},
		{libraw.FujiRaw{RAFData: true, Width: 6336, CropMode: 4, Model: "X-H2S"}, libraw.FujiCrop{RAFData: true, RawWidths: []int{6336}, CropModes: []int{2, 4}, SetsLeft: true, Left: 630, SetsTop: true, Height: 3348, Width: 5004}},
		{libraw.FujiRaw{RAFData: true, Width: 6336, CropMode: 1, Model: "X-H2S"}, libraw.FujiCrop{RAFData: true, RawWidths: []int{6336}, Inset: true}},
		{libraw.FujiRaw{RAFData: true, Width: 6384, Model: "X-T3"}, libraw.FujiCrop{RAFData: true, RawWidths: []int{6384}, CropModes: []int{0}, SetsLeft: true, SetsTop: true, Top: 6, Width: 6246, Height: 4170}},
		{libraw.FujiRaw{RAFData: true, Width: 6384, CropMode: 2, Model: "X-T3"}, libraw.FujiCrop{RAFData: true, RawWidths: []int{6384}, CropModes: []int{2}, SetsLeft: true, Left: 624, SetsTop: true, Width: 5004, FullHeight: true}},
		{libraw.FujiRaw{RAFData: true, Width: 6384, CropMode: 4, Model: "X-T3"}, libraw.FujiCrop{RAFData: true, RawWidths: []int{6384}, CropModes: []int{4}, SetsLeft: true, Left: 624, SetsTop: true, Width: 5004}},
		{libraw.FujiRaw{RAFData: true, Width: 6384, CropMode: 1, Model: "X-T3"}, libraw.FujiCrop{RAFData: true, RawWidths: []int{6384}, SetsTop: true}},
	} {
		got, ok := libraw.FujiCropOf(c.raw)
		if !ok || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%+v: %+v, %v; want %+v", c.raw, got, ok, c.want)
		}
	}
	for _, raw := range []libraw.FujiRaw{{Width: 2944}, {RAFData: true, Width: 3328}, {RAFData: true, Width: 6000}, {Width: 7872}} {
		if got, ok := libraw.FujiCropOf(raw); ok {
			t.Errorf("%+v crops as %+v", raw, got)
		}
	}
}
