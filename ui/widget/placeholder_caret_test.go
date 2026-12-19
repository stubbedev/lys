package widget

import (
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

var (
	placeholderCaretColor = render.RGB(0xff, 0x00, 0x00)
	placeholderTextColor  = render.RGB(0x00, 0x00, 0xff)
)

type placeholderCaretField struct {
	w           Widget
	caret       func() (render.Rect, bool)
	caretHidden func() bool
	text        func() render.Rect
	caretEdge   Direction
	placeholder string
}

func coverageIn(data []byte, w int, r render.Rect, channel func(render.Color) uint8) []uint8 {
	out := make([]uint8, 0, r.W*r.H)
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			out = append(out, channel(pxAt(data, w, x, y)))
		}
	}
	return out
}

func anyCoverage(ink []uint8) bool {
	for _, v := range ink {
		if v != 0 {
			return true
		}
	}
	return false
}

func assertPlaceholderCaret(t *testing.T, f placeholderCaretField) {
	t.Helper()
	c := pinAnimClock(t)
	loadCSS(t, `entry, textview { caret-color: #ff0000; background-color: #000000; } text > placeholder { color: #00ff00; }`)
	const w, h = 200, 80
	other := newFocusTarget()
	root := NewBox(Column, 0, 0)
	root.Append(f.w, false).Append(other, false)
	c.arrangeTree(t, root, w, h)
	r := &Router{Root: root}
	shot := func() []byte {
		data := make([]byte, render.Stride(w)*h)
		f.w.Paint(render.New(data, render.Stride(w), w, h))
		return data
	}
	area := f.text()
	green := func(c render.Color) uint8 { return c.G() }
	blue := func(c render.Color) uint8 { return c.B() }

	if err := r.SetFocus(other); err != nil {
		t.Fatal(err)
	}
	if _, ok := f.caret(); ok {
		t.Fatal("a blurred field has a caret")
	}
	blurred := shot()
	placeholderInk := coverageIn(blurred, w, area, green)
	if !anyCoverage(placeholderInk) {
		t.Fatal("a blurred field painted no placeholder")
	}

	if err := r.SetFocus(f.w); err != nil {
		t.Fatal(err)
	}
	caret, ok := f.caret()
	if !ok {
		t.Fatal("a focused empty field has no caret")
	}
	if want := startEdgeX(area, caret.W, f.caretEdge); caret.X != want {
		t.Errorf("caret x %d, want the start edge %d", caret.X, want)
	}
	focused := shot()
	if got := pxAt(focused, w, caret.X, caret.Y+caret.H/2); got != placeholderCaretColor {
		t.Errorf("caret %v painted %v, want the caret color %v", caret, got, placeholderCaretColor)
	}
	for y := area.Y; y < area.Y+area.H; y++ {
		for x := area.X; x < area.X+area.W; x++ {
			if caret.Contains(x, y) {
				continue
			}
			if got, want := pxAt(focused, w, x, y), pxAt(blurred, w, x, y); got != want {
				t.Fatalf("with the caret shown (%d,%d) painted %v, blurred %v: the caret moved the placeholder", x, y, got, want)
			}
		}
	}

	if !c.step() || !f.caretHidden() {
		t.Fatal("the caret did not blink off")
	}
	if got := coverageIn(shot(), w, area, green); string(got) != string(placeholderInk) {
		t.Error("mid-blink the placeholder inks other pixels than blurred")
	}

	for _, ch := range f.placeholder {
		r.Type(ch)
	}
	if !c.step() || !f.caretHidden() {
		t.Fatal("the caret did not blink off after typing")
	}
	if got := coverageIn(shot(), w, area, blue); string(got) != string(placeholderInk) {
		t.Errorf("the typed %q inks other pixels than its placeholder did", f.placeholder)
	}
}

func startEdgeX(c render.Rect, cw int, d Direction) int {
	if d == DirectionRTL {
		return c.X + c.W - cw
	}
	return c.X
}

var placeholderCaretCases = []struct {
	name, placeholder string
	dir, caretEdge    Direction
}{
	{"ltr", "Message", DirectionLTR, DirectionLTR},
	{"forced-rtl", "Message", DirectionRTL, DirectionRTL},
	{"hebrew", "שלום", DirectionRTL, DirectionRTL},
	{"hebrew-auto", "שלום", DirectionAuto, DirectionLTR},
}

func TestEntryCaretLeavesPlaceholderAndTextInPlace(t *testing.T) {
	for _, tc := range placeholderCaretCases {
		t.Run(tc.name, func(t *testing.T) {
			e := NewEntry(TextFace{Font: bidiFace(t), Px: 14}, placeholderTextColor)
			e.SetDirection(tc.dir)
			e.SetPlaceholder(tc.placeholder)
			assertPlaceholderCaret(t, placeholderCaretField{
				w:           e,
				caret:       func() (render.Rect, bool) { return e.caretRect(e.shape(e.displayText())) },
				caretHidden: e.blink.Hidden,
				text:        e.contentRect,
				caretEdge:   tc.caretEdge,
				placeholder: tc.placeholder,
			})
		})
	}
}

func TestPasswordEntryCaretSitsAtStartEdge(t *testing.T) {
	for _, tc := range placeholderCaretCases {
		t.Run(tc.name, func(t *testing.T) {
			e := NewEntry(TextFace{Font: bidiFace(t), Px: 14}, placeholderTextColor)
			e.SetEcho(EchoPassword)
			e.SetDirection(tc.dir)
			e.SetPlaceholder(tc.placeholder)
			arrangeTree(t, e, 200, 40)
			if err := (&Router{Root: e}).SetFocus(e); err != nil {
				t.Fatal(err)
			}
			c, ok := e.caretRect(e.shape(e.displayText()))
			if want := startEdgeX(e.contentRect(), c.W, tc.caretEdge); !ok || c.X != want {
				t.Errorf("caret %v (shown %v), want x at the start edge %d", c, ok, want)
			}
		})
	}
}

func TestTextAreaCaretLeavesPlaceholderAndTextInPlace(t *testing.T) {
	for _, tc := range placeholderCaretCases {
		t.Run(tc.name, func(t *testing.T) {
			ta := NewTextArea(TextFace{Font: bidiFace(t), Px: 14}, placeholderTextColor)
			ta.SetDirection(tc.dir)
			ta.SetPlaceholder(tc.placeholder)
			assertPlaceholderCaret(t, placeholderCaretField{
				w:           ta,
				caret:       ta.caretRect,
				caretHidden: ta.blink.Hidden,
				text:        ta.textRect,
				caretEdge:   tc.caretEdge,
				placeholder: tc.placeholder,
			})
		})
	}
}
