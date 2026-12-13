package libraw

import (
	"slices"
	"strings"
)

// Crop is the visible area LibRaw 0.22.3's identify.cpp gives the raw
// images of a maker's cameras: those of the models listed (all, where
// none is; a model's name or, with ModelContains, a part of it; an
// Olympus's camera type, OlympusCrop), or of the camera ids listed (a
// Pentax's, PentaxCropOf), whose raw image is RawWidth wide (any, where
// 0) and, with RawHeight, that high; with MinWidth, at least that wide;
// with MinHeight or MaxHeight, of at least or at most that many rows. The area is Width x Height from
// Left and Top, each 0 for the raw image's own less TrimWidth and
// TrimHeight columns and rows; SetsBlack gives the black level Black;
// CFA the CFA pattern at Left and Top it sets (PatternNone none); and
// Monochrome a sensor of no colour filter.
type Crop struct {
	Maker         string
	Models        []string
	IDs           []uint64
	ModelContains []string
	RawWidth      int
	RawHeight     int
	MinWidth      int
	MinHeight     int
	MaxHeight     int
	Width         int
	Height        int
	TrimWidth     int
	TrimHeight    int
	Left          int
	Top           int
	SetsBlack     bool
	Black         int
	CFA           Pattern
	Monochrome    bool
}

// Pattern is a 2x2 CFA pattern a crop sets, read row by row.
type Pattern uint8

// The patterns a crop sets.
const (
	PatternNone Pattern = iota
	PatternRGGB
	PatternGRBG
	PatternGBRG
	PatternBGGR
)

// matches reports whether the crop is of the raw image of model (or
// camera id, 0 none), w x h.
func (c Crop) matches(maker, model string, id uint64, w, h int) bool {
	switch {
	case c.Maker != maker,
		len(c.Models) > 0 && !containsFold(c.Models, model),
		len(c.IDs) > 0 && !slices.Contains(c.IDs, id),
		len(c.ModelContains) > 0 && !anyIn(c.ModelContains, model),
		c.RawWidth != 0 && c.RawWidth != w,
		c.MinWidth != 0 && w < c.MinWidth,
		c.RawHeight != 0 && c.RawHeight != h,
		c.MinHeight != 0 && h < c.MinHeight,
		c.MaxHeight != 0 && h > c.MaxHeight:
		return false
	}
	return true
}

// Size is the visible width and height of a w x h raw image, from Left
// and Top.
func (c Crop) Size(w, h int) (int, int) {
	vw, vh := w-c.TrimWidth, h-c.TrimHeight
	if c.Width != 0 {
		vw = c.Width
	}
	if c.Height != 0 {
		vh = c.Height
	}
	return min(vw, w-c.Left), min(vh, h-c.Top)
}

// CropOf is the first crop of crops matching maker's model of a w x h
// raw image, as identify.cpp tests its cameras in order; false where
// none does, and the raw image shows whole.
func CropOf(maker, model string, w, h int) (Crop, bool) {
	return cropOf(maker, model, 0, w, h)
}

// PentaxCropOf is the first Pentax crop of a camera whose maker note
// gives it id (0 none) and of a w x h raw image, as identify.cpp tests
// them in order; false where none does, and the raw image shows whole.
func PentaxCropOf(id uint64, w, h int) (Crop, bool) {
	return cropOf("Pentax", "", id, w, h)
}

func cropOf(maker, model string, id uint64, w, h int) (Crop, bool) {
	for _, c := range crops {
		if c.matches(maker, model, id, w, h) {
			return c, true
		}
	}
	return Crop{}, false
}

// OlympusCrop is the visible width and height LibRaw gives an Olympus
// raw image of w x h (h its rows, made even) whose maker note names its
// camera type (tag 0x0207, "D4593"; "" none): its raw width's trim, then
// its camera type's, the two adding up as identify.cpp applies them.
func OlympusCrop(cameraType string, w, h int) (int, int) {
	if c, ok := CropOf("Olympus", "", w, h); ok {
		w, h = c.Size(w, h)
	}
	if c, ok := CropOf("Olympus", cameraType, 0, 0); ok {
		w, h = c.Size(w, h)
	}
	return w, h
}

// PanasonicMargin is identify_finetune_dcr's margins for a Panasonic raw
// image of RawWidth x RawHeight: the visible area's left and top, and
// what it adds to the width and height its sensor borders give.
type PanasonicMargin struct {
	RawWidth, RawHeight int
	Left, Top           int
	Width, Height       int
}

