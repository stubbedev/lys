package onerender

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/third_party/onehtml"
)

func TestAWordThatBreaksAnywhereClaimsAtMostTheWordClaim(t *testing.T) {
	font, err := os.ReadFile(filepath.Join("..", "..", "woff2", "testdata", "mono.ttf"))
	if err != nil {
		t.Fatal(err)
	}
	fonts := NewFonts()
	if err := fonts.AddFace(font, FaceOptions{Family: "mono"}); err != nil {
		t.Fatal(err)
	}
	minContent := func(t *testing.T, style, html string, claim float64) float64 {
		t.Helper()
		doc, err := onehtml.Parse(strings.NewReader(`<!DOCTYPE html><div id="d" style="width:min-content;font:10px mono;` + style + `">` + html + `</div>`))
		if err != nil {
			t.Fatal(err)
		}
		p := NewPage(Options{Width: 1000, Height: 100, WordClaim: claim, Fonts: fonts})
		if err := p.LoadDocument(doc); err != nil {
			t.Fatal(err)
		}
		r, ok := p.BoundingClientRect(p.NodeOf(doc.ElementByID("d")))
		if !ok {
			t.Fatal("the box has none")
		}
		return r.W
	}
	const (
		anywhere = "overflow-wrap:anywhere"
		claim    = 80
	)
	letter := minContent(t, "", "a", 0)
	long := strings.Repeat("a", 40)
	for _, c := range []struct {
		name, style, html string
		claim, want       float64
	}{
		{"none, as CSS has it", anywhere, "aaaaaa", 0, letter},
		{"a short word", anywhere, "aaaaaa", claim, 6 * letter},
		{"the longer of two short words", anywhere, "aaa aaaaa", claim, 5 * letter},
		{"a long word", anywhere, long, claim, claim},
		{"a long word in two elements", anywhere, long + "<b>" + long + "</b>", claim, claim},
		{"a long word by word-break", "word-break:break-word", long, claim, claim},
		{"a long word after one that does not break", anywhere, `<i style="overflow-wrap:normal">aaaa</i>` + long, claim, 4*letter + claim},
		{"a letter wider than the claim", anywhere, `<b style="font-size:200px">aa</b>`, claim, 20 * letter},
		{"a long word that does not break", "", long, claim, 40 * letter},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := minContent(t, c.style, c.html, c.claim); math.Abs(got-c.want) > 0.05 {
				t.Errorf("the min-content width is %v, want %v", got, c.want)
			}
		})
	}
}
