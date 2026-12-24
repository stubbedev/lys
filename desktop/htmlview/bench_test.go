package htmlview

import (
	"context"
	"fmt"
	"image"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/third_party/onerender"
)

func newsletter() []byte {
	var b strings.Builder
	b.WriteString(`<html><head><style>.c{max-width:600px;margin:0 auto;font-family:-apple-system,Helvetica,Arial,sans-serif}.r td{padding:8px;border-bottom:1px solid #eee}.h{font-size:20px;font-weight:600;color:#24292f}a:hover{color:#0969da}@media (max-width:600px){.c{width:100%!important}}</style></head><body><table class="c" width="600" cellpadding="0" cellspacing="0">`)
	for i := range 60 {
		fmt.Fprintf(&b, `<tr class="r"><td style="background-color:#f6f8fa"><span class="h">Item %d</span><p style="color:#57606a;line-height:1.5">Lorem ipsum dolor sit amet, consectetur adipiscing elit, sed do eiusmod tempor incididunt ut labore et dolore magna aliqua. <a href="https://example.com/%d">View it</a></p></td><td width="120" align="right">KON-%d</td></tr>`, i, i, 14000+i)
	}
	b.WriteString("</table></body></html>")
	return []byte(b.String())
}

func BenchmarkOpenToFirstTile(b *testing.B) {
	src := Source{HTML: newsletter(), Look: darkTheme}
	host := testHost(b)
	b.ReportAllocs()
	for b.Loop() {
		d, err := Prepare(context.Background(), src, host, Viewport{Width: 700, DPR: 2})
		if err != nil {
			b.Fatal(err)
		}
		if _, err := d.Tile(0); err != nil {
			b.Fatal(err)
		}
		if err := d.Drop(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkReflowToANewWidth(b *testing.B) {
	d := preparedNewsletter(b)
	widths := [2]float64{700, 560}
	i := 0
	b.ReportAllocs()
	for b.Loop() {
		i++
		if err := d.Fit(Viewport{Width: widths[i%2], DPR: 2}); err != nil {
			b.Fatal(err)
		}
	}
}

func preparedNewsletter(tb testing.TB) *Document {
	tb.Helper()
	d, err := Prepare(context.Background(), Source{HTML: newsletter(), Look: darkTheme}, testHost(tb), Viewport{Width: 700, DPR: 2})
	if err != nil {
		tb.Fatal(err)
	}
	return d
}

func BenchmarkLayOutAMessage(b *testing.B) {
	src := Source{HTML: newsletter(), Look: darkTheme}
	host := testHost(b)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Prepare(context.Background(), src, host, Viewport{Width: 700, DPR: 2}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkPaintATile(b *testing.B) {
	d := preparedNewsletter(b)
	b.ReportAllocs()
	for b.Loop() {
		if err := d.Drop(); err != nil {
			b.Fatal(err)
		}
		if _, err := d.Tile(0); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkRepaintADraggedSelection(b *testing.B) {
	d := preparedNewsletter(b)
	if _, err := d.Tile(0); err != nil {
		b.Fatal(err)
	}
	if err := d.Press(20, 20, 1, false); err != nil {
		b.Fatal(err)
	}
	ends := [2]float64{120, 200}
	i := 0
	b.ReportAllocs()
	for b.Loop() {
		i++
		if err := d.Drag(300, ends[i%2]); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkDrawShownTiles(b *testing.B) {
	d := preparedNewsletter(b)
	draw := func(image.Image, image.Point) {}
	if err := d.Draw(image.Rect(0, 0, d.deviceWidth(), 1500), draw); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if err := d.Draw(image.Rect(0, 0, d.deviceWidth(), 1500), draw); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkRepaintARestyledTile(b *testing.B) {
	d := preparedNewsletter(b)
	if _, err := d.Tile(0); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if err := d.relayOut(); err != nil {
			b.Fatal(err)
		}
		if _, err := d.Tile(0); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkRepaintATile(b *testing.B) {
	d := preparedNewsletter(b)
	t := drawnTile(b, d)
	b.ReportAllocs()
	for b.Loop() {
		if err := d.draw(place{}, t, t.pix.Rect); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkHoverALink(b *testing.B) {
	d := preparedNewsletter(b)
	drawnTile(b, d)
	over, off := linkPoints(b, d)
	i := 0
	b.ReportAllocs()
	for b.Loop() {
		i++
		if _, err := d.Hover(over[i%2], off[i%2]); err != nil {
			b.Fatal(err)
		}
	}
}

func drawnTile(tb testing.TB, d *Document) *tile {
	tb.Helper()
	t, err := d.tile(place{})
	if err != nil {
		tb.Fatal(err)
	}
	return t
}

func linkPoints(tb testing.TB, d *Document) (xs, ys [2]float64) {
	tb.Helper()
	tree := d.page.Tree()
	for n := tree.Root(); n != onerender.NoNode; n = nextInOrder(tree, n) {
		if tree.Tag(n) != "a" {
			continue
		}
		r, ok := d.page.BoundingClientRect(n)
		if !ok {
			tb.Fatal("the link has no box")
		}
		x, y := (r.X+r.W/2)*d.zoom(), (r.Y+r.H/2)*d.zoom()
		return [2]float64{x, x}, [2]float64{y, y - r.H*d.zoom()}
	}
	tb.Fatal("the newsletter has no link")
	return xs, ys
}