// PanasonicMarginOf is the margins of a Panasonic raw image of w x h;
// false for a size the table does not list, which has none.
func PanasonicMarginOf(w, h int) (PanasonicMargin, bool) {
	for _, m := range panasonicMargins {
		if m.RawWidth == w && m.RawHeight == h {
			return m, true
		}
	}
	return PanasonicMargin{}, false
}

// panasonicMargins are identify_finetune_dcr's pana table, in its order.
var panasonicMargins = [...]PanasonicMargin{
	{3130, 1743, 4, 0, -6, 0},
	{3130, 2055, 4, 0, -6, 0},
	{3130, 2319, 4, 0, -6, 0},
	{3170, 2103, 18, 0, -42, 20},
	{3170, 2367, 18, 13, -42, -21},
	{3177, 2367, 0, 0, -1, 0},
	{3304, 2458, 0, 0, -1, 0},
	{3330, 2463, 9, 0, -5, 0},
	{3330, 2479, 9, 0, -17, 4},
	{3370, 1899, 15, 0, -44, 20},
	{3370, 2235, 15, 0, -44, 20},
	{3370, 2511, 15, 10, -44, -21},
	{3690, 2751, 3, 0, -8, -3},
	{3710, 2751, 0, 0, -3, 0},
	{3724, 2450, 0, 0, 0, -2},
	{3770, 2487, 17, 0, -44, 19},
	{3770, 2799, 17, 15, -44, -19},
	{3880, 2170, 6, 0, -6, 0},
	{4060, 3018, 0, 0, 0, -2},
	{4290, 2391, 3, 0, -8, -1},
	{4330, 2439, 17, 15, -44, -19},
	{4508, 2962, 0, 0, -3, -4},
	{4508, 3330, 0, 0, -3, -6},
	{10480, 7794, 0, 0, -2, 0},
	{11560, 8680, 8, 8, -16, -16},
}

func containsFold(list []string, s string) bool {
	for _, v := range list {
		if strings.EqualFold(v, s) {
			return true
		}
	}
	return false
}

func anyIn(parts []string, s string) bool {
	for _, p := range parts {
		if strings.Contains(s, p) {
			return true
		}
	}
	return false
}

