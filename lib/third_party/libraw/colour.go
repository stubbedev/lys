// Package libraw is LibRaw 0.22.3's camera data, as data: its colour
// table (src/tables/colordata.cpp: for each camera model, the matrix
// taking XYZ to its sensor's colours, from Adobe DNG Converter unless
// LibRaw notes otherwise, and the black and white levels it overrides),
// which gen.go writes into colordata.go; the visible area of each
// camera's raw image, transcribed into crops.go from
// src/metadata/identify.cpp; and the model aliases of
// src/metadata/normalize_model.cpp, in models.go. It is LibRaw LLC's,
// taken under the CDDL 1.0 (LICENSE); no LibRaw code is carried.
package libraw

import "strings"

// Camera is one entry of the table: the maker (LibRaw's maker name,
// "Sony", "Nikon"), the model prefix it covers ("" every model of the
// maker), the black level it sets (above 0 always, below 0 its
// magnitude where the file says none, 0 none), the white level it sets
// (0 none), and the matrix from XYZ to the camera's colours, row by row
// and scaled by 10000 (three rows, or four for a four-colour sensor;
// all 0 for none).
type Camera struct {
	Maker   string
	Prefix  string
	Black   int32
	Maximum int32
	XYZ     [12]int32
}

// Lookup is the first entry of maker whose prefix begins model, the
// letters' case ignored, as LibRaw's adobe_coeff looks one up; false
// for a camera the table does not have.
func Lookup(maker, model string) (Camera, bool) {
	for _, c := range cameras {
		if c.Maker == maker && len(model) >= len(c.Prefix) && strings.EqualFold(model[:len(c.Prefix)], c.Prefix) {
			return c, true
		}
	}
	return Camera{}, false
}

// Colours is how many of the camera's colours its matrix gives: 3, 4,
// or 0 for an entry of no matrix.
func (c Camera) Colours() int {
	switch {
	case c.XYZ[0] == 0:
		return 0
	case c.XYZ[9] != 0 || c.XYZ[10] != 0 || c.XYZ[11] != 0:
		return 4
	}
	return 3
}
