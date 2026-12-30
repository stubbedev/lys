package widget

import (
	"math"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/third_party/gomath"
	"github.com/stubbedev/lys/ui/internal/style"
)

// SymbolKind names one of the vector glyphs the toolkit draws for its
// own chrome - disclosure arrows, sort indicators, window controls -
// instead of text glyphs, which fonts (the bundled fixture face among
// them) often lack and which then render as missing-glyph boxes.
type SymbolKind uint8

// Symbol kinds.
const (
	// SymbolChevronRight is a right-pointing chevron (collapsed, next).
	SymbolChevronRight SymbolKind = iota
	// SymbolChevronDown is a down-pointing chevron (expanded, descending).
	SymbolChevronDown
	// SymbolChevronLeft is a left-pointing chevron (back).
	SymbolChevronLeft
	// SymbolChevronUp is an up-pointing chevron (ascending).
	SymbolChevronUp
	// SymbolClose is a diagonal cross.
	SymbolClose
	// SymbolMinimize is a low horizontal bar.
	SymbolMinimize
	// SymbolMaximize is an outlined square.
	SymbolMaximize
	// SymbolCrosshair is a picker's crosshair.
	SymbolCrosshair
	// SymbolDoubleLeft is two left chevrons (a bigger step back).
	SymbolDoubleLeft
	// SymbolDoubleRight is two right chevrons (a bigger step forward).
	SymbolDoubleRight
	// SymbolEllipsis is three dots in a row (more, collapsed items).
	SymbolEllipsis
	// SymbolMinus is a centered horizontal bar (a separator, less).
	SymbolMinus
	// SymbolCheck is a check mark (selected, done).
	SymbolCheck
	// SymbolSearch is a magnifying glass.
	SymbolSearch
	// SymbolCalendar is a calendar page (a date field).
	SymbolCalendar
	// SymbolPanelLeft is a window with a left pane (a sidebar toggle).
	SymbolPanelLeft
	// SymbolArrowLeft is a left-pointing arrow (previous).
	SymbolArrowLeft
	// SymbolArrowRight is a right-pointing arrow (next).
	SymbolArrowRight
	// SymbolUser is a head over shoulders (a person, an account).
	SymbolUser
	// SymbolFolder is a folder with its tab (a project, a directory).
	SymbolFolder
	// SymbolFile is a page with its corner folded (a document, a file).
	SymbolFile
	// SymbolBullet is a dot (an item of a list).
	SymbolBullet
	// SymbolBulletRing is an outlined dot (an item of a list in one).
	SymbolBulletRing
	// SymbolBulletSquare is a small square (an item one deeper still).
	SymbolBulletSquare
)

// listSymbols are listBullets drawn, as a font may lack them.
var listSymbols = [len(listBullets)]SymbolKind{SymbolBullet, SymbolBulletRing, SymbolBulletSquare}

// ListSymbol is the mark of an item of a list without numbers that stands depth
// lists deep.
func ListSymbol(depth int) SymbolKind { return listSymbols[depth%len(listSymbols)] }

// chevronAngle is each chevron kind's rotation from right-pointing.
var chevronAngle = map[SymbolKind]float64{
	SymbolChevronRight: 0,
	SymbolChevronDown:  math.Pi / 2,
	SymbolChevronLeft:  math.Pi,
	SymbolChevronUp:    -math.Pi / 2,
}

// Symbol paints one SymbolKind in a size x size box, stroked in the
// cascade's color over the theme's muted text. Styled as `image`.
type Symbol struct {
	node
	kind SymbolKind
	size int
}

// NewSymbol returns a symbol of kind in a size-pixel box.
func NewSymbol(kind SymbolKind, size int) *Symbol {
	return &Symbol{kind: kind, size: size}
}

func (s *Symbol) elementName() (Widget, string) { return s, "image" }

// SetKind changes the glyph (a disclosure turning, a sort flipping).
func (s *Symbol) SetKind(kind SymbolKind) {
	if s.kind == kind {
		return
	}
	s.kind = kind
	s.Invalidate()
}

// Kind reports the glyph.
func (s *Symbol) Kind() SymbolKind { return s.kind }

// Measure wants the symbol's box.
func (s *Symbol) Measure(axis Axis, forSize int) Sizes {
	return FixedSizes(s.size)
}

// Arrange records the rect.
func (s *Symbol) Arrange(r render.Rect) { s.node.Arrange(r) }

