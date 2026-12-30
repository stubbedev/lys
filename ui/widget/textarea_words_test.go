package widget

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
)

// wordArea is a focused area of s, as wide inside as the text fits.
func wordArea(t *testing.T, s, fits string) *TextArea {
	t.Helper()
	ta := NewTextArea(TextFace{Font: bidiFace(t), Px: 14}, render.RGB(255, 255, 255))
	ta.SetText(s)
	pad := textPad(Current())
	w := 0.0
	for _, r := range fits {
		w += ta.font().ShapeRune(r, ta.px()).Advance()
	}
	ta.Arrange(render.Rect{W: int(math.Ceil(w)) + pad.Left + pad.Right, H: 400})
	ta.focused = true
	ta.ensureRows(ta.wrapWidth())
	return ta
}

// rowTexts are the rows as they are cut from the lines shown.
func (t *TextArea) rowTexts() []string {
	t.ensureRows(t.wrapWidth())
	out := make([]string, len(t.rows))
	for i, r := range t.rows {
		out[i] = string(t.displayLine(r.line)[r.startCol:r.endCol])
	}
	return out
}

// caretRow is the row that the caret is drawn on.
func (t *TextArea) caretRow() int {
	r, _ := t.caretRect()
	return (r.Y + r.H/2 - t.textRect().Y) / t.lineHeight()
}

func TestTextAreaBreaksBetweenWords(t *testing.T) {
	for _, tc := range []struct {
		name, text, fits string
		rows             []string
	}{
		{"at the last space that fits", "one two three four", "one two thr", []string{"one two ", "three four"}},
		{"after a hyphen", "a well-known", "a well-kno", []string{"a well-", "known"}},
		{"spaces hang past the edge", "one two     three", "one two", []string{"one two     ", "three"}},
		{"a tab hangs", "one two\tthree", "one two", []string{"one two\t", "three"}},
		{"a line that ends in spaces is one row", "one two      ", "one two", []string{"one two      "}},
		{"inside a word that is wider alone", "a mmmmmm b", "mmm", []string{"a ", "mmm", "mmm ", "b"}},
		{"the rest of a word goes on", "mmmm b mmm", "mmm", []string{"mmm", "m b ", "mmm"}},
		{"never inside a character", "👍🏽👍🏽", "👍🏽👍", []string{"👍🏽", "👍🏽"}},
		{"right-to-left words", "אבג אבג אבג", "אבג אבג א", []string{"אבג אבג ", "אבג"}},
		{"each line for itself", "one two\n\nthree", "one tw", []string{"one ", "two", "", "three"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := wordArea(t, tc.text, tc.fits).rowTexts(); !slices.Equal(got, tc.rows) {
				t.Errorf("the rows are %q, want %q", got, tc.rows)
			}
		})
	}
}

func TestTheCaretStandsAtBothSidesOfABreak(t *testing.T) {
	ta := wordArea(t, "one two three", "one two t")
	left, width := ta.textRect().X, ta.wrapWidth()
	for _, tc := range []struct{ col, row int }{{0, 0}, {7, 0}, {8, 1}, {13, 1}} {
		ta.SetCursor(0, tc.col)
		if got := ta.caretRow(); got != tc.row {
			t.Errorf("the caret at %d stands on row %d, want %d", tc.col, got, tc.row)
		}
	}
	if ta.SetCursor(0, 8); ta.caretX(0, 8) != left {
		t.Errorf("the caret before the second row is at %d, want %d", ta.caretX(0, 8), left)
	}
	for _, text := range []string{"one two          ", "one two          three"} {
		ta := wordArea(t, text, "one two")
		if got := ta.caretX(0, 16); got != left+ta.wrapWidth() {
			t.Errorf("the caret after the spaces of %q is at %d, want the edge %d", text, got, left+width)
		}
	}
	rtl := wordArea(t, "אבג אבג          ", "אבג אבג")
	if got := rtl.caretX(0, 17); got != rtl.textRect().X {
		t.Errorf("the caret after spaces from the right is at %d, want the edge %d", got, rtl.textRect().X)
	}
}

