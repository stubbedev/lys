package widget

import (
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

// accentPainter paints a square in the theme's accent.
type accentPainter struct{ *DrawingArea }

func newAccentPainter() accentPainter {
	d := NewDrawingArea(20, 20)
	d.OnDraw = func(cv *render.Canvas, r render.Rect) { cv.FillRect(r, Current().Accent) }
	return accentPainter{d}
}

func TestAThemeChangeRepaintsOnlyTheWidgetsThatPaintFromIt(t *testing.T) {
	face := testFace(t)
	sheet := AddStylesheet(`label { color: #ff0000; }`, StylePriorityUser)
	t.Cleanup(sheet.Remove)
	root := NewBox(Column, 0, 0)
	plain := NewLabel(TextFace{Font: face, Px: 14}, "styled by the sheet", 0)
	reader := newAccentPainter()
	root.Append(plain, false)
	root.Append(reader, false)
	arrangeTree(t, root, 200, 100)
	cv := render.NewRecorder(200, 100, render.DeviceScale{Num: 1, Denom: 1})
	defer cv.Recording().End()
	PaintRoot(cv, root)
	CollectDamage(root)

	prev := Current()
	t.Cleanup(func() { SetTheme(prev) })
	next := *prev
	next.Accent = render.RGB(0x12, 0x34, 0x56)
	SetTheme(&next)
	_, damage := relaidOut(root, 200, 100)
	if damage != reader.Bounds() {
		t.Errorf("a theme change repaints %v, want the accent painter's %v alone", damage, reader.Bounds())
	}

	root.Paint(cv)
	CollectDamage(root)
	unattributed := next
	unattributed.Accent = render.RGB(0x65, 0x43, 0x21)
	root.rootTracked = false
	SetTheme(&unattributed)
	if _, damage := relaidOut(root, 200, 100); damage != root.Bounds() {
		t.Errorf("a root painted other than through PaintRoot repaints %v on a theme change, want all of it", damage)
	}
}

// lengthPainter paints a bar its theme-scaled length long in a color
// of its own: it reads the theme's lengths alone.
func newLengthPainter() *DrawingArea {
	d := NewDrawingArea(20, 20)
	d.OnDraw = func(cv *render.Canvas, r render.Rect) {
		cv.FillRect(render.Rect{X: r.X, Y: r.Y, W: atScale(4), H: r.H}, render.RGB(0x10, 0x20, 0x30))
	}
	return d
}

// A widget that reads only the theme's lengths is not repainted by a
// color change, and is remeasured and repainted by a change of the
// interface scale, which every length follows.
func TestAScaleChangeRepaintsTheWidgetsAColorChangeLeaves(t *testing.T) {
	prev := Current()
	t.Cleanup(func() { SetTheme(prev) })
	SetTheme(DarkTheme())
	root := NewBox(Column, 0, 0)
	lengths := newLengthPainter()
	reader := newAccentPainter()
	sep := NewSeparator(Horizontal)
	root.Append(lengths, false)
	root.Append(reader, false)
	root.Append(sep, false)
	arrangeTree(t, root, 200, 100)
	cv := render.NewRecorder(200, 100, render.DeviceScale{Num: 1, Denom: 1})
	defer cv.Recording().End()
	PaintRoot(cv, root)
	CollectDamage(root)
	thin := sep.Bounds().H

	SetTheme(DarkTheme().WithAccent(render.RGB(0x12, 0x34, 0x56)))
	if _, damage := relaidOut(root, 200, 100); !damage.Intersect(lengths.Bounds()).Empty() {
		t.Errorf("a color change repaints %v, over the length painter at %v", damage, lengths.Bounds())
	}
	root.Paint(cv)
	CollectDamage(root)

	SetTheme(DarkTheme().WithScale(2))
	_, damage := relaidOut(root, 200, 100)
	if got := sep.Bounds().H; got != 2*thin {
		t.Errorf("at scale 2 the separator is %d thick, want twice its %d", got, thin)
	}
	if damage.Union(lengths.Bounds()) != damage {
		t.Errorf("a scale change repaints %v, not the length painter at %v", damage, lengths.Bounds())
	}
}