// Paint strokes the glyph centered in the bounds, in the disabled text
// colour while it or an ancestor is disabled.
func (s *Symbol) Paint(cv *render.Canvas) {
	var col render.Color
	switch v := s.style(s); {
	case v.Has(style.PropColor):
		col = v.Color
	case !IsEnabled(s):
		col = Current().DisabledText()
	default:
		col = Current().TextMuted
	}
	paintSymbol(cv, s.kind, s.bounds, s.size, col)
}

// paintSymbol strokes kind in col, centered in b at most size wide.
func paintSymbol(cv *render.Canvas, kind SymbolKind, b render.Rect, size int, col render.Color) {
	cx, cy := b.X+b.W/2, b.Y+b.H/2
	r := min(b.W, b.H, size) / 3
	w := atScale(symbolStroke)
	if ang, ok := chevronAngle[kind]; ok {
		strokeChevron(cv, cx, cy, r, ang, col)
		return
	}
	switch kind {
	case SymbolDoubleLeft, SymbolDoubleRight:
		ang := 0.0
		if kind == SymbolDoubleLeft {
			ang = math.Pi
		}
		strokeChevron(cv, cx-r/2, cy, r, ang, col)
		strokeChevron(cv, cx+r/2, cy, r, ang, col)
	case SymbolClose:
		strokeCross(cv, cx, cy, r, col)
	case SymbolMinimize:
		cv.Line(cx-r, cy+r, cx+r, cy+r, w, col)
	case SymbolMaximize:
		cv.Line(cx-r, cy-r, cx+r, cy-r, w, col)
		cv.Line(cx+r, cy-r, cx+r, cy+r, w, col)
		cv.Line(cx+r, cy+r, cx-r, cy+r, w, col)
		cv.Line(cx-r, cy+r, cx-r, cy-r, w, col)
	case SymbolCrosshair:
		cv.Line(cx-r, cy, cx+r, cy, w, col)
		cv.Line(cx, cy-r, cx, cy+r, w, col)
	case SymbolCheck:
		strokeCheck(cv, cx, cy, r, col)
	case SymbolSearch:
		d := r * 3 / 2
		lens := render.Rect{X: cx - r, Y: cy - r, W: d, H: d}
		cv.RoundedBorder(lens, render.UniformCorners(d/2), render.UniformInsets(w), col)
		cv.Line(cx-r+d-1, cy-r+d-1, cx+r, cy+r, w, col)
	case SymbolCalendar:
		page := render.Rect{X: cx - r, Y: cy - r + r/3, W: 2 * r, H: 2*r - r/3}
		cv.RoundedBorder(page, render.UniformCorners(atScale(symbolCorner)), render.UniformInsets(w), col)
		cv.Line(cx-r, cy-r/3+r/3, cx+r, cy-r/3+r/3, w, col)
		cv.Line(cx-r/2, cy-r, cx-r/2, cy-r+2*r/3, w, col)
		cv.Line(cx+r/2, cy-r, cx+r/2, cy-r+2*r/3, w, col)
	case SymbolPanelLeft:
		frame := render.Rect{X: cx - r, Y: cy - r, W: 2 * r, H: 2 * r}
		cv.RoundedBorder(frame, render.UniformCorners(atScale(symbolCorner)), render.UniformInsets(w), col)
		cv.Line(cx-r/3, cy-r, cx-r/3, cy+r, w, col)
	case SymbolMinus:
		cv.Line(cx-r, cy, cx+r, cy, w, col)
	case SymbolArrowLeft, SymbolArrowRight:
		tip, back := cx+r, -1
		if kind == SymbolArrowLeft {
			tip, back = cx-r, 1
		}
		cv.Line(cx-r, cy, cx+r, cy, w, col)
		cv.Line(tip, cy, tip+back*2*r/3, cy-2*r/3, w, col)
		cv.Line(tip, cy, tip+back*2*r/3, cy+2*r/3, w, col)
	case SymbolFile:
		left, right, top, bottom, fold := cx-2*r/3-1, cx+2*r/3+1, cy-r, cy+r, r/2+1
		cv.Line(left, top, right-fold, top, w, col)
		cv.Line(right-fold, top, right, top+fold, w, col)
		cv.Line(right, top+fold, right, bottom, w, col)
		cv.Line(right, bottom, left, bottom, w, col)
		cv.Line(left, bottom, left, top, w, col)
		cv.Line(right-fold, top, right-fold, top+fold, w, col)
		cv.Line(right-fold, top+fold, right, top+fold, w, col)
	case SymbolFolder:
		top := cy - r/2
		cv.RoundedBorder(render.Rect{X: cx - r, Y: top, W: 2 * r, H: r + r/2 + 1}, render.UniformCorners(atScale(symbolCorner)), render.UniformInsets(w), col)
		cv.Line(cx-r, top, cx-r, cy-r, w, col)
		cv.Line(cx-r, cy-r, cx-r/4, cy-r, w, col)
		cv.Line(cx-r/4, cy-r, cx, top, w, col)
	case SymbolUser:
		fx, fy, fr := float64(cx), float64(cy), float64(r)
		cv.Arc(fx, fy-float64(fr/2), fr/2, float64(w), 0, 2*math.Pi, col)
		cv.Arc(fx, fy+float64(1.2*fr), 0.95*fr, float64(w), math.Pi, math.Pi, col)
	case SymbolBullet, SymbolBulletRing, SymbolBulletSquare:
		d := max(atScale(symbolDotMin), size/2)
		dot := render.Rect{X: cx - d/2, Y: cy - d/2, W: d, H: d}
		switch kind {
		case SymbolBulletRing:
			cv.RoundedBorder(dot, render.UniformCorners(d/2), render.UniformInsets(w), col)
		case SymbolBulletSquare:
			cv.FillRect(dot, col)
		default:
			cv.RoundedRect(dot, d/2, col)
		}
	case SymbolEllipsis:
		d := max(atScale(symbolDotMin), size/8)
		for _, x := range [...]int{cx - r, cx, cx + r} {
			cv.RoundedRect(render.Rect{X: x - d/2, Y: cy - d/2, W: d, H: d}, d, col)
		}
	}
}

