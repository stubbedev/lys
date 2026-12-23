package widget

import (
	"testing"

	"github.com/stubbedev/lys/lib/icons/stock"
	"github.com/stubbedev/lys/lib/render"
)

func TestEntryClickToCaret(t *testing.T) {
	face := entryFace(t)
	e := NewEntry(TextFace{Font: face, Px: 13}, render.RGB(255, 255, 255))
	e.SetText("hello")
	SizeWithin(e, Size{W: 200, H: 100})
	e.Arrange(render.Rect{X: 0, Y: 0, W: 200, H: 30})

	t.Run("clicking past the end puts the caret at the end", func(t *testing.T) {
		textW := int(face.Shape("hello", 13).Advance())
		e.ClickAt(Point{X: e.Bounds().X + entryPad.Left + textW + 50, Y: 15})
		if e.Cursor() != 5 {
			t.Errorf("cursor = %d, want 5", e.Cursor())
		}
	})

	t.Run("clicking mid-text splits the caret", func(t *testing.T) {
		sh := face.Shape("hello", 13)
		e.ClickAt(Point{X: e.Bounds().X + entryPad.Left + int(sh.CaretX(3)), Y: 15})
		if e.Cursor() != 3 {
			t.Errorf("cursor = %d, want 3", e.Cursor())
		}
	})

	t.Run("clicking before the text puts the caret at the start", func(t *testing.T) {
		e.ClickAt(Point{X: e.Bounds().X + 1, Y: 15})
		if e.Cursor() != 0 {
			t.Errorf("cursor = %d, want 0", e.Cursor())
		}
	})

	t.Run("typing after a click inserts at the caret", func(t *testing.T) {
		sh := face.Shape("hello", 13)
		e.ClickAt(Point{X: e.Bounds().X + entryPad.Left + int(sh.CaretX(2)), Y: 15})
		e.InsertRune('X')
		if got := e.Text(); got != "heXllo" {
			t.Errorf("text = %q, want heXllo", got)
		}
	})
}

func TestEntryOnChanged(t *testing.T) {
	seen := ""
	fired := 0
	e := NewEntry(TextFace{Font: testFace(t), Px: 14}, render.RGB(255, 255, 255))
	e.OnChanged = func(s string) { fired++; seen = s }

	t.Run("typing fires with the new contents", func(t *testing.T) {
		e.InsertRune('a')
		if fired != 1 || seen != "a" {
			t.Errorf("after insert fired=%d seen=%q, want 1 %q", fired, seen, "a")
		}
	})

	t.Run("backspace fires", func(t *testing.T) {
		e.Backspace()
		if fired != 2 || seen != "" {
			t.Errorf("after backspace fired=%d seen=%q, want 2 empty", fired, seen)
		}
	})

	t.Run("delete on an empty entry does not fire", func(t *testing.T) {
		e.Delete()
		if fired != 2 {
			t.Errorf("fired = %d, want unchanged", fired)
		}
	})

	t.Run("SetText fires only on real changes", func(t *testing.T) {
		e.SetText("hello")
		if fired != 3 || seen != "hello" {
			t.Errorf("after SetText fired=%d seen=%q", fired, seen)
		}
		e.SetText("hello")
		if fired != 3 {
			t.Errorf("identical SetText fired again: %d", fired)
		}
	})
}

// An entry or a spin button given its text before any layout styles
// and measures nothing for it (#577): a settings page builds hundreds
// of them, and the pan to the caret waits for the bounds the first
// arrange gives, which then shows the caret at the end of a text wider
// than the field.
func TestAnEntryGivenTextBeforeLayoutStylesNothing(t *testing.T) {
	face := entryFace(t)
	e := NewEntry(TextFace{Font: face, Px: 13}, render.RGB(255, 255, 255))
	e.SetTrailingIcon(stock.EditClear, 13, func() {})
	e.SetText("a text far wider than the field it is shown in")
	spin := NewSpinButton(TextFace{Font: face, Px: 13}, render.RGB(255, 255, 255), 0, 1000, 1, 2)
	spin.SetValue(512)
	for _, w := range []Widget{e, spin} {
		if got := RestyleCount(w); got != 0 {
			t.Errorf("%T given its text before a layout styled %d widgets, want none", w, got)
		}
	}
	SizeWithin(e, Size{W: 80, H: 30})
	e.Arrange(render.Rect{W: 80, H: 30})
	if e.ScrollX() == 0 {
		t.Error("the entry laid out narrower than its text keeps its start in view, want it panned to the caret at the end")
	}
}
