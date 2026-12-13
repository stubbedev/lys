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
