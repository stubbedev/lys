package widget

import (
	"image"
	"strings"

	"github.com/stubbedev/lys/lib/render"
)

// The lines and blocks programs draw frames, bars and trees with. A
// font's own leave gaps between cells as tall as a line, so a terminal
// draws them to the cell's edges.

// boxArms are what a box-drawing character's arms to the left, up, right
// and down are: ' ' none, '-' light, '=' heavy.
var boxArms = map[rune]string{
	'─': "- - ", '━': "= = ", '│': " - -", '┃': " = =",
	'┌': "  --", '┐': "-  -", '└': " -- ", '┘': "--  ",
	'┏': "  ==", '┓': "=  =", '┗': " == ", '┛': "==  ",
	'├': " ---", '┤': "-- -", '┬': "- --", '┴': "--- ", '┼': "----",
	'┣': " ===", '┫': "== =", '┳': "= ==", '┻': "=== ", '╋': "====",
	'╭': "  --", '╮': "-  -", '╰': " -- ", '╯': "--  ",
	'╴': "-   ", '╵': " -  ", '╶': "  - ", '╷': "   -",
	'╸': "=   ", '╹': " =  ", '╺': "  = ", '╻': "   =",
	'┝': " -=-", '┥': "=- -", '┯': "= =-", '┷': "=-= ", '┿': "=-=-",
	'┠': " =-=", '┨': "-= =", '┰': "- -=", '┸': "-=- ", '╂': "-=-=",
	'┍': "  =-", '┑': "=  -", '┕': " -= ", '┙': "=-  ",
	'┎': "  -=", '┒': "-  =", '┖': " =- ", '┚': "-=  ",
}

// blockEighths are the parts of a cell, in eighths of it from its top
// left corner, that a block element fills.
var blockEighths = map[rune]image.Rectangle{
	'█': image.Rect(0, 0, 8, 8), '▀': image.Rect(0, 0, 8, 4), '▐': image.Rect(4, 0, 8, 8),
	'▔': image.Rect(0, 0, 8, 1), '▕': image.Rect(7, 0, 8, 8),
	'▖': image.Rect(0, 4, 4, 8), '▗': image.Rect(4, 4, 8, 8), '▘': image.Rect(0, 0, 4, 4), '▝': image.Rect(4, 0, 8, 4),
}

// blockPairs are the block elements that fill two quarters or more.
var blockPairs = map[rune]string{'▙': "▘▖▗", '▚': "▘▗", '▛': "▘▝▖", '▜': "▘▝▗", '▞': "▝▖", '▟': "▝▖▗"}

// blockShades are how strongly the shaded blocks take the text's color.
var blockShades = map[rune]float64{'░': 0.25, '▒': 0.5, '▓': 0.75}

// drawBox draws the box-drawing or block element r over the cell c, and
// reports false for any other character, and those the font draws.
func drawBox(cv *render.Canvas, r rune, c render.Rect, color render.Color) bool {
	if r < '─' || r > '▟' {
		return false
	}
	if arms, ok := boxArms[r]; ok {
		drawArms(cv, arms, c, color)
		return true
	}
	if share, ok := blockShades[r]; ok {
		cv.FillRect(c, scaleAlpha(color, share))
		return true
	}
	if parts, ok := blockPairs[r]; ok {
		for _, part := range parts {
			fillEighths(cv, blockEighths[part], c, color)
		}
		return true
	}
	part, ok := blockEighths[r]
	switch {
	case ok:
	case r >= '▁' && r < '█':
		part = image.Rect(0, 8-int(r-'▁'+1), 8, 8)
	case r > '█' && r <= '▏':
		part = image.Rect(0, 0, 8-int(r-'█'), 8)
	default:
		return false
	}
	fillEighths(cv, part, c, color)
	return true
}

func fillEighths(cv *render.Canvas, part image.Rectangle, c render.Rect, color render.Color) {
	x0, x1 := (part.Min.X*c.W+4)/8, (part.Max.X*c.W+4)/8
	y0, y1 := (part.Min.Y*c.H+4)/8, (part.Max.Y*c.H+4)/8
	cv.FillRect(render.Rect{X: c.X + x0, Y: c.Y + y0, W: max(x1-x0, 1), H: max(y1-y0, 1)}, color)
}

func drawArms(cv *render.Canvas, arms string, c render.Rect, color render.Color) {
	thick := func(arm byte) int {
		light := max(lengths().Px(1), c.W/8)
		switch arm {
		case '-':
			return light
		case '=':
			return 2*light + 1
		}
		return 0
	}
	left, up, right, down := thick(arms[0]), thick(arms[1]), thick(arms[2]), thick(arms[3])
	across, along := max(left, right), max(up, down)
	x, y := c.X+(c.W-along)/2, c.Y+(c.H-across)/2
	bar := func(x, y, w, h int) {
		if w > 0 && h > 0 {
			cv.FillRect(render.Rect{X: x, Y: y, W: w, H: h}, color)
		}
	}
	if left > 0 {
		end := c.X + (c.W+along)/2
		if right > 0 && left == right {
			end = c.X + c.W
		}
		bar(c.X, c.Y+(c.H-left)/2, end-c.X, left)
	}
	if right > 0 && left != right {
		bar(x, c.Y+(c.H-right)/2, c.X+c.W-x, right)
	}
	if up > 0 {
		bar(c.X+(c.W-up)/2, c.Y, up, y-c.Y)
	}
	if down > 0 {
		bar(c.X+(c.W-down)/2, y+across, down, c.Y+c.H-y-across)
	}
	if across == 0 && strings.Count(arms, " ") == 2 {
		bar(x, y, along, 0)
	}
}
