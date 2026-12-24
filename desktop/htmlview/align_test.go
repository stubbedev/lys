package htmlview

import (
	"math"
	"strings"
	"testing"
)

// The line of these pages is 300 px wide, with a table of 100 px and a word in
// it.
const (
	alignedLine  = 300
	alignedTable = `<span id=word>x</span><table id=table width=100 cellspacing=0 cellpadding=0><tr><td><span id=inner>x</span></table>`
)

type sideOf struct{ word, table, inner string }

// liesAt says where on their lines the word, the table and the table's own word
// of an aligned page lie.
func liesAt(t *testing.T, doctype, html string) sideOf {
	t.Helper()
	d := prepare(t, doctype+`<style>body{margin:0;font:16px sans-serif}td,th,p{padding:0;margin:0;font-weight:400}.line{width:300px}</style>`+html, nil, oneToOne)
	side := func(id string, from, width float64) string {
		b := boxOf(t, d, id)
		switch {
		case math.Abs(b.X-from) < 1:
			return "left"
		case math.Abs(b.X+b.W-from-width) < 1:
			return "right"
		case math.Abs(b.X+b.W/2-from-width/2) < 1:
			return "center"
		}
		t.Fatalf("#%s lies at %v of a line from %v, %v wide, in %s", id, b, from, width, html)
		return ""
	}
	table := boxOf(t, d, "table")
	return sideOf{side("word", 0, alignedLine), side("table", 0, alignedLine), side("inner", table.X, table.W)}
}

func TestAnAlignAttributeMovesTheTextAndTheTablesButNotTheirCells(t *testing.T) {
	inTable := func(before, after string) string {
		return `<table width=300 cellspacing=0>` + before + alignedTable + after + `</table>`
	}
	for element, html := range map[string]string{
		"div":           `<div class=line ALIGN>` + alignedTable + `</div>`,
		"tr":            inTable(`<tr ALIGN><td>`, ``),
		"td":            inTable(`<tr><td ALIGN>`, ``),
		"th":            inTable(`<tr><th ALIGN>`, ``),
		"thead":         inTable(`<thead ALIGN><tr><td>`, ``),
		"tbody":         inTable(`<tbody ALIGN><tr><td>`, ``),
		"tfoot":         inTable(`<tfoot ALIGN><tr><td>`, ``),
		"a div in a td": inTable(`<tr><td ALIGN><div>`, `</div>`),
		"an item":       `<div class=line ALIGN><ul style="margin:0;padding:0;list-style:none"><li>` + alignedTable + `</ul></div>`,
	} {
		for align, want := range map[string]sideOf{
			`align=left`:                          {"left", "left", "left"},
			`align=right`:                         {"right", "right", "left"},
			`align=center`:                        {"center", "center", "left"},
			`align=MIDDLE`:                        {"center", "center", "left"},
			`align=nonsense`:                      {"left", "left", "left"},
			`align=right style="text-align:left"`: {"left", "left", "left"},
			`align=left dir=rtl`:                  {"left", "left", "right"},
			`align=center dir=rtl`:                {"center", "center", "right"},
			`align=right dir=rtl`:                 {"right", "right", "right"},
		} {
			if element == "th" && align == `align=nonsense` {
				want.word = "center"
			}
			// Without a doctype a table starts text-align over by itself.
			for _, doctype := range []string{"", "<!DOCTYPE html>"} {
				if element == "th" && align == `align=nonsense` && doctype != "" {
					want.inner = "center"
				}
				if got := liesAt(t, doctype, strings.Replace(html, "ALIGN", align, 1)); got != want {
					t.Errorf("%s with %s and doctype %q: %+v, want %+v", element, align, doctype, got, want)
				}
			}
		}
	}
}

func TestATableEndsTheAlignmentThatMovedIt(t *testing.T) {
	for name, c := range map[string]struct {
		open, cell                   string
		table, inQuirks, inStandards string
	}{
		"center":                 {`<center style="width:300px">`, ``, "center", "left", "left"},
		"a div":                  {`<div align=center style="width:300px">`, ``, "center", "left", "left"},
		"center, a cell's own":   {`<center style="width:300px">`, `align=right`, "center", "right", "right"},
		"a div, a cell's own":    {`<div align=center style="width:300px">`, `align=right`, "center", "right", "right"},
		"a style moves no table": {`<div style="width:300px;text-align:center">`, ``, "left", "left", "center"},
	} {
		for doctype, inner := range map[string]string{"": c.inQuirks, "<!DOCTYPE html>": c.inStandards} {
			want := sideOf{"center", c.table, inner}
			if got := liesAt(t, doctype, c.open+strings.Replace(alignedTable, "<td>", "<td "+c.cell+">", 1)); got != want {
				t.Errorf("%s after doctype %q: %+v, want %+v", name, doctype, got, want)
			}
		}
	}
}

func TestABlockPictureStartsWhereItsDirectionDoesUnlessAligned(t *testing.T) {
	for open, x := range map[string]float64{
		`<div style="width:300px">`:                     0,
		`<div style="width:300px" dir=rtl>`:             260,
		`<center style="width:300px" dir=rtl>`:          130,
		`<div style="width:300px" dir=rtl align=left>`:  0,
		`<div style="width:300px" dir=ltr align=right>`: 260,
	} {
		d := prepare(t, `<body style="margin:0">`+open+`<img id=x src="cid:0" style="display:block" width=40 height=20>`,
			map[string][]byte{"cid:0": bluePNG(t, 40, 20)}, oneToOne)
		if got := boxOf(t, d, "x").X; got != x {
			t.Errorf("in %s it is at %v, want %v", open, got, x)
		}
	}
}