func TestHomeAndEndStayOnTheRow(t *testing.T) {
	ta := wordArea(t, "one two three four", "one two thr")
	for _, tc := range []struct{ from, home, end int }{{2, 0, 7}, {10, 8, 18}} {
		for _, key := range []struct {
			code KeyAction
			want int
		}{{KeyEnd, tc.end}, {KeyEnd, tc.end}, {KeyHome, tc.home}, {KeyHome, tc.home}} {
			if key.code == KeyEnd {
				ta.SetCursor(0, tc.from)
			}
			ta.KeyAction(key.code, 0)
			if _, col := ta.CursorPos(); col != key.want {
				t.Errorf("key %v from %d goes to %d, want %d", key.code, tc.from, col, key.want)
			}
		}
	}
}

func TestUpAndDownTakeEachRow(t *testing.T) {
	for name, tc := range map[string]struct {
		text, fits string
		from       int
		down       []int
	}{
		"from inside a row":              {"mm mmm mmmm mm", "mmmm", 1, []int{4, 8, 13}},
		"past the end of a shorter row":  {"mmmm m mmmm", "mmmm", 4, []int{6, 11}},
		"past the end inside a word":     {"mmmmmmmmm", "mmm", 2, []int{5, 8}},
		"right to left":                  {"אאא אאא אאא", "אאאא", 1, []int{5, 9}},
		"from a row to one that is less": {"mmmm mm\nmmmm", "mmmm", 3, []int{7, 11}},
	} {
		t.Run(name, func(t *testing.T) {
			ta := wordArea(t, tc.text, tc.fits)
			ta.SetCaret(tc.from)
			for i, want := range tc.down {
				ta.KeyAction(KeyDown, 0)
				if got := ta.offsetOf(ta.cursor); got != want || ta.caretRow() != i+1 {
					t.Errorf("down %d goes to %d on row %d, want %d", i+1, got, ta.caretRow(), want)
				}
			}
			for i, want := range slices.Backward(append([]int{tc.from}, tc.down[:len(tc.down)-1]...)) {
				ta.KeyAction(KeyUp, 0)
				if got := ta.offsetOf(ta.cursor); got != want || ta.caretRow() != i {
					t.Errorf("up goes to %d on row %d, want %d on %d", got, ta.caretRow(), want, i)
				}
			}
		})
	}
}

func TestAClickStaysOnItsRow(t *testing.T) {
	for name, tc := range map[string]struct {
		text, fits         string
		start, middle, end [2]int
	}{
		"left to right": {"one two three four", "one two thr", [2]int{0, 8}, [2]int{4, 12}, [2]int{7, 18}},
		"right to left": {"אבג אבג אבגד", "אבג אבג א", [2]int{0, 8}, [2]int{4, 12}, [2]int{7, 12}},
	} {
		t.Run(name, func(t *testing.T) {
			ta := wordArea(t, tc.text, tc.fits)
			c := ta.textRect()
			near, far := c.X, c.X+c.W-1
			if strings.HasPrefix(name, "right") {
				near, far = far, near
			}
			for row := range 2 {
				y := c.Y + row*ta.lineHeight() + ta.lineHeight()/2
				for _, at := range []struct{ x, want int }{{near, tc.start[row]}, {ta.caretX(0, tc.middle[row]), tc.middle[row]}, {far, tc.end[row]}} {
					ta.ClickAt(Point{X: at.x, Y: y})
					if _, col := ta.CursorPos(); col != at.want || ta.caretRow() != row {
						t.Errorf("a click at %d on row %d goes to %d on row %d, want %d", at.x, row, col, ta.caretRow(), at.want)
					}
				}
			}
		})
	}
}

