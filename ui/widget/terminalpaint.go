package widget

import (
	"math"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/vt"
	"github.com/stubbedev/lys/ui/internal/style"
)

// terminalDark and terminalLight are the first 16 colors on a dark and
// on a light ground, in the libadwaita palette the highlighting uses,
// each legible on its ground.
var (
	terminalDark = vt.Palette{
		{0x3d, 0x38, 0x46},
		{0xf6, 0x61, 0x51},
		{0x57, 0xe3, 0x89},
		{0xf8, 0xe4, 0x5c},
		{0x62, 0xa0, 0xea},
		{0xdc, 0x8a, 0xdd},
		{0x5b, 0xc8, 0xaf},
		{0xde, 0xdd, 0xda},
		{0x9a, 0x99, 0x96},
		{0xff, 0x7b, 0x63},
		{0x8f, 0xf0, 0xa4},
		{0xf9, 0xf0, 0x6b},
		{0x99, 0xc1, 0xf1},
		{0xe8, 0xb4, 0xe9},
		{0x93, 0xdd, 0xc2},
		{0xff, 0xff, 0xff},
	}
	terminalLight = vt.Palette{
		{0x24, 0x1f, 0x31},
		{0xc0, 0x1c, 0x28},
		{0x1b, 0x7f, 0x50},
		{0x8f, 0x60, 0x00},
		{0x1a, 0x5f, 0xb4},
		{0x81, 0x3d, 0x9c},
		{0x0f, 0x74, 0x6c},
		{0x9a, 0x99, 0x96},
		{0x5e, 0x5c, 0x64},
		{0xe0, 0x1b, 0x24},
		{0x20, 0x8a, 0x58},
		{0x9c, 0x6e, 0x03},
		{0x1c, 0x71, 0xd8},
		{0x91, 0x41, 0xac},
		{0x1a, 0x85, 0x7c},
		{0xde, 0xdd, 0xda},
	}
)

func (g *terminalGrid) colorsOf() *vt.Palette {
	switch {
	case g.palette != nil:
		return g.palette
	case Current().IsDark():
		return &terminalDark
	}
	return &terminalLight
}

// faintShare is how much of its color faint text keeps.
const faintShare = 0.6

// cellPen is what the cells of one style are drawn with.
type cellPen struct {
	style  vt.Style
	ink    render.Color
	ground render.Color
	bold   bool
	deco   render.Decoration
}

// penFor is the pen for st, its ground 0 where the terminal's shows. A
// color of the palette on the terminal's own ground is legible there:
// programs that write white or yellow do not know which ground that is.
func (g *terminalGrid) penFor(st vt.Style, p *vt.Palette) cellPen {
	color := func(c vt.Color, def render.Color) render.Color {
		if r, gr, b, ok := c.RGB(p); ok {
			return render.RGB(r, gr, b)
		}
		return def
	}
	ink, ground := g.colors[0], render.Color(0)
	if g.term.Reversed() {
		ink, ground = g.colors[1], g.colors[0]
	}
	pen := cellPen{style: st, bold: st.Attrs.Has(vt.Bold), ink: color(st.Foreground, ink), ground: color(st.Background, ground)}
	if st.Attrs.Has(vt.Inverse) {
		under := pen.ground
		if under == 0 {
			under = g.ground()
		}
		pen.ink, pen.ground = under, pen.ink
	}
	if i, indexed := st.Foreground.Index(); indexed && int(i) < len(p) && (pen.ground == 0 || pen.ground == g.ground()) && !st.Attrs.Has(vt.Inverse) {
		pen.ink = g.inks.on(pen.ink, g.ground())
	}
	if st.Attrs.Has(vt.Faint) {
		pen.ink = scaleAlpha(pen.ink, faintShare)
	}
	if st.Attrs.Has(vt.Invisible) {
		pen.ink = 0
	}
	pen.deco = cellDecoration(st)
	if pen.deco.Lines != 0 {
		pen.deco.Color = color(st.UnderlineColor, pen.ink)
	}
	return pen
}