// crops are identify.cpp's per-model raw crops (identify_finetune_dcr
// and the maker sections of identify, LibRaw 0.22.3), in its order. Its
// Sony models told apart by their maker notes' camera id are told apart
// here by their EXIF model, which LibRaw maps those ids to; its Olympus
// models by their camera type, as LibRaw tells them apart, in entries of
// no raw width after those of a raw width and no model (OlympusCrop).
var crops = [...]Crop{
	{Maker: "Sony", Models: []string{"ILCE-7RM5", "ILCE-7CR", "ILX-LR1"}, RawWidth: 6304},
	{Maker: "Sony", Models: []string{"ILCE-7RM5", "ILCE-7CR", "ILX-LR1"}, RawWidth: 6656, Width: 6272, Height: 4180},
	{Maker: "Sony", Models: []string{"ILCE-7RM5", "ILCE-7CR", "ILX-LR1"}, RawWidth: 9728, Width: 9566, Height: 6374},
	{Maker: "Sony", Models: []string{"ILCE-7RM5", "ILCE-7CR", "ILX-LR1"}, RawWidth: 5120, Width: 4776, Height: 3180},
	{Maker: "Sony", Models: []string{"ILCE-7RM5", "ILCE-7CR", "ILX-LR1"}, RawWidth: 9600, TrimWidth: 36},
	{Maker: "Sony", Models: []string{"ILCE-7RM5", "ILCE-7CR", "ILX-LR1"}, TrimWidth: 32},
	{Maker: "Sony", RawWidth: 3984, Width: 3925},
	{Maker: "Sony", RawWidth: 4288, TrimWidth: 32},
	{Maker: "Sony", Models: []string{"DSLR-A350"}, RawWidth: 4600, TrimHeight: 4, SetsBlack: true},
	{Maker: "Sony", RawWidth: 4600, SetsBlack: true},
	{Maker: "Sony", RawWidth: 4928, MaxHeight: 3279, TrimWidth: 8},
	{Maker: "Sony", RawWidth: 4928},
	{Maker: "Sony", RawWidth: 5504, MinHeight: 3665, TrimWidth: 8},
	{Maker: "Sony", RawWidth: 5504, TrimWidth: 32},
	{Maker: "Sony", Models: []string{"ILCE-9M3"}, RawWidth: 6048, TrimWidth: 36},
	{Maker: "Sony", Models: []string{"ILCE-9M3"}, RawWidth: 6144, Width: 6012, Height: 4020},
	{Maker: "Sony", Models: []string{"ILCE-9M3"}, RawWidth: 4096, Width: 3944, Height: 2644},
	{Maker: "Sony", Models: []string{"ILCE-9M3"}, RawWidth: 3072, Width: 3016, Height: 2008},
	{Maker: "Sony", Models: []string{"ILCE-9M3"}, RawWidth: 3968, Width: 3948},
	{Maker: "Sony", Models: []string{"ILCE-9M3"}, TrimWidth: 32},
	{Maker: "Sony", ModelContains: []string{"RX1", "A99"}, RawWidth: 6048, TrimWidth: 30},
	{Maker: "Sony", RawWidth: 6048, TrimWidth: 24},
	{Maker: "Sony", RawWidth: 7392, TrimWidth: 30},
	{Maker: "Sony", RawWidth: 8000, TrimWidth: 32},
	{Maker: "Sony", RawWidth: 9600, TrimWidth: 32},
	{Maker: "Sony", Models: []string{"ZV-E1"}, RawWidth: 4608, RawHeight: 3072, Width: 4256, Height: 2846},
	{Maker: "Sony", Models: []string{"ZV-E1"}},
	{Maker: "Sony", Models: []string{"ILCE-1"}, RawWidth: 8704, RawHeight: 6144, Width: 8660, Height: 5784},
	{Maker: "Sony", Models: []string{"ILCE-1"}, RawWidth: 8672, TrimWidth: 12},
	{Maker: "Sony", Models: []string{"ILCE-1"}, RawWidth: 6144, RawHeight: 4096, Width: 5636, Height: 3768},
	{Maker: "Sony", Models: []string{"ILCE-1"}, RawWidth: 5664, TrimWidth: 28},
	{Maker: "Sony", Models: []string{"ILCE-1"}, RawWidth: 5632, TrimWidth: 4, Height: 3756},
	{Maker: "Sony", Models: []string{"ILCE-1"}, RawWidth: 4608, Width: 4332, Height: 2892},
	{Maker: "Sony", Models: []string{"ILCE-1"}},
	{Maker: "Sony", Models: []string{"ILCE-7M4", "ILCE-7CM2", "ILME-FX2"}, RawWidth: 7168, RawHeight: 5120, Width: 7028, Height: 4688},
	{Maker: "Sony", Models: []string{"ILCE-7M4", "ILCE-7CM2", "ILME-FX2"}, RawWidth: 4736, Width: 4692},
	{Maker: "Sony", Models: []string{"ILCE-7M4", "ILCE-7CM2", "ILME-FX2"}, RawWidth: 5120, Width: 4624, Height: 3080},
	{Maker: "Sony", Models: []string{"ILCE-7M4", "ILCE-7CM2", "ILME-FX2"}, RawWidth: 3584, Width: 3516, Height: 2344},
	{Maker: "Sony", Models: []string{"ILCE-7M4", "ILCE-7CM2", "ILME-FX2"}, RawWidth: 7040, TrimWidth: 12},
	{Maker: "Sony", Models: []string{"ILCE-7M4", "ILCE-7CM2", "ILME-FX2"}},
	{Maker: "Sony", Models: []string{"ILCE-6700", "ZV-E10M2", "ILME-FX30"}, RawWidth: 6656, Width: 6240, Height: 4168},
	{Maker: "Sony", Models: []string{"ILCE-6700", "ZV-E10M2", "ILME-FX30"}, TrimWidth: 32},
	{Maker: "Olympus", RawWidth: 4100, TrimWidth: 4},
	{Maker: "Olympus", RawWidth: 4080, TrimWidth: 24},
	{Maker: "Olympus", RawWidth: 10400, TrimWidth: 12},
	{Maker: "Olympus", RawWidth: 8200, TrimWidth: 30},
	{Maker: "Olympus", RawWidth: 8180, TrimWidth: 10},
	{Maker: "Olympus", RawWidth: 9280, TrimWidth: 6, TrimHeight: 6},
	{Maker: "Olympus", Models: []string{"D4041", "S0004"}, TrimWidth: 20},
	{Maker: "Olympus", Models: []string{"D4572"}, TrimWidth: 16},
	{Maker: "Olympus", Models: []string{"S0003"}, TrimWidth: 30},
	{Maker: "Olympus", Models: []string{"D4586"}, TrimWidth: 16},
	{Maker: "Olympus", Models: []string{"D4593", "D4603", "D4605"}, TrimWidth: 26},
	{Maker: "Pentax", RawWidth: 3936, RawHeight: 2624, Width: 3896, Height: 2616},
	{Maker: "Pentax", RawWidth: 4864, RawHeight: 3136, Width: 4688, Height: 3124, CFA: PatternBGGR},
	{Maker: "Pentax", IDs: []uint64{pentaxKr, pentaxKx}, RawWidth: 4352, Width: 4309, CFA: PatternBGGR},
	{Maker: "Pentax", IDs: []uint64{pentaxK5, pentaxK5II, pentaxK5IIs}, MinWidth: 4960, Left: 10, Width: 4950, CFA: PatternBGGR},
	{Maker: "Pentax", IDs: []uint64{pentaxK70}, RawWidth: 6080, Top: 32, Height: 4016, Left: 60, Width: 6020},
	{Maker: "Pentax", IDs: []uint64{pentaxK7}, RawWidth: 4736, Top: 2, Height: 3122, Width: 4684, CFA: PatternBGGR},
	{Maker: "Pentax", IDs: []uint64{pentaxKF}, RawWidth: 6080, Top: 28, Height: 4024, Left: 56, Width: 6024},
	{Maker: "Pentax", IDs: []uint64{pentaxK3II}, RawWidth: 6080, Left: 4, Width: 6040},
	{Maker: "Pentax", IDs: []uint64{pentaxK3III}, RawWidth: 6304, Left: 26, Width: 6224, Top: 34, Height: 4160},
	{Maker: "Pentax", IDs: []uint64{pentaxK3IIIMono}, RawWidth: 6304, Left: 26, Width: 6224, Top: 34, Height: 4160, Monochrome: true},
	{Maker: "Pentax", IDs: []uint64{pentaxK3IIIMono}, Monochrome: true},
	{Maker: "Pentax", IDs: []uint64{pentaxKP}, RawWidth: 6112, Left: 54, Top: 28, Width: 6028, TrimHeight: 28},
	{Maker: "Pentax", IDs: []uint64{pentaxK3}, RawWidth: 6080, Left: 4, Width: 6040},
	{Maker: "Pentax", IDs: []uint64{pentax645D}, RawWidth: 7424, Height: 5502, Width: 7328, CFA: PatternGRBG, Top: 29, Left: 48},
	{Maker: "Pentax", IDs: []uint64{pentaxK1, pentaxK1II}, RawWidth: 7392, Top: 18, TrimHeight: 18, Left: 6, Width: 7376},
	{Maker: "Pentax", IDs: []uint64{pentaxK1, pentaxK1II}, Top: 18, TrimHeight: 18},
}

