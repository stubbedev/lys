package htmlview

import (
	"context"
	"fmt"
	"iter"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml"
	"github.com/stubbedev/lys/lib/third_party/onerender"
)

// laidSource is what a document is laid out from at any viewport: the
// parsed document as written, the desktop's look and the page options
// besides the viewport.
type laidSource struct {
	doc     *onehtml.Document
	look    Look
	options onerender.Options
}

// loaded is doc, the document or an edited one, on a page of its own, styled
// and not yet laid out.
func (s laidSource) loaded(doc *onehtml.Document, v Viewport) (*onerender.Page, error) {
	o := s.options
	o.Width, o.Height, o.DevicePixelRatio = v.Width, v.tileCSS(), v.DPR
	page := onerender.NewPage(o)
	if err := page.LoadDocument(doc, onehtml.WithUserStylesheet(s.look.style())); err != nil {
		return nil, fmt.Errorf("htmlview: loading the document at %+v: %w", v, err)
	}
	return page, nil
}

// layout is a document laid out on a page of its own, which the document's
// styles and shaped text stay on from one viewport to the next. at is the
// viewport it is shown at, laid the one it is laid out at, its DPR what the
// page is drawn at, and width and height how far the content reaches there.
type layout struct {
	source        laidSource
	page          *onerender.Page
	colours       *coloring
	at, laid      Viewport
	width, height float64
	photos        []photo
	spans         map[string]span
	// passes is how many times the page was laid out.
	passes int
}

// lay lays the document out at laid, its wide pictures fitted to that, unless
// it is: at another zoom the page is drawn at another size.
func (l *layout) lay(ctx context.Context, laid Viewport) error {
	refitted, err := l.fitPhotos(laid)
	if err != nil {
		return err
	}
	same := !refitted && laid.Width == l.laid.Width
	l.laid = laid
	if same {
		return nil
	}
	l.page.ReleaseLayout()
	l.page.Resize(laid.Width, l.at.tileCSS(), l.at.DPR)
	l.passes++
	if err := l.page.LayoutContext(ctx); err != nil {
		return fmt.Errorf("htmlview: laying the document out at %+v: %w", laid, err)
	}
	return nil
}

// media is the state of the page's rules in the viewport.
func (v Viewport) media(page *onerender.Page) string { return page.MediaState(v.Width, v.tileCSS()) }

// dress gives the document a page for at in colours that read on its paper:
// the page it has, unless that is made for another device pixel ratio, or was
// coloured under other rules than those that hold in at.
func (l *layout) dress(at Viewport) error {
	page, colours := l.page, l.colours
	var err error
	if page != nil && page.DevicePixelRatio() != at.DPR {
		if page, err = l.source.loaded(colours.doc, at); err != nil {
			return err
		}
	}
	if page == nil || at.media(page) != colours.media {
		if page, colours, err = l.source.coloured(at); err != nil {
			return err
		}
	}
	if page != l.page {
		l.page, l.colours, l.laid = page, colours, Viewport{}
	}
	return nil
}

// stretched are the elements quirks mode, and mail's height: 100%,
// stretch to the viewport: their own boxes say nothing of how tall the
// content is.
var stretched = []string{"html", "body"}

// trailing are the edges of the body that close the document below its
// content.
var trailing = []string{"padding-bottom", "margin-bottom"}

// placed is a fragment of the page and where it lies, in laid CSS px.
type placed struct {
	*onerender.Fragment
	x, y float64
}

// content is every fragment inside the body, less what a box that clips its
// overflow hides and what the elements of without hold, and the boxes that
// hold the content (stretched).
func (l *layout) content(without map[onerender.NodeID]bool) iter.Seq2[placed, bool] {
	return func(yield func(at placed, holds bool) bool) {
		tree := l.page.Tree()
		stack := []placed{{Fragment: l.page.Root()}}
		for len(stack) > 0 {
			n := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if without[n.Node] {
				continue
			}
			n.x, n.y = n.x+n.X, n.y+n.Y
			holds := n.Fragment == l.page.Root() || n.Kind == onerender.FragBox && slices.Contains(stretched, tree.Tag(n.Node))
			if !yield(n, holds) {
				return
			}
			if !holds && clips(n.Fragment) {
				continue
			}
			for _, c := range n.Children {
				stack = append(stack, placed{c, n.x, n.y})
			}
		}
	}
}

// extent is how far the content reaches, in laid CSS px: the furthest edges
// of any box inside the body; and the body.
type extent struct {
	left, right, bottom float64
	body                onerender.NodeID
}

// reach is the extent of the content, less what the elements of without hold.
func (l *layout) reach(without map[onerender.NodeID]bool) extent {
	tree := l.page.Tree()
	e := extent{body: onerender.NoNode}
	for f, holds := range l.content(without) {
		switch {
		case !holds:
			e.left, e.right, e.bottom = min(e.left, f.x), max(e.right, f.x+f.W), max(e.bottom, f.y+f.H)
		case tree.Tag(f.Node) == "body":
			e.body = f.Node
		}
	}
	return e
}

// clips reports whether f's box hides what overflows it sideways.
func clips(f *onerender.Fragment) bool {
	return f.Box != nil && f.Box.Style != nil && f.Box.Style.OverflowX != onerender.OverflowVisible
}

// measure finds how wide the content is, the viewport's width where it does
// not reach past that, and how tall: the lowest bottom of any box inside the
// body, and the body's own bottom padding and margin.
func (l *layout) measure() error {
	e := l.reach(nil)
	l.width, l.height = l.laid.Width, e.bottom
	if l.laid.overflown(e.right) {
		l.width = e.right
	}
	if e.body == onerender.NoNode {
		return nil
	}
	edges, err := l.lengths(e.body, trailing)
	l.height += edges
	return err
}

// lengths is the sum of the used px lengths of id's properties.
func (l *layout) lengths(id onerender.NodeID, properties []string) (float64, error) {
	sum := 0.0
	for _, p := range properties {
		v, ok := l.page.ResolvedValue(id, "", p)
		if !ok {
			return 0, fmt.Errorf("htmlview: the body has no %s", p)
		}
		px, err := strconv.ParseFloat(strings.TrimSuffix(v, "px"), 64)
		if err != nil {
			return 0, fmt.Errorf("htmlview: the body's %s %q is no px length: %w", p, v, err)
		}
		sum += px
	}
	return sum, nil
}