func cellDecoration(st vt.Style) (d render.Decoration) {
	switch a := st.Attrs; {
	case a.Has(vt.CurlyUnderline):
		d.Lines, d.Style = render.Underline, render.DecorationWavy
	case a.Has(vt.DoubleUnderline):
		d.Lines, d.Style = render.Underline, render.DecorationDouble
	case a.Has(vt.Underline):
		d.Lines = render.Underline
	case st.Link != 0:
		d.Lines, d.Style = render.Underline, render.DecorationDotted
	}
	if st.Attrs.Has(vt.Overline) {
		d.Lines |= render.Overline
	}
	if st.Attrs.Has(vt.Strikethrough) {
		d.Lines |= render.LineThrough
	}
	return d
}

// Paint draws the lines the clip reaches.
func (g *terminalGrid) Paint(cv *render.Canvas) {
	if g.cellH == 0 {
		return
	}
	g.refreshColors()
	g.PaintView(cv, func(cv *render.Canvas) {
		if g.term.Reversed() {
			cv.FillRect(g.view, g.colors[0])
		}
		shown := cv.UnmapRect(cv.Clip()).Intersect(g.view)
		if shown.Empty() {
			return
		}
		top := g.view.Y + g.back
		first := max(g.term.Top()+floorDiv(shown.Y-top, g.cellH), g.term.First())
		last := min(g.term.Top()+floorDiv(shown.Y+shown.H-1-top, g.cellH), g.term.End()-1)
		sel := g.selectionPaint()
		at := g.term.Cursor()
		for n := first; n <= last; n++ {
			g.paintLine(cv, n, sel)
			if n == at.Line {
				g.paintCursor(cv, at)
			}
		}
	})
}

// selectPaint is the selection as a paint draws it.
type selectPaint struct {
	from, to  vt.Place
	on        bool
	fill, ink render.Color
}

func (g *terminalGrid) selectionPaint() (s selectPaint) {
	if s.from, s.to, s.on = g.selected(); s.on {
		s.fill, s.ink = g.selectNode.Colors()
	}
	return s
}

// columns are the columns of line n selected, the whole line's width
// where the selection goes on in the next.
func (s selectPaint) columns(n, width int) (from, to int) {
	if !s.on || n < s.from.Line || n > s.to.Line {
		return 0, 0
	}
	to = width
	if n == s.from.Line {
		from = s.from.Column
	}
	if n == s.to.Line {
		to = s.to.Column
	}
	return from, to
}

func (g *terminalGrid) paintLine(cv *render.Canvas, n int, sel selectPaint) {
	cells := g.term.Line(n).Cells
	r := g.lineRect(n)
	palette := g.colorsOf()
	pen := g.penFor(vt.Style{}, palette)
	span := func(from, to int, c render.Color) {
		if c != 0 && from < to {
			cv.FillRect(render.Rect{X: r.X + from*g.cellW, Y: r.Y, W: (to - from) * g.cellW, H: r.H}, c)
		}
	}
	from := 0
	for x, c := range cells {
		if c.Style == pen.style {
			continue
		}
		span(from, x, pen.ground)
		pen, from = g.penFor(c.Style, palette), x
	}
	span(from, len(cells), pen.ground)
	selFrom, selTo := sel.columns(n, g.term.Size().Columns)
	span(selFrom, selTo, sel.fill)

	pen = g.penFor(vt.Style{}, palette)
	brush := g.brush(r.Y)
	for x, c := range cells {
		if c.Kind == vt.Tail {
			continue
		}
		if c.Style != pen.style {
			pen = g.penFor(c.Style, palette)
		}
		if sel.ink != 0 && x >= selFrom && x < selTo {
			own := pen
			own.ink = sel.ink
			brush.draw(cv, c, r.X+x*g.cellW, own)
			continue
		}
		brush.draw(cv, c, r.X+x*g.cellW, pen)
	}
}

// cellBrush draws the characters of the line at y.
type cellBrush struct {
	g             *terminalGrid
	y, baseline   int
	px            float64
	regular, bold render.Font
}

