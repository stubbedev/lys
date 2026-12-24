package onerender

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/third_party/onehtml"
)

const resizeUserSheet = `body{color:rgb(1,2,3);font:10px mono;margin:0}`

func resizePage(t *testing.T, html string, o Options) (*Page, *onehtml.Document) {
	t.Helper()
	font, err := os.ReadFile(filepath.Join("..", "..", "woff2", "testdata", "mono.ttf"))
	if err != nil {
		t.Fatal(err)
	}
	o.Width, o.Height, o.DevicePixelRatio, o.Fonts = 800, 600, 1, NewFonts()
	if err := o.Fonts.AddFace(font, FaceOptions{Family: "mono"}); err != nil {
		t.Fatal(err)
	}
	doc, err := onehtml.Parse(strings.NewReader(`<!DOCTYPE html>` + html))
	if err != nil {
		t.Fatal(err)
	}
	p := NewPage(o)
	if err := p.LoadDocument(doc, onehtml.WithUserStylesheet(resizeUserSheet)); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	return p, doc
}

func resolved(t *testing.T, p *Page, n onehtml.Node, property string) string {
	t.Helper()
	v, ok := p.ResolvedValue(p.NodeOf(n), "", property)
	if !ok {
		t.Fatalf("no %s", property)
	}
	return v
}

func pointAt(p *Page, n onehtml.Node) PointerInput {
	r, _ := p.BoundingClientRect(p.NodeOf(n))
	return PointerInput{Action: PointerMove, X: r.X + 1, Y: r.Y + 1}
}

func TestAResizedPageKeepsTheUserStyleSheetItWasLoadedWith(t *testing.T) {
	for name, to := range map[string][3]float64{"to a width": {500, 600, 1}, "to a device pixel ratio": {800, 600, 2}} {
		t.Run(name, func(t *testing.T) {
			p, doc := resizePage(t, `<style>a:hover{color:rgb(9,9,9)}</style><p id="p">text</p><a id="a" href="x">link</a>`, Options{})
			p.Resize(to[0], to[1], to[2])
			text, link := doc.ElementByID("p"), doc.ElementByID("a")
			if got := resolved(t, p, text, "color"); got != "rgb(1, 2, 3)" {
				t.Errorf("the text is %s, want the user sheet's colour", got)
			}
			p.Pointer(pointAt(p, link))
			if got := resolved(t, p, link, "color"); got != "rgb(9, 9, 9)" {
				t.Errorf("the link under the pointer is %s, want its :hover rule's colour", got)
			}
			if got := resolved(t, p, text, "color"); got != "rgb(1, 2, 3)" {
				t.Errorf("once the pointer moved the text is %s, want the user sheet's colour", got)
			}
		})
	}
}

func TestAResizeCascadesOnlyWhereAStyleReadsTheDifference(t *testing.T) {
	const phone = `@media (max-width:600px){p{color:rgb(9,9,9)}}`
	for name, c := range map[string]struct {
		html    string
		width   float64
		cascade bool
		color   string
	}{
		"no rule reads it":                       {`<p id="p">text`, 500, false, "rgb(1, 2, 3)"},
		"a media rule stays as it was":           {`<style>` + phone + `</style><p id="p">text`, 700, false, "rgb(1, 2, 3)"},
		"a media rule turns":                     {`<style>` + phone + `</style><p id="p">text`, 500, true, "rgb(9, 9, 9)"},
		"a media rule inside another turns":      {`<style>@media screen{` + phone + `}</style><p id="p">text`, 500, true, "rgb(9, 9, 9)"},
		"rules nested in a layer and a selector": {`<style>@layer a{` + phone + `}p{&:hover{color:red}}</style><p id="p">text`, 700, false, "rgb(1, 2, 3)"},
		"a rule of keyframes and one for print":  {`<style>@keyframes k{to{color:red}}@media print{p{color:red}}</style><p id="p">text`, 500, false, "rgb(1, 2, 3)"},
		"a length of the viewport":               {`<p id="p" style="width:50vw">text`, 700, true, "rgb(1, 2, 3)"},
		"a style element for some media":         {`<style media="(max-width:600px)">p{color:rgb(9,9,9)}</style><p id="p">text`, 500, true, "rgb(9, 9, 9)"},
	} {
		t.Run(name, func(t *testing.T) {
			p, doc := resizePage(t, c.html, Options{})
			styles, state := p.styles, p.ViewportState(800, 600)
			p.Resize(c.width, 600, 1)
			if cascaded := p.styles != styles; cascaded != c.cascade {
				t.Errorf("the document was cascaded again: %v, want %v", cascaded, c.cascade)
			}
			if differs := p.ViewportState(c.width, 600) != state; differs != c.cascade {
				t.Errorf("the viewports are of two states: %v, want %v", differs, c.cascade)
			}
			if got := resolved(t, p, doc.ElementByID("p"), "color"); got != c.color {
				t.Errorf("the text is %s, want %s", got, c.color)
			}
		})
	}
}

