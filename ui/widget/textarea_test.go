package widget

import (
	"strings"
	"testing"

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
)

func newTextArea(t *testing.T, s string) *TextArea {
	t.Helper()
	ta := NewTextArea(TextFace{Font: entryFace(t), Px: 14}, render.RGB(255, 255, 255))
	ta.SetText(s)
	return ta
}

func TestTextAreaEditing(t *testing.T) {
	t.Run("typing splits lines on enter", func(t *testing.T) {
		ta := newTextArea(t, "")
		ta.InsertRune('a')
		ta.InsertRune('b')
		ta.KeyAction(KeyEnter, 0)
		ta.InsertRune('c')
		if got := ta.Text(); got != "ab\nc" {
			t.Errorf("text = %q, want ab\\nc", got)
		}
		line, col := ta.CursorPos()
		if line != 1 || col != 1 {
			t.Errorf("cursor = %d:%d, want 1:1", line, col)
		}
	})

	t.Run("backspace joins the previous line", func(t *testing.T) {
		ta := newTextArea(t, "ab\ncd")
		ta.SetCursor(1, 0)
		ta.Backspace()
		if got := ta.Text(); got != "abcd" {
			t.Errorf("text = %q, want abcd", got)
		}
		line, col := ta.CursorPos()
		if line != 0 || col != 2 {
			t.Errorf("cursor = %d:%d, want 0:2", line, col)
		}
	})

	t.Run("delete joins the next line", func(t *testing.T) {
		ta := newTextArea(t, "ab\ncd")
		ta.SetCursor(0, 2)
		ta.Delete()
		if got := ta.Text(); got != "abcd" {
			t.Errorf("text = %q, want abcd", got)
		}
	})

	t.Run("arrows walk across line boundaries", func(t *testing.T) {
		ta := newTextArea(t, "ab\ncd")
		ta.SetCursor(1, 0)
		ta.KeyAction(KeyLeft, 0)
		line, col := ta.CursorPos()
		if line != 0 || col != 2 {
			t.Errorf("cursor = %d:%d, want 0:2", line, col)
		}
		ta.KeyAction(KeyRight, 0)
		line, col = ta.CursorPos()
		if line != 1 || col != 0 {
			t.Errorf("cursor = %d:%d, want 1:0", line, col)
		}
	})

	t.Run("vertical motion keeps the preferred column", func(t *testing.T) {
		ta := newTextArea(t, "abcdef\nx\nlonger line")
		ta.Arrange(render.Rect{X: 0, Y: 0, W: 300, H: 100})
		ta.SetCursor(0, 4)
		ta.KeyAction(KeyDown, 0)
		line, col := ta.CursorPos()
		if line != 1 || col != 1 {
			t.Errorf("cursor = %d:%d, want 1:1", line, col)
		}
		ta.KeyAction(KeyDown, 0)
		line, col = ta.CursorPos()
		if line != 2 || col < 3 {
			t.Errorf("cursor = %d:%d, want line 2 near col 4", line, col)
		}
		ta.KeyAction(KeyUp, 0)
		line, _ = ta.CursorPos()
		if line != 1 {
			t.Errorf("cursor line = %d, want 1", line)
		}
	})

	t.Run("typing replaces a multi-line selection", func(t *testing.T) {
		ta := newTextArea(t, "one\ntwo\nthree")
		ta.SelectAll()
		ta.InsertRune('X')
		if got := ta.Text(); got != "X" {
			t.Errorf("text = %q, want X", got)
		}
	})

	t.Run("selected text spans lines with newlines", func(t *testing.T) {
		ta := newTextArea(t, "one\ntwo\nthree")
		ta.SetCursor(2, 3)
		ta.anchor = pos{0, 1}
		got, ok := ta.SelectedText()
		if !ok {
			t.Fatal("no selection reported")
		}
		if got != "ne\ntwo\nthr" {
			t.Errorf("selected = %q, want ne\\ntwo\\nthr", got)
		}
	})

	t.Run("cut via delete removes across lines", func(t *testing.T) {
		ta := newTextArea(t, "one\ntwo")
		ta.SelectAll()
		ta.Delete()
		if got := ta.Text(); got != "" {
			t.Errorf("text = %q, want empty", got)
		}
		if strings.Count(ta.Text(), "\n") != 0 {
			t.Error("document must collapse to a single empty line")
		}
	})
}

// An accessibility pass over an unchanged area reads the contents it
// joined on the pass before; an edit, a set, an undo and the initial
// empty document each read what the area holds.
func TestTextAreaTextJoinsOncePerEdit(t *testing.T) {
	ta := newTextArea(t, "")
	if got := Describe(ta).Text; got != "" {
		t.Fatalf("a new area describes %q, want empty", got)
	}
	ta.SetText(strings.Repeat("a line of the document\n", 1999) + "last")
	first := Describe(ta).Text
	if allocs := testbuild.AllocsPerRun(10, func() { _ = ta.Text() }); allocs != 0 {
		t.Errorf("reading an unchanged 2,000-line area allocates %v times, want 0", allocs)
	}
	if second := Describe(ta).Text; memory.IdentityOf(second) != memory.IdentityOf(first) {
		t.Error("a second accessibility pass over an unchanged area joined the document again")
	}
	ta.SetCursor(1999, 4)
	ta.Insert("é")
	if got := ta.Text(); !strings.HasSuffix(got, "\nlasté") || len(got) != len(first)+len("é") {
		t.Errorf("after an insert Text ends %q, want the insert", got[len(got)-10:])
	}
	ta.Undo()
	if got := ta.Text(); got != first {
		t.Error("after an undo Text differs from the document before the insert")
	}
	ta.SetText("x\ny")
	if got := ta.Text(); got != "x\ny" {
		t.Errorf("after SetText Text = %q, want %q", got, "x\ny")
	}
}

// An area sets in the family that the stylesheet declares for it, and one that
// the resolver does not know leaves it the face it was made with.
func TestTextAreaSetsInItsOwnFamily(t *testing.T) {
	other, err := render.NewFixtureTypeface()
	if err != nil {
		t.Fatal(err)
	}
	SetFaceResolver(func(family string, _ int) (render.Font, bool) { return other, family == "Other" })
	t.Cleanup(func() { SetFaceResolver(nil) })
	root := NewBox(Column, 0, 0)
	attachSheet(t, root, NewStylesheet(".other { font-family: Other; } .unknown { font-family: Nobody; }", StylePriorityUser))
	const text = "Wide words"
	for class, want := range map[string]render.Font{"other": other, "unknown": entryFace(t), "plain": entryFace(t)} {
		area := newTextArea(t, text)
		area.AddClass(class)
		root.Append(area, false)
		SizeWithin(root, Size{W: 600, H: 400})
		px := area.px()
		if got, of := area.font().Shape(text, px).Advance(), want.Shape(text, px).Advance(); got != of {
			t.Errorf("%s sets it %v wide, want %v", class, got, of)
		}
	}
	if other.Shape(text, 14).Advance() == entryFace(t).Shape(text, 14).Advance() {
		t.Fatal("the two faces measure alike: the test proves nothing")
	}
}
