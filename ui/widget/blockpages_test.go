package widget

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

func TestPagesAreCutBetweenLines(t *testing.T) {
	line := func(top, bottom int) printedLine { return printedLine{top: top, bottom: bottom} }
	held := func(top, bottom int) printedLine { return printedLine{top: top, bottom: bottom, held: true} }
	for name, c := range map[string]struct {
		lines []printedLine
		want  []int
	}{
		"nothing":                              {nil, []int{0}},
		"what fits":                            {[]printedLine{line(0, 50), line(50, 100)}, []int{0}},
		"a line over the end":                  {[]printedLine{line(0, 50), line(60, 110)}, []int{0, 60}},
		"a heading goes with its text":         {[]printedLine{line(0, 40), line(50, 70), held(80, 110)}, []int{0, 50}},
		"headings in a row do":                 {[]printedLine{line(0, 40), line(50, 60), held(62, 70), held(80, 110)}, []int{0, 50}},
		"headings that fill a page do not":     {[]printedLine{line(0, 60), held(62, 101)}, []int{0, 62}},
		"a heading and more than a page of it": {[]printedLine{line(0, 40), line(50, 70), held(80, 175)}, []int{0, 80}},
		"a line higher than a page":            {[]printedLine{line(0, 10), line(20, 250), line(250, 260)}, []int{0, 20, 120, 220}},
	} {
		if got := cutPages(c.lines, 100); !slices.Equal(got, c.want) {
			t.Errorf("%s is cut at %v, want %v", name, got, c.want)
		}
	}
}

func TestEveryLineIsWholeOnOnePage(t *testing.T) {
	src := strings.Repeat("## Part\n\n"+strings.Repeat("alpha bravo charlie delta echo ", 12)+"\n\n- one\n- two\n\n| a | b |\n|---|---|\n| c | d |\n\n", 8)
	e := sampleEditor(t, src)
	size := Size{W: 300, H: 200}
	p := e.Pages(size)
	if p.Len() < 5 {
		t.Fatalf("there are %d pages", p.Len())
	}
	lines := e.printedLines()
	for _, cut := range p.cuts[1:p.Len()] {
		for i, l := range lines {
			if l.top < cut && l.bottom > cut {
				t.Errorf("line %d, from %d to %d, is cut at %d", i, l.top, l.bottom, cut)
			}
			if l.top == cut && l.held {
				t.Errorf("a page starts at line %d, apart from its heading", i)
			}
		}
	}
	for i := range p.Len() {
		if h := p.cuts[i+1] - p.cuts[i]; h <= 0 || i < p.Len()-1 && h > size.H {
			t.Errorf("page %d is %d high", i, h)
		}
		data := make([]byte, render.Stride(400)*300)
		p.Paint(render.New(data, render.Stride(400), 400, 300), i, Point{X: 50, Y: 50})
		inked := false
		for at, v := range data {
			if v == 0 {
				continue
			}
			inked = true
			if x, y := at%render.Stride(400)/4, at/render.Stride(400); x < 50 || y < 50 || x >= 350 || y >= 250 {
				t.Fatalf("page %d paints at %d,%d, outside of it", i, x, y)
			}
		}
		if !inked {
			t.Errorf("page %d is empty", i)
		}
	}
}
