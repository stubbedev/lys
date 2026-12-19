package onerender

import (
	"sort"

	"recursiveai.org/go/onefont"
)

// maxColorLayers bounds the layers one glyph draws, whatever a damaged font
// claims.
const maxColorLayers = 256

// ColorLayer is one layer of a colour glyph: an outline filled with a colour
// of the font's palette, or with the text colour when Foreground is set.
type ColorLayer struct {
	// Glyph is the glyph whose outline is filled.
	Glyph uint16
	// Index is the palette entry; Foreground is true for the entry 0xFFFF,
	// which stands for the text colour.
	Index      uint16
	Foreground bool
}

// colorTables are the layered colour glyphs of a font (COLR version 0
// records) and its colour palettes (CPAL). A font with newer paint graphs
// still shows its version 0 layers. Only the first palette is decoded up
// front; the others are decoded on request, so a damaged table that claims
// thousands of palettes of thousands of entries costs nothing until used.
type colorTables struct {
	colr     []byte
	baseOff  int
	nBase    int
	layerOff int
	nLayer   int

	cpal     []byte
	nEntries int
	nPal     int
	nRec     int
	recOff   int
	flags    []uint32
	pal0     []Color
}

func be32i(b []byte, i int) int { return int(be32(b, i)) }

// parseColorTables reads the COLR and CPAL tables of f. It returns nil when
// the font has no colour layers or no palette, and never fails otherwise:
// damaged records are left out.
func parseColorTables(f *onefont.Face) *colorTables {
	if f == nil {
		return nil
	}
	return parseColorTableBytes(f.Table(onefont.MakeTag("COLR")), f.Table(onefont.MakeTag("CPAL")))
}

// parseColorTableBytes reads the two tables' bytes; see parseColorTables.
func parseColorTableBytes(colr, cpal []byte) *colorTables {
	if len(colr) < 14 || len(cpal) < 12 {
		return nil
	}
	t := &colorTables{colr: colr, cpal: cpal}
	t.nBase, t.baseOff = be16(colr, 2), be32i(colr, 4)
	t.layerOff, t.nLayer = be32i(colr, 8), be16(colr, 12)
	if t.baseOff < 0 || t.baseOff+6*t.nBase > len(colr) || t.layerOff < 0 || t.layerOff+4*t.nLayer > len(colr) {
		t.nBase, t.nLayer = 0, 0
	}
	version := be16(cpal, 0)
	t.nEntries, t.nPal, t.nRec = be16(cpal, 2), be16(cpal, 4), be16(cpal, 6)
	t.recOff = be32i(cpal, 8)
	if len(cpal) < 12+2*t.nPal || t.recOff < 0 || t.recOff+4*t.nRec > len(cpal) {
		return nil
	}
	t.flags = make([]uint32, t.nPal)
	if version >= 1 && len(cpal) >= 12+2*t.nPal+12 {
		if off := be32i(cpal, 12+2*t.nPal); off > 0 && off+4*t.nPal <= len(cpal) {
			for p := 0; p < t.nPal; p++ {
				t.flags[p] = uint32(be32i(cpal, off+4*p))
			}
		}
	}
	t.pal0 = t.palette(0)
	return t
}

// numPalettes returns the number of palettes the font has.
func (t *colorTables) numPalettes() int {
	if t == nil {
		return 0
	}
	return t.nPal
}

// palette decodes the colours of palette i, or returns nil when there is
// none. Entries the record array does not hold are transparent.
func (t *colorTables) palette(i int) []Color {
	if t == nil || i < 0 || i >= t.nPal {
		return nil
	}
	first := be16(t.cpal, 12+2*i)
	pal := make([]Color, t.nEntries)
	for e := range pal {
		if first+e >= t.nRec {
			break
		}
		o := t.recOff + 4*(first+e)
		pal[e] = Color{R: float32(t.cpal[o+2]) / 255, G: float32(t.cpal[o+1]) / 255, B: float32(t.cpal[o]) / 255, A: float32(t.cpal[o+3]) / 255}
	}
	return pal
}

// lightPalette returns the first palette marked as usable on a light
// background and darkPalette the first marked for a dark one (CSS Fonts 4
// section 9.2, font-palette); both are -1 when the font marks none.
func (t *colorTables) lightPalette() int { return t.firstWith(1) }

// darkPalette is the first palette marked as usable on a dark background.
func (t *colorTables) darkPalette() int { return t.firstWith(2) }

func (t *colorTables) firstWith(flag uint32) int {
	if t == nil {
		return -1
	}
	for i, f := range t.flags {
		if f&flag != 0 {
			return i
		}
	}
	return -1
}

// layers returns the layers of glyph g, bottom first, or nil when g is not a
// colour glyph.
func (t *colorTables) layers(g uint16) []ColorLayer {
	if t == nil || t.nBase == 0 {
		return nil
	}
	i := sort.Search(t.nBase, func(i int) bool { return be16(t.colr, t.baseOff+6*i) >= int(g) })
	if i >= t.nBase || be16(t.colr, t.baseOff+6*i) != int(g) {
		return nil
	}
	first, n := be16(t.colr, t.baseOff+6*i+2), be16(t.colr, t.baseOff+6*i+4)
	if n > maxColorLayers {
		n = maxColorLayers
	}
	if first+n > t.nLayer {
		n = t.nLayer - first
	}
	if n <= 0 {
		return nil
	}
	out := make([]ColorLayer, n)
	for k := range out {
		o := t.layerOff + 4*(first+k)
		idx := uint16(be16(t.colr, o+2))
		out[k] = ColorLayer{Glyph: uint16(be16(t.colr, o)), Index: idx, Foreground: idx == 0xFFFF}
	}
	return out
}

// ColorLayers returns the layers of glyph g when the face draws it in colour,
// bottom first, or nil when g is an ordinary outline glyph or the face has
// no colour layers (COLR version 0 records with a CPAL palette; newer paint
// graphs show their version 0 layers). A host that draws display-list glyph
// runs itself fills each layer's glyph outline (see OutlineFont) with
// PaletteColor(Index), or with the text colour when Foreground is set.
// Damaged records are left out and a glyph never has more than 256 layers.
func (f *FontFace) ColorLayers(g uint16) []ColorLayer { return f.color.layers(g) }

// PaletteColor returns entry i of the palette the face draws colour glyphs
// with: the one font-palette chose for the run, or the font's first. It
// reports false when the face has no palette or i is past its end.
func (f *FontFace) PaletteColor(i uint16) (Color, bool) {
	pal := f.palette
	if pal == nil && f.color != nil {
		pal = f.color.pal0
	}
	if int(i) >= len(pal) {
		return Color{}, false
	}
	return pal[i], true
}

// OutlineFont returns the font whose outlines the face draws: the variation
// instance a run selected, or the font file itself.
func (f *FontFace) OutlineFont() onefont.Font {
	if f.inst != nil {
		return f.inst
	}
	return f.Face
}