// HitTest resolves inside the bounds.
func (s *Symbol) HitTest(p Point) Widget { return s.HitLeaf(s, p) }

// strokeCross draws a diagonal cross of half-span r centered on
// (cx, cy): the close glyph Symbol and the notebook's tab close share.
func strokeCross(cv *render.Canvas, cx, cy, r int, col render.Color) {
	w := atScale(symbolStroke)
	cv.Line(cx-r, cy-r, cx+r, cy+r, w, col)
	cv.Line(cx-r, cy+r, cx+r, cy-r, w, col)
}

// strokeCheck draws a check mark of half-span r centered on (cx, cy):
// SymbolCheck and a menu's checked row share it.
func strokeCheck(cv *render.Canvas, cx, cy, r int, col render.Color) {
	w := atScale(symbolStroke)
	cv.Line(cx-r, cy, cx-r/3, cy+2*r/3, w, col)
	cv.Line(cx-r/3, cy+2*r/3, cx+r, cy-2*r/3, w, col)
}

// strokeChevron draws a v-shaped chevron centered on (cx, cy) with arm
// half-span r, rotated ang radians from right-pointing - the stroke the
// dropdown face and every Symbol chevron share.
func strokeChevron(cv *render.Canvas, cx, cy, r int, ang float64, col render.Color) {
	strokeChevronAt(cv, chevronAt(cx, cy, r, ang), col)
}

type chevronPoints struct{ ax, ay, tx, ty, bx, by int }

func chevronAt(cx, cy, r int, ang float64) chevronPoints {
	c, s := gomath.Cos(ang), gomath.Sin(ang)
	rot := func(px, py float64) (int, int) {
		return cx + int(math.Round(float64(px*c)-float64(py*s))), cy + int(math.Round(float64(px*s)+float64(py*c)))
	}
	h := float64(r)
	var p chevronPoints
	p.tx, p.ty = rot(h/2, 0)
	p.ax, p.ay = rot(-h/2, -h)
	p.bx, p.by = rot(-h/2, h)
	return p
}

func strokeChevronAt(cv *render.Canvas, p chevronPoints, col render.Color) {
	w := atScale(symbolStroke)
	cv.Line(p.ax, p.ay, p.tx, p.ty, w, col)
	cv.Line(p.tx, p.ty, p.bx, p.by, w, col)
}

func (p chevronPoints) ink() render.Rect {
	x0, x1 := min(p.ax, p.tx, p.bx), max(p.ax, p.tx, p.bx)
	y0, y1 := min(p.ay, p.ty, p.by), max(p.ay, p.ty, p.by)
	return render.UniformInsets(atScale(chevronInkReach)).Grow(render.Rect{X: x0, Y: y0, W: x1 - x0 + 1, H: y1 - y0 + 1})
}

// chevronInkReach is how far a chevron's stroke reaches past its
// points, symbolStroke a symbol's stroke width, symbolCorner a framed
// symbol's rounding and symbolDotMin the ellipsis's least dot, at scale
// 1.
const (
	chevronInkReach = 2
	symbolStroke    = 1
	symbolCorner    = 2
	symbolDotMin    = 2
)