// An edit made at a width whose cascade was put off is styled for that width.
func TestAnEditAfterAResizeIsStyledForTheNewWidth(t *testing.T) {
	p, doc := resizePage(t, `<style>@media (max-width:600px){p{color:rgb(9,9,9)}}</style><p id="p">text`, Options{})
	p.Resize(700, 600, 1)
	edited, changes, err := doc.Apply(onehtml.SetAttribute(doc.ElementByID("p"), "style", "width:50vw"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Update(edited, changes); err != nil {
		t.Fatal(err)
	}
	if got := resolved(t, p, edited.ElementByID("p"), "width"); got != "350px" {
		t.Errorf("half the viewport is %s, want 350px", got)
	}
}

func TestAnotherWidthShapesNoTextAgain(t *testing.T) {
	var html strings.Builder
	for i := range minShapeMemo {
		html.WriteString("<p>paragraph <b>" + strconv.Itoa(i) + "</b> of many</p>")
	}
	html.WriteString("<p>" + strings.Repeat("a long paragraph ", 100) + "</p>")
	p, _ := resizePage(t, html.String(), Options{})
	if p.ts.shaped < minShapeMemo {
		t.Fatalf("the first layout shaped %d texts", p.ts.shaped)
	}
	for _, width := range []float64{500, 300, 640} {
		before := p.ts.shaped
		p.Resize(width, 600, 1)
		p.Layout()
		if n := p.ts.shaped - before; n != 0 {
			t.Errorf("a layout %v px wide shaped %d texts again", width, n)
		}
	}
}

func TestAPageKeepsTheWorkspaceOfALayoutOnlyWhereItIsSmall(t *testing.T) {
	const few, many = 10, maxShapeMemoGlyphs / 100
	for name, c := range map[string]struct {
		paragraphs int
		free       func(*Page)
		kept       bool
	}{
		"little text, trimmed":  {few, (*Page).TrimWorkspace, true},
		"little text, released": {few, (*Page).ReleaseWorkspace, false},
		"much text, trimmed":    {many, (*Page).TrimWorkspace, false},
	} {
		var html strings.Builder
		for i := range c.paragraphs {
			html.WriteString("<p>paragraph " + strconv.Itoa(i) + strings.Repeat(" of text to shape", 10) + "</p>")
		}
		p, _ := resizePage(t, html.String(), Options{})
		var before, after DisplayList
		if err := p.Paint(&before, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		layouts := p.LayoutCount()
		c.free(p)
		if kept := len(p.ts.memo) > 0 || p.lctx != nil || p.paras != nil; kept != c.kept {
			t.Errorf("%s, a page keeps the workspace of its layout: %v, want %v", name, kept, c.kept)
		}
		if err := p.Paint(&after, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		if p.LayoutCount() != layouts || !slices.EqualFunc(before.Items(), after.Items(), func(a, b Item) bool { return a.Rect == b.Rect && a.Kind == b.Kind }) {
			t.Errorf("%s, a page is laid out or painted otherwise after", name)
		}
	}
}

func TestTextNoLongerInADocumentIsLetGoOf(t *testing.T) {
	p, _ := resizePage(t, `<p>text</p>`, Options{})
	for round := range 4 {
		var html strings.Builder
		for i := range minShapeMemo {
			html.WriteString("<p>round " + strconv.Itoa(round) + " text " + strconv.Itoa(i) + "</p>")
		}
		doc, err := onehtml.Parse(strings.NewReader(`<!DOCTYPE html>` + html.String()))
		if err != nil {
			t.Fatal(err)
		}
		if err := p.LoadDocument(doc); err != nil {
			t.Fatal(err)
		}
		p.Layout()
	}
	if kept := len(p.ts.memo) + len(p.ts.memoBefore); kept > 3*minShapeMemo {
		t.Errorf("after four documents %d shaped texts are kept, want those of the last two", kept)
	}
}

func TestAPageWithNoMotionShowsAChangedStyleAtOnce(t *testing.T) {
	const html = `<style>a{color:rgb(1,1,1);transition:color 1s;animation:k 1s}a:hover{color:rgb(9,9,9)}@keyframes k{from{margin-left:50px}}</style><a id="a" href="x">link</a>`
	for _, still := range []bool{true, false} {
		p, doc := resizePage(t, html, Options{NoMotion: still})
		link := doc.ElementByID("a")
		p.Pointer(pointAt(p, link))
		if got := resolved(t, p, link, "color") == "rgb(9, 9, 9)"; got != still {
			t.Errorf("without motion %v: the hovered link has its colour at once: %v", still, got)
		}
		if runs := p.anim != nil; runs == still {
			t.Errorf("without motion %v: an animation runs: %v", still, runs)
		}
	}
}

func TestAListIsMadeForTheDevicePixelsItIsAskedFor(t *testing.T) {
	p, _ := resizePage(t, `<div style="width:100.4px;height:10px;background:red"></div>`, Options{})
	for _, dpr := range []float64{0, 2, 5} {
		var l DisplayList
		if err := p.Paint(&l, PaintOptions{DevicePixelRatio: dpr}); err != nil {
			t.Fatal(err)
		}
		want := map[float64]float64{0: 100, 2: 100.5, 5: 100.4}[dpr]
		if got := l.Items()[0].Rect.W; got != want {
			t.Errorf("at %v device pixels a px the box is %v wide, want %v", dpr, got, want)
		}
	}
}
