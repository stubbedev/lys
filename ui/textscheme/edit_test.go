package textscheme

import (
	"strconv"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/highlight"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// countingHL counts the lines h styles.
type countingHL struct {
	h     widget.Highlighter
	lines int
}

func (c *countingHL) Highlight(line []rune, state int) ([]widget.TextSpan, int) {
	c.lines++
	return c.h.Highlight(line, state)
}

// yamlArea paints a 2,000-line YAML document in a TextArea styled
// through a counting YAML highlighter.
func yamlArea(t *testing.T) (*widget.TextArea, *countingHL, func()) {
	t.Helper()
	face, err := render.NewFixtureTypeface()
	if err != nil {
		t.Fatal(err)
	}
	lines := make([]string, 2000)
	for i := range lines {
		lines[i] = "key" + strconv.Itoa(i) + ": value"
	}
	for i := 6; i < 10; i++ {
		lines[i] = "  indented text"
	}
	ta := widget.NewTextArea(widget.TextFace{Font: face, Px: 13}, widget.Current().Text)
	ta.SetText(strings.Join(lines, "\n"))
	hl := &countingHL{h: highlight.YAML{}}
	ta.SetHighlighter(hl, For(widget.Current()))
	const w, h = 300, 200
	paint := func() {
		widget.SizeWithin(ta, widget.Size{W: w, H: h})
		ta.Arrange(render.Rect{W: w, H: h})
		stride := render.Stride(w)
		ta.Paint(render.New(make([]byte, stride*h), stride, w, h))
	}
	paint()
	return ta, hl, paint
}

// Editing the settings YAML editor's text restyles the lines the edit
// touched and those whose YAML state it changed, not the rest of the
// document (#742).
func TestYAMLEditRestylesTheAffectedLines(t *testing.T) {
	t.Run("enter on line 5 restyles the two lines it made", func(t *testing.T) {
		ta, hl, paint := yamlArea(t)
		before := hl.lines
		ta.SetCursor(5, 3)
		ta.KeyAction(widget.KeyEnter, 0)
		paint()
		if got := hl.lines - before; got != 2 {
			t.Errorf("enter restyled %d lines, want 2", got)
		}
	})

	t.Run("opening a block scalar restyles through its end", func(t *testing.T) {
		ta, hl, paint := yamlArea(t)
		before := hl.lines
		ta.SetCursor(5, len("key5: value"))
		for range len("value") {
			ta.Backspace()
		}
		ta.InsertRune('|')
		paint()
		if got := hl.lines - before; got != 6 {
			t.Errorf("a block scalar over lines 6 to 9 restyled %d lines, want 6: its opener, its 4 lines and the line ending it", got)
		}
	})
}
