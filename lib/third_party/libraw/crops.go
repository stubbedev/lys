package libraw

import "strings"

// Crop is the visible area LibRaw 0.22.3's identify.cpp gives the raw
// images of a maker's cameras: those of the models listed (all, where
// none is; a model's name or, with ModelContains, a part of it; an
// Olympus's camera type, OlympusCrop) whose
// raw image is RawWidth wide (any, where 0) and, with RawHeight, that
// high; with MinHeight or MaxHeight, of at least or at most that many
// rows. The area is Width x Height from the top left corner, each 0 for
// the raw image's own less TrimWidth and TrimHeight columns and rows;
// SetsBlack gives the black level Black.
type Crop struct {
	Maker         string
	Models        []string
	ModelContains []string
	RawWidth      int
	RawHeight     int
	MinHeight     int
	MaxHeight     int
	Width         int
	Height        int
	TrimWidth     int
	TrimHeight    int
	SetsBlack     bool
	Black         int
}

// matches reports whether the crop is of the raw image of model, w x h.
func (c Crop) matches(maker, model string, w, h int) bool {
	switch {
	case c.Maker != maker,
		len(c.Models) > 0 && !containsFold(c.Models, model),
		len(c.ModelContains) > 0 && !anyIn(c.ModelContains, model),
		c.RawWidth != 0 && c.RawWidth != w,
		c.RawHeight != 0 && c.RawHeight != h,
		c.MinHeight != 0 && h < c.MinHeight,
		c.MaxHeight != 0 && h > c.MaxHeight:
		return false
	}
	return true
}

// Size is the visible width and height of a w x h raw image.
func (c Crop) Size(w, h int) (int, int) {
	vw, vh := w-c.TrimWidth, h-c.TrimHeight
	if c.Width != 0 {
		vw = c.Width
	}
	if c.Height != 0 {
		vh = c.Height
	}
	return min(vw, w), min(vh, h)
}

// CropOf is the first crop of crops matching maker's model of a w x h
// raw image, as identify.cpp tests its cameras in order; false where
// none does, and the raw image shows whole.
func CropOf(maker, model string, w, h int) (Crop, bool) {
	for _, c := range crops {
		if c.matches(maker, model, w, h) {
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
}
