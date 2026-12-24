package htmlview

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

func TestTheLayoutSizeOfADocumentIsWhatItHolds(t *testing.T) {
	const page = 40_000
	of := func(piece string) string { return strings.Repeat(piece, page/len(piece)) }
	for name, html := range map[string]string{
		"paragraphs":       of("<p>" + strings.Repeat(paragraph, 4) + "</p>"),
		"lines":            "<pre>" + of("a line of a log that is as long as many another line\n") + "</pre>",
		"one word":         of("a"),
		"links":            of(`<p>a few words and <a href="https://example.com/x/y/z">more of them</a></p>`),
		"tables":           of(`<table width="600" style="margin:0"><tr><td style="padding:4px"><b>Item</b></td><td align=right>10,00</td></tr></table>`),
		"tables in tables": of(`<table><tr><td><table><tr><td><div><span style="font-size:12px">x</span></div></td></tr></table></td></tr></table>`),
		"breaks":           of("<br>"),
		"a stylesheet":     "<style>" + of(".a p>b{color:red;margin:3px}\n") + "</style><p>x</p>",
	} {
		if ratio := sizeToHeld(t, html); ratio < 0.75 || ratio > 3 {
			t.Errorf("%s: the layout is said to be %.2f times what it holds", name, ratio)
		}
	}
	if ratio := sizeToHeld(t, of("日本語の文章です。")); ratio < 1 {
		t.Errorf("CJK: the layout is said to be %.2f times what it holds", ratio)
	}
}

// sizeToHeld is how many times what a dropped document of html holds its
// layout size is.
func sizeToHeld(t *testing.T, html string) float64 {
	t.Helper()
	var size int
	held := testbuild.Held(func() *Document {
		d := prepare(t, html, nil, Viewport{Width: 700, DPR: 2})
		if err := d.Drop(); err != nil {
			t.Fatal(err)
		}
		size = d.LayoutSize()
		return d
	}).Bytes
	return float64(size) / float64(held)
}
