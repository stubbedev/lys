package tui

import (
	"cmp"
	"image"
	"image/color"
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/stubbedev/lys/agents/internal/servicetest"
	"github.com/stubbedev/lys/desktop/shell/windowtest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/fontfiles"
)

// With LYS_TEST_SHOTS set the screens are saved to be looked at.
func TestTheScreensAreDrawn(t *testing.T) {
	if os.Getenv(windowtest.ShotDir) == "" {
		t.Skip("nobody looks")
	}
	for name, of := range map[string]struct {
		fill func(*servicetest.Service)
		from seat
	}{
		"terminal-start":    {fill: projects, from: at(110, 32)},
		"terminal-approval": {fill: editing, from: at(110, 56).open(talked)},
		"terminal-narrow":   {fill: editing, from: at(60, 48).open(talked)},
	} {
		run(t, of.fill, of.from, func(c *client) {
			windowtest.Goldens(nil).Keep(t, dark.drawn(t, c.ui.View(), of.from.cols, of.from.rows), name)
		})
	}
}

// terminal is the colors that one begins with, and how many pixels of the
// output a pixel takes.
type terminal struct {
	paper, ink color.RGBA
	scale      int
}

// dark is one of the theme that the manual shows, catppuccin-mocha.
var dark = terminal{paper: color.RGBA{0x1e, 0x1e, 0x2e, 0xff}, ink: color.RGBA{0xcd, 0xd6, 0xf4, 0xff}, scale: 1}

const (
	cellW, cellH = 9, 19
	fontPx       = 15
	baseline     = 15
)

func (in terminal) drawn(t *testing.T, v tea.View, cols, rows int) *image.NRGBA {
	t.Helper()
	face, err := fontfiles.EmbeddedMono()
	if err != nil {
		t.Fatal(err)
	}
	screen := uv.NewScreenBuffer(cols, rows)
	uv.NewStyledString(v.Content).Draw(screen, screen.Bounds())
	cellW, cellH := cellW*in.scale, cellH*in.scale
	w, h := cols*cellW, rows*cellH
	data := make([]byte, render.Stride(w)*h)
	cv := render.New(data, render.Stride(w), w, h)
	of := func(c color.Color, otherwise color.RGBA) render.Color {
		if c == nil {
			c = otherwise
		}
		r, g, b, a := c.RGBA()
		return render.RGBA(uint8(r>>8), uint8(g>>8), uint8(b>>8), uint8(a>>8))
	}
	cv.FillRect(render.Rect{W: w, H: h}, of(nil, in.paper))
	for y := range rows {
		for x := range cols {
			cell := screen.CellAt(x, y)
			if cell == nil {
				continue
			}
			fg, bg := cell.Style.Fg, cell.Style.Bg
			if cell.Style.Attrs&uv.AttrReverse != 0 {
				fg, bg = cmp.Or[color.Color](bg, in.paper), cmp.Or[color.Color](fg, in.ink)
			}
			if bg != nil {
				cv.FillRect(render.Rect{X: x * cellW, Y: y * cellH, W: cellW, H: cellH}, of(bg, in.paper))
			}
			if strings.TrimSpace(cell.Content) == "" {
				continue
			}
			f := face
			if cell.Style.Attrs&uv.AttrBold != 0 {
				f = face.Weighted(700)
			}
			f.Draw(cv, f.Shape(cell.Content, float64(fontPx*in.scale)), x*cellW, y*cellH+baseline*in.scale, of(fg, in.ink))
		}
	}
	if v.Cursor != nil {
		cv.FillRect(render.Rect{X: v.Cursor.X * cellW, Y: v.Cursor.Y * cellH, W: 2 * in.scale, H: cellH}, of(nil, in.ink))
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(data); i += 4 {
		out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = data[i+2], data[i+1], data[i], data[i+3]
	}
	return out
}