// The camera ids of Pentax's maker notes (tag 0x0005) that crops name,
// LibRaw's PentaxID_ values.
const (
	pentaxK7        = 0x12db8
	pentaxKx        = 0x12dfe
	pentax645D      = 0x12e08
	pentaxKr        = 0x12e6c
	pentaxK5        = 0x12e76
	pentaxK5II      = 0x12f70
	pentaxK5IIs     = 0x12f71
	pentaxK3        = 0x12fc0
	pentaxK1        = 0x13092
	pentaxK3II      = 0x1309c
	pentaxK70       = 0x13222
	pentaxKP        = 0x1322c
	pentaxK1II      = 0x13240
	pentaxK3III     = 0x13254
	pentaxKF        = 0x132b8
	pentaxK3IIIMono = 0x132d6
)

// FujiCrop is identify's adjustment of the visible area of a Fujifilm
// raw image RawWidths wide, past the area centred in it: of a file with
// RAFData's size table (generations 1 to 4) or of none; with InsetLeft,
// only where its directory's crop begins that many columns in; with
// CropModes, only in those crop modes of its maker note; with Model,
// only of that camera (as LibRaw names it, case aside). It sets the left
// and top margins where SetsLeft and SetsTop say; the width and height
// where Width and Height are positive, the height the raw image's where
// FullHeight; the width and height the raw image's less TrimWidth and
// TrimHeight where they are positive; takes HeightLess rows off the
// height; takes the directory's crop where Inset and it fits the raw
// image's size; sets the CFA pattern at the area's origin (PatternNone
// none) and, of 16 bits, a white level of 0xffff where White16; and is
// a raw image LibRaw reads with a loader of its own where Unsupported.
type FujiCrop struct {
	RAFData               bool
	RawWidths             []int
	InsetLeft             int
	CropModes             []int
	Model                 string
	SetsLeft, SetsTop     bool
	Left, Top             int
	Width, Height         int
	FullHeight            bool
	TrimWidth, TrimHeight int
	HeightLess            int
	Inset                 bool
	CFA                   Pattern
	White16               bool
	Unsupported           bool
}

