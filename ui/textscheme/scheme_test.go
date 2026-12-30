package textscheme

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/golden"
	"github.com/stubbedev/lys/lib/highlight"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// sample is the document the scheme goldens render: Markdown around a
// fenced Go block.
const sample = "# Highlight\n" +
	"Some *emphasis*, **strong** and `code`.\n" +
	"- see [docs](https://x.y)\n" +
	"```go\n" +
	"// Sum adds.\n" +
	"func Sum(xs []int) int {\n" +
	"\tn := 0 // total\n" +
	"\tfor _, x := range xs { n += x }\n" +
	"\treturn n + len(\"a\\tb\")\n" +
	"}\n" +
	"```"

// TestGoldenSchemes renders the sample through each Adwaita scheme on
// its theme.
func TestGoldenSchemes(t *testing.T) {
	face, err := render.NewFixtureTypeface()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		th   *widget.Theme
	}{{"scheme-adwaita", widget.LightTheme()}, {"scheme-adwaita-dark", widget.DarkTheme()}} {
		prev := widget.Current()
		widget.SetTheme(tc.th)
		ta := widget.NewTextArea(widget.TextFace{Font: face, Px: 13}, tc.th.Text)
		ta.SetText(strings.ReplaceAll(sample, "\t", "    "))
		ta.SetHighlighter(highlight.Markdown{}, For(tc.th))
		const w, h = 360, 220
		widget.SizeWithin(ta, widget.Size{W: w, H: h})
		ta.Arrange(render.Rect{W: w, H: h})
		stride := render.Stride(w)
		buf := make([]byte, stride*h)
		cv := render.New(buf, stride, w, h)
		cv.Clear(cv.Rect(), tc.th.Bg)
		ta.Paint(cv)
		widget.SetTheme(prev)
		golden.Check(t, "testdata/golden", tc.name, render.NRGBA(buf, stride, w, h), golden.Tolerance{})
	}
}
