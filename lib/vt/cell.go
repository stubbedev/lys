package vt

import (
	"strings"

	"github.com/rivo/uniseg"
)

// Color is what a cell is drawn in: the terminal's own foreground or
// background, one of its 256 colors, or a color of its own.
type Color uint32

// Default is the terminal's own color; it is the zero Color.
const Default Color = 0

const (
	colorIndexed Color = 1 << 24
	colorTrue    Color = 2 << 24
)

// Indexed is color i of the 256: the 8 colors, their bright kin, the 6
// by 6 by 6 cube and the greys.
func Indexed(i uint8) Color { return colorIndexed | Color(i) }

// RGB is a color of its own.
func RGB(r, g, b uint8) Color {
	return colorTrue | Color(r)<<16 | Color(g)<<8 | Color(b)
}

// Index is the color's number among the 256, false for any other color.
func (c Color) Index() (uint8, bool) { return uint8(c & 0xff), c&^0xff == colorIndexed }

// basicColors is how many of the 256 colors a palette names; the rest
// are the cube and the greys, which are the same everywhere.
const basicColors = 16

// Palette is the 16 colors a terminal's user chooses.
type Palette [basicColors][3]uint8

// RGB is the color's red, green and blue, the first 16 as p has them;
// false for Default.
func (c Color) RGB(p *Palette) (r, g, b uint8, ok bool) {
	if c == Default {
		return 0, 0, 0, false
	}
	i, indexed := c.Index()
	switch {
	case !indexed:
		return uint8(c >> 16 & 0xff), uint8(c >> 8 & 0xff), uint8(c & 0xff), true
	case i < basicColors:
		return p[i][0], p[i][1], p[i][2], true
	case i < 232:
		i -= basicColors
		return cubeLevel(i / 36), cubeLevel(i / 6 % 6), cubeLevel(i % 6), true
	}
	grey := 8 + 10*(i-232)
	return grey, grey, grey, true
}

func cubeLevel(i uint8) uint8 {
	if i == 0 {
		return 0
	}
	return 55 + 40*i
}

// Attrs are how a cell's text is set, combined.
type Attrs uint16

// The attributes a cell combines.
const (
	Bold Attrs = 1 << iota
	Faint
	Italic
	Underline
	DoubleUnderline
	CurlyUnderline
	Blink
	Inverse
	Invisible
	Strikethrough
	Overline
)

// anyUnderline are the attributes that take each other's place.
const anyUnderline = Underline | DoubleUnderline | CurlyUnderline

// Has reports whether a holds every attribute of o.
func (a Attrs) Has(o Attrs) bool { return a&o == o }

// Link names the link a cell is part of, for Terminal.LinkTarget; the
// zero Link is none.
type Link uint16

// Style is how a cell is drawn.
type Style struct {
	Foreground, Background, UnderlineColor Color
	Attrs                                  Attrs
	Link                                   Link
}

// CellKind is what a cell holds of its character.
type CellKind uint8

const (
	// Narrow is a character one cell wide, or a blank.
	Narrow CellKind = iota
	// Wide is the first cell of a character two cells wide.
	Wide
	// Tail is the second cell of the wide character before it.
	Tail
	// Gap is the blank left at a line's end by a wide character that
	// went to the next line whole.
	Gap
)

// Cell is one place of the grid. The zero Cell is a blank.
type Cell struct {
	Style Style
	// char is the cell's rune, zero for a blank, or past the last rune
	// the number of a cluster of the terminal's.
	char int32
	Kind CellKind
}

// Blank reports a cell with nothing written in it.
func (c Cell) Blank() bool { return c.char == 0 && c.Kind != Tail }

// Line is a row of cells. It may hold fewer than the terminal has
// columns: the rest are blank.
type Line struct {
	Cells []Cell
	// Wrapped reports that the text goes on in the next line, which
	// began only because this one was full.
	Wrapped bool
	changed bool
}

// trimmed is l without the blanks that end it, with memory of its own.
func (l Line) trimmed() Line {
	n := len(l.Cells)
	for n > 0 && l.Cells[n-1] == (Cell{}) {
		n--
	}
	cells := make([]Cell, n)
	copy(cells, l.Cells)
	l.Cells = cells
	return l
}

// runeWidth is how many cells r takes: none for a mark that combines
// with the character before it, two for the wide ones of East Asia and
// for emoji.
func runeWidth(r rune) int {
	if r < 0x300 {
		return 1
	}
	return uniseg.StringWidth(string(r))
}

// clusterBase is past the last rune: a char from it on names a cluster.
const clusterBase = 0x110000

const (
	// mostClusters bounds the clusters a terminal remembers, and
	// clusterRunes the runes of one: marks past them are dropped.
	mostClusters = 1 << 16
	clusterRunes = 16
)

// clusters are the characters of more than one rune a terminal shows.
type clusters struct {
	texts []string
	ids   map[string]int32
}

func (c *clusters) text(char int32) string {
	switch {
	case char == 0:
		return " "
	case char < clusterBase:
		return string(char)
	}
	return c.texts[char-clusterBase]
}

// with is char with the mark r after it.
func (c *clusters) with(char int32, r rune) int32 {
	text := c.text(char) + string(r)
	if id, ok := c.ids[text]; ok {
		return id
	}
	if len(c.texts) >= mostClusters || uniseg.GraphemeClusterCount(text) == 0 || len([]rune(text)) > clusterRunes {
		return char
	}
	if c.ids == nil {
		c.ids = map[string]int32{}
	}
	id := int32(clusterBase + len(c.texts)) //nolint:gosec // mostClusters bounds it
	c.texts = append(c.texts, strings.Clone(text))
	c.ids[text] = id
	return id
}