// FujiRaw is what a Fujifilm raw image's crop is found by: whether its
// file has RAFData's size table, its raw width, the column its
// directory's crop begins at (0 none), its maker note's crop mode, and
// its model as LibRaw names it.
type FujiRaw struct {
	RAFData   bool
	Width     int
	InsetLeft int
	CropMode  int
	Model     string
}

// FujiCropOf is the first Fujifilm crop of raw image r; false where none
// matches, and the centred area stands.
func FujiCropOf(r FujiRaw) (FujiCrop, bool) {
	for _, c := range fujiCrops {
		switch {
		case c.RAFData != r.RAFData, !slices.Contains(c.RawWidths, r.Width),
			c.InsetLeft != 0 && c.InsetLeft != r.InsetLeft,
			c.CropModes != nil && !slices.Contains(c.CropModes, r.CropMode),
			c.Model != "" && !strings.EqualFold(c.Model, r.Model):
			continue
		}
		return c, true
	}
	return FujiCrop{}, false
}

// fujiCrops are the cases of identify's Fujifilm section, by raw width,
// in its order.
var fujiCrops = [...]FujiCrop{
	{RAFData: true, RawWidths: []int{2944}, CFA: PatternBGGR},
	{RAFData: true, RawWidths: []int{4096, 5120, 6048, 6160}, SetsLeft: true},
	{RAFData: true, RawWidths: []int{4992}, SetsLeft: true, Left: 4},
	{RAFData: true, RawWidths: []int{7872}, CropModes: []int{0}, SetsTop: true, Top: 6, SetsLeft: true, Width: 7752, Height: 5178},
	{RAFData: true, RawWidths: []int{7872}, Inset: true},
	{RAFData: true, RawWidths: []int{6336}, CropModes: []int{0}, Model: "X-S20", SetsTop: true, Top: 6, SetsLeft: true, Width: 6252, Height: 4176},
	{RAFData: true, RawWidths: []int{6336}, CropModes: []int{0}, SetsTop: true, Top: 6, SetsLeft: true, Width: 6264, Height: 4176},
	{RAFData: true, RawWidths: []int{6336}, CropModes: []int{2, 4}, SetsLeft: true, Left: 630, SetsTop: true, Height: 3348, Width: 5004},
	{RAFData: true, RawWidths: []int{6336}, Inset: true},
	{RAFData: true, RawWidths: []int{6384}, CropModes: []int{0}, SetsLeft: true, SetsTop: true, Top: 6, Width: 6246, Height: 4170},
	{RAFData: true, RawWidths: []int{6384}, CropModes: []int{2}, SetsLeft: true, Left: 624, SetsTop: true, Width: 5004, FullHeight: true},
	{RAFData: true, RawWidths: []int{6384}, CropModes: []int{4}, SetsLeft: true, Left: 624, SetsTop: true, Width: 5004},
	{RAFData: true, RawWidths: []int{6384}, SetsTop: true},
	{RAFData: true, RawWidths: []int{6912, 9216}, SetsLeft: true, SetsTop: true},
	{RAFData: true, RawWidths: []int{8472}, SetsLeft: true, SetsTop: true, TrimWidth: 192},
	{RAFData: true, RawWidths: []int{9696, 11808}, SetsLeft: true, SetsTop: true, Top: 2, TrimWidth: 146, TrimHeight: 8, White16: true},
	{RawWidths: []int{2304}, SetsTop: true, Top: 6, HeightLess: 6},
	{RawWidths: []int{3328}, InsetLeft: 8, SetsLeft: true, TrimWidth: 64, CFA: PatternBGGR},
	{RawWidths: []int{3328}, SetsLeft: true, Left: 34, TrimWidth: 66},
	{RawWidths: []int{3664}, CFA: PatternBGGR},
	{RawWidths: []int{5504}, Unsupported: true},
}
