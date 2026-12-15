package htmlview

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/htmlview/htmlviewtest"
)

func newsletter() []byte {
	var b strings.Builder
	b.WriteString(`<html><head><style>.c{max-width:600px;margin:0 auto;font-family:-apple-system,Helvetica,Arial,sans-serif}.r td{padding:8px;border-bottom:1px solid #eee}.h{font-size:20px;font-weight:600;color:#24292f}@media (max-width:600px){.c{width:100%!important}}</style></head><body><table class="c" width="600" cellpadding="0" cellspacing="0">`)
	for i := range 60 {
		fmt.Fprintf(&b, `<tr class="r"><td style="background-color:#f6f8fa"><span class="h">Item %d</span><p style="color:#57606a;line-height:1.5">Lorem ipsum dolor sit amet, consectetur adipiscing elit, sed do eiusmod tempor incididunt ut labore et dolore magna aliqua. <a href="https://example.com/%d">View it</a></p></td><td width="120" align="right">KON-%d</td></tr>`, i, i, 14000+i)
	}
	b.WriteString("</table></body></html>")
	return []byte(b.String())
}

func BenchmarkOpenToFirstTile(b *testing.B) {
	src := Source{HTML: newsletter(), Look: darkTheme}
	fonts := NewFonts(htmlviewtest.Geist{}, geistDesktop, nil)
	for b.Loop() {
		d, err := Prepare(context.Background(), src, fonts, Viewport{Width: 700, DPR: 2})
		if err != nil {
			b.Fatal(err)
		}
		if _, err := d.Tile(0); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkReflowToANewWidth(b *testing.B) {
	d, err := Prepare(context.Background(), Source{HTML: newsletter(), Look: darkTheme}, NewFonts(htmlviewtest.Geist{}, geistDesktop, nil), Viewport{Width: 700, DPR: 2})
	if err != nil {
		b.Fatal(err)
	}
	widths := [2]float64{700, 560}
	i := 0
	for b.Loop() {
		i++
		if err := d.Fit(Viewport{Width: widths[i%2], DPR: 2}); err != nil {
			b.Fatal(err)
		}
	}
}
