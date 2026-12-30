package tui

import (
	"image"
	"image/color"
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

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
	opened := []tea.KeyPressMsg{onward, up, up, enter, down, down, down, enter, onward}
	for name, of := range map[string]struct {
		fill       func(*servicetest.Service)
		cols, rows int
		keys       []tea.KeyPressMsg
	}{
		"terminal-start":    {fill: projects, cols: 110, rows: 32},
		"terminal-approval": {fill: editing, cols: 110, rows: 56, keys: opened},
		"terminal-narrow":   {fill: editing, cols: 60, rows: 48, keys: opened},
	} {
		run(t, of.fill, of.cols, of.rows, func(h *harness) {
			h.press(of.keys...)
			windowtest.Goldens(nil).Keep(t, dark.drawn(t, h.c.View(), of.cols, of.rows), name)
		})
	}
}

// terminal is the colors that one gives, and how many pixels of the output a
// pixel takes.
type terminal struct {
	paper, ink color.RGBA
	colors     map[ansi.BasicColor]color.RGBA
	scale      int
}

var dark = terminal{
	paper:  color.RGBA{0x1e, 0x1e, 0x2e, 0xff},
	ink:    color.RGBA{0xcd, 0xd6, 0xf4, 0xff},
	scale:  1,
	colors: map[ansi.BasicColor]color.RGBA{lipgloss.Green: {0xa6, 0xe3, 0xa1, 0xff}, lipgloss.Red: {0xf3, 0x8b, 0xa8, 0xff}, lipgloss.Blue: {0x89, 0xb4, 0xfa, 0xff}, lipgloss.BrightBlack: {0x7f, 0x84, 0x9c, 0xff}},
}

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
		out := otherwise
		if basic, ok := c.(ansi.BasicColor); ok {
			out = in.colors[basic]
		}
		return render.RGBA(out.R, out.G, out.B, out.A)
	}
	cv.FillRect(render.Rect{W: w, H: h}, of(nil, in.paper))
	for y := range rows {
		for x := range cols {
			cell := screen.CellAt(x, y)
			if cell == nil || strings.TrimSpace(cell.Content) == "" {
				continue
			}
			f := face
			if cell.Style.Attrs&uv.AttrBold != 0 {
				f = face.Weighted(700)
			}
			f.Draw(cv, f.Shape(cell.Content, float64(fontPx*in.scale)), x*cellW, y*cellH+baseline*in.scale, of(cell.Style.Fg, in.ink))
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