func TestASelectionAcrossABreakShowsOnItsRowsAlone(t *testing.T) {
	ta := wordArea(t, "before\none two     three\nafter", "one two")
	c, lineH := ta.textRect(), ta.lineHeight()
	ta.Select(11, 21)
	w, h := c.X+c.W+40, c.Y+4*lineH
	paint := func() []byte {
		data := make([]byte, render.Stride(w)*h)
		ta.Paint(render.New(data, render.Stride(w), w, h))
		return data
	}
	marked := paint()
	ta.focused = false
	ta.Select(0, 0)
	plain := paint()
	differs := func(r render.Rect) bool {
		for y := r.Y; y < r.Y+r.H; y++ {
			from, to := y*render.Stride(w)+r.X*4, y*render.Stride(w)+(r.X+r.W)*4
			if !slices.Equal(marked[from:to], plain[from:to]) {
				return true
			}
		}
		return false
	}
	x := ta.caretX(1, 4)
	for _, tc := range []struct {
		what string
		r    render.Rect
		want bool
	}{
		{"the line before", render.Rect{X: c.X + 2, Y: c.Y, W: c.W - 2, H: lineH}, false},
		{"before it", render.Rect{X: c.X, Y: c.Y + lineH, W: x - c.X, H: lineH}, false},
		{"the first row", render.Rect{X: x, Y: c.Y + lineH, W: c.X + c.W - x, H: lineH}, true},
		{"the second row", render.Rect{X: c.X, Y: c.Y + 2*lineH, W: ta.caretX(1, 14) - c.X, H: lineH}, true},
		{"the line after", render.Rect{X: c.X, Y: c.Y + 3*lineH, W: c.W, H: lineH}, false},
		{"past the edge", render.Rect{X: c.X + c.W, Y: c.Y, W: 40, H: 4 * lineH}, false},
	} {
		if got := differs(tc.r); got != tc.want {
			t.Errorf("%s is marked: %t", tc.what, got)
		}
	}
}

func TestWhatAnInputMethodComposesWrapsWithItsWord(t *testing.T) {
	ta := wordArea(t, "one two t", "one two thr")
	ta.SetCaret(9)
	ta.IMEPreedit("hree", 4, 4)
	if got, want := ta.rowTexts(), []string{"one two ", "three"}; !slices.Equal(got, want) {
		t.Errorf("composing, the rows are %q, want %q", got, want)
	}
	c, lineH := ta.textRect(), ta.lineHeight()
	if r := ta.IMECursorRect(); r.Y != c.Y+lineH || r.X != ta.caretX(0, 13) {
		t.Errorf("the input method is told of a caret at %v", r)
	}
	if got := ta.OffsetAt(Point{X: c.X + 1, Y: c.Y + lineH + lineH/2}); got != 8 {
		t.Errorf("the start of the second row is character %d, want 8", got)
	}
	if r, ok := ta.CharExtents(8); !ok || r.X != c.X || r.Y != c.Y+lineH {
		t.Errorf("character 8 is at %v", r)
	}
	ta.IMECommit("hree")
	if got, want := ta.rowTexts(), []string{"one two ", "three"}; !slices.Equal(got, want) {
		t.Errorf("then the rows are %q, want %q", got, want)
	}
}

func TestCharactersAreInTheirRow(t *testing.T) {
	ta := wordArea(t, "one two     three", "one two")
	c, lineH := ta.textRect(), ta.lineHeight()
	for i, r := range []rune(ta.Text()) {
		got, ok := ta.CharExtents(i)
		row := 0
		if i >= 12 {
			row = 1
		}
		if !ok || got.Y != c.Y+row*lineH || got.X < c.X || got.X+got.W > c.X+c.W {
			t.Errorf("character %d, %q, is at %v, want it on row %d inside %v", i, r, got, row, c)
		}
	}
}

func TestWrappingALineAgainAllocatesNothing(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	ta := wordArea(t, strings.Repeat("the quick brown fox ", 50), "the quick brown fox jumps")
	if got := testbuild.AllocsPerRun(20, func() {
		ta.perLine[0].metrics.stale()
		ta.rowsValid = false
		ta.ensureRows(ta.wrapWidth())
	}); got != 0 {
		t.Errorf("a line that wraps again takes %v allocations", got)
	}
}