func (g *terminalGrid) brush(y int) cellBrush {
	b := cellBrush{g: g, y: y, px: g.px(), regular: g.faceAt(0), bold: g.faceAt(weightBold)}
	probe := b.regular.ShapeRune('0', b.px)
	b.baseline = y + int(math.Round(probe.Ascent()+float64((float64(g.cellH)-float64(probe.LineHeight()))/2)))
	return b
}

func (b *cellBrush) draw(cv *render.Canvas, c vt.Cell, x int, pen cellPen) {
	r, single := b.g.term.Rune(c)
	if pen.ink == 0 || single && r == ' ' && pen.deco.Lines == 0 {
		return
	}
	b.g.painted++
	cell := render.Rect{X: x, Y: b.y, W: b.g.cellW, H: b.g.cellH}
	if c.Kind == vt.Wide {
		cell.W *= 2
	}
	if single && drawBox(cv, r, cell, pen.ink) {
		return
	}
	face := b.regular
	if pen.bold {
		face = b.bold
	}
	var sh *render.ShapedText
	if single {
		sh = face.ShapeRune(r, b.px)
	} else {
		sh = face.Shape(b.g.term.Text(c), b.px)
	}
	if over := cell.W - int(math.Round(sh.Advance())); c.Kind == vt.Wide && over > 0 {
		x += over / 2
	}
	sh.Draw(cv, x, b.baseline, pen.ink)
	if pen.deco.Lines != 0 {
		prev := cv.PushClip(cell)
		for n := range cell.W / b.g.cellW {
			b.regular.ShapeRune('0', b.px).DrawDecoration(cv, cell.X+n*b.g.cellW, b.baseline, pen.deco, pen.ink)
		}
		cv.PopClip(prev)
	}
}

// paintCursor draws the cursor over the character it stands on: whole
// where the terminal has the keyboard, its outline where it has not, and
// what an input method is composing in its place.
func (g *terminalGrid) paintCursor(cv *render.Canvas, at vt.Cursor) {
	r := g.cursorRect()
	if len(g.pe) > 0 {
		g.paintPreedit(cv, r)
		return
	}
	if !at.Shown {
		return
	}
	v := g.style(g)
	color := g.colors[0]
	if v.Has(style.PropCaretColor) && v.CaretColor != 0 {
		color = v.CaretColor
	}
	line := lengths().Px(1)
	if !g.focused {
		cv.BorderRect(r, line, color)
		return
	}
	color = g.blink.Ink(color)
	switch at.Shape {
	case vt.Underscore:
		cv.FillRect(render.Rect{X: r.X, Y: r.Y + r.H - 2*line, W: r.W, H: 2 * line}, color)
	case vt.Bar:
		cv.FillRect(render.Rect{X: r.X, Y: r.Y, W: 2 * line, H: r.H}, color)
	case vt.Block:
		cv.FillRect(r, color)
		cells := g.term.Line(at.Line).Cells
		if at.Column < len(cells) && !g.blink.Hidden() {
			pen := g.penFor(cells[at.Column].Style, g.colorsOf())
			pen.ink = g.blink.Ink(g.ground())
			brush := g.brush(r.Y)
			brush.draw(cv, cells[at.Column], r.X, pen)
		}
	}
}

func (g *terminalGrid) paintPreedit(cv *render.Canvas, r render.Rect) {
	face, px := g.faceAt(0), g.px()
	sh := face.ShapeRunes(g.pe, px)
	w := int(math.Ceil(sh.Advance()))
	r.X, r.W = max(g.view.X, min(r.X, g.view.X+g.view.W-w)), w
	cv.FillRect(r, g.ground())
	baseline := r.Y + int(math.Round(sh.Ascent()+float64((float64(r.H)-float64(sh.LineHeight()))/2)))
	sh.Draw(cv, r.X, baseline, g.colors[0])
	sh.DrawDecoration(cv, r.X, baseline, render.Decoration{Lines: render.Underline}, g.colors[0])
}
