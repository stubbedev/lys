package htmlview

import (
	"context"
	"fmt"
	"image/color"
	"strconv"
	"testing"

	"github.com/stubbedev/lys/lib/third_party/onerender"
)

func (c RGB) rgba() color.RGBA { return color.RGBA{R: c.R, G: c.G, B: c.B, A: 0xff} }

func prepareIn(t *testing.T, look Look, html string) *Document {
	t.Helper()
	d, err := Prepare(context.Background(), Source{HTML: []byte(html), Look: look}, testHost(t), Viewport{Width: 200, DPR: 1})
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	return d
}

// inkRule is a rule drawn in the text colour; linkRule one drawn in the
// colour of a link. Neither sets a colour of its own.
const (
	inkRule  = `<div style="height:10px;border-top:4px solid"></div>`
	linkRule = `<a href="#x" style="display:block;height:10px;border-top:4px solid"></a>`
)

// The ink, link and paper an unstyled document is drawn with, read at
// the rules and below them.
func drawn(t *testing.T, d *Document) (ink, link, paper color.RGBA) {
	t.Helper()
	return pixel(t, d, 50, 1), pixel(t, d, 50, 15), pixel(t, d, 50, 100)
}

func TestADocumentThatColoursNothingTakesTheThemesColours(t *testing.T) {
	for name, look := range map[string]Look{"dark": darkTheme, "light": lightTheme} {
		t.Run(name, func(t *testing.T) {
			d := prepareIn(t, look, `<body style="margin:0">`+inkRule+linkRule)
			ink, link, paper := drawn(t, d)
			if ink != look.Ink.rgba() || link != look.Link.rgba() || paper != look.Paper.rgba() {
				t.Errorf("ink %v, link %v, paper %v; want the theme's %v, %v, %v", ink, link, paper, look.Ink, look.Link, look.Paper)
			}
		})
	}
}

func TestEveryDocumentIsSetInTheDesktopsSansSerifUnlessItSaysOtherwise(t *testing.T) {
	d := prepareIn(t, darkTheme, `<body><p id="p">x</p><pre id="pre">x</pre><p id="own" style="font-family:serif">x</p>`)
	for id, want := range map[string]string{"p": "sans-serif", "pre": "monospace", "own": "serif"} {
		if got, _ := d.page.ResolvedValue(elementByID(t, d, id), "", "font-family"); got != want {
			t.Errorf("#%s is set in %q, want %q", id, got, want)
		}
	}
}

func TestADocumentIsInsetFromTheEdgeUnlessItSetsItsOwnMargin(t *testing.T) {
	for _, c := range []struct{ html, want string }{
		{`<body><p>x</p>`, strconv.Itoa(bodyMarginPx) + "px"},
		{`<body style="margin:0"><p>x</p>`, "0px"},
	} {
		d := prepareIn(t, darkTheme, c.html)
		body := elementByTag(t, d, "body")
		if got, _ := d.page.ResolvedValue(body, "", "margin-left"); got != c.want {
			t.Errorf("%s: the body's margin is %q, want %q", c.html, got, c.want)
		}
	}
}

func elementByTag(t *testing.T, d *Document, tag string) onerender.NodeID {
	t.Helper()
	return element(t, d, "<"+tag+">", func(tree *onerender.Tree, n onerender.NodeID) bool { return tree.Tag(n) == tag })
}

func elementByID(t *testing.T, d *Document, id string) onerender.NodeID {
	t.Helper()
	return element(t, d, "#"+id, func(tree *onerender.Tree, n onerender.NodeID) bool {
		v, ok := tree.Attr(n, "id")
		return ok && v == id
	})
}

// element is the first element of d's tree that is, depth first.
func element(t *testing.T, d *Document, what string, is func(*onerender.Tree, onerender.NodeID) bool) onerender.NodeID {
	t.Helper()
	tree := d.page.Tree()
	stack := []onerender.NodeID{tree.Root()}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if is(tree, n) {
			return n
		}
		for c := range tree.Children(n) {
			stack = append(stack, c)
		}
	}
	t.Fatalf("no element %s", what)
	return onerender.NoNode
}

func TestADocumentLaidOutAgainAtAnotherScaleKeepsTheThemesColours(t *testing.T) {
	for name, at := range map[string]Viewport{
		"another device scale": {Width: 200, DPR: 2},
		"another width":        {Width: 300, DPR: 1},
	} {
		t.Run(name, func(t *testing.T) {
			d := prepareIn(t, darkTheme, `<body style="margin:0">`+inkRule+linkRule)
			if err := d.Fit(at); err != nil {
				t.Fatal(err)
			}
			px := func(x, y int) color.RGBA { return pixel(t, d, int(float64(x)*at.DPR), int(float64(y)*at.DPR)) }
			ink, link, paper := px(50, 1), px(50, 15), px(50, 100)
			if ink != darkTheme.Ink.rgba() || link != darkTheme.Link.rgba() || paper != darkTheme.Paper.rgba() {
				t.Errorf("laid out again at %+v: ink %v, link %v, paper %v; want the theme's %v, %v, %v", at, ink, link, paper, darkTheme.Ink, darkTheme.Link, darkTheme.Paper)
			}
		})
	}
}

func TestADocumentZoomedOutKeepsTheThemesInk(t *testing.T) {
	d := prepareIn(t, darkTheme, `<body style="margin:0"><table width="900"><tr><td id="cell">x</td></tr></table>`)
	if d.laid == d.at {
		t.Fatal("the 900 px table was not zoomed out")
	}
	got, ok := d.page.ResolvedValue(elementByID(t, d, "cell"), "", "color")
	if want := fmt.Sprintf("rgb(%d, %d, %d)", darkTheme.Ink.R, darkTheme.Ink.G, darkTheme.Ink.B); !ok || got != want {
		t.Errorf("the zoomed-out cell's colour is %q, want the theme's ink %q", got, want)
	}
}
