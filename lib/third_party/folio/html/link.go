package html

import (
	"strings"

	"github.com/stubbedev/lys/lib/third_party/folio/raster"
	xhtml "golang.org/x/net/html"
)

// Link is a link on a page: the area it covers, and where following it goes.
type Link struct {
	// Rect is the area the link covers, in page space at 72 dots per inch.
	Rect raster.Rect
	// URI is where a link out of the document points, and "" for one inside.
	URI string
	// Path is the part a link inside the document leads to, Fragment the anchor.
	Path, Fragment string
}

// hrefOf is the address an anchor element carries, and "" for anything else.
func hrefOf(n *xhtml.Node) string {
	if n == nil || n.Type != xhtml.ElementNode || n.Data != "a" {
		return ""
	}
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, "href") && a.Val != "" {
			return a.Val
		}
	}
	return ""
}

// enclosingHref is the address of the anchor n lies in, "" for none.
func enclosingHref(n *xhtml.Node) string {
	for ; n != nil; n = n.Parent {
		if href := hrefOf(n); href != "" {
			return href
		}
	}
	return ""
}

// Links returns the links on the page, one for every run of text an anchor
// covers and every picture laid out as a block in one, in the order they
// are laid out.
func (p *Page) Links() []Link {
	if p.part == nil {
		return nil
	}
	root := p.doc.rootOf(p.part)
	if root == nil {
		return nil
	}
	o := p.options()
	out := boxLinks(nil, p, root, p.pageMatrix(o), p.top, p.bottom)
	if rm := p.doc.running[p.part.path]; rm != nil {
		for _, pl := range rm.placed(p, o) {
			out = boxLinks(out, p, pl.root, pl.at, 0, pl.root.h+1)
		}
	}
	return out
}

// boxLinks appends to out the links of the box tree root between top
// and bottom of its column, m mapping the column onto the page.
func boxLinks(out []Link, p *Page, root *box, m raster.Matrix, top, bottom float32) []Link {
	var walk func(b *box)
	walk = func(b *box) {
		if b.kind == imageBox && b.w > 0 && b.h > 0 && b.y < bottom && b.y+b.h > top {
			if href := enclosingHref(b.node); href != "" {
				out = appendLink(out, p, href, m.ApplyRect(raster.Rect{X0: b.x, Y0: b.y, X1: b.x + b.w, Y1: b.y + b.h}))
			}
		}
		for i := range b.lines {
			ln := &b.lines[i]
			if ln.y >= bottom || ln.y+ln.h <= top {
				continue
			}
			for j := range ln.frags {
				f := &ln.frags[j]
				if f.link == "" || f.w <= 0 {
					continue
				}
				r := m.ApplyRect(raster.Rect{X0: f.x, Y0: ln.y, X1: f.x + f.w, Y1: ln.y + ln.h})
				out = appendLink(out, p, f.link, r)
			}
		}
		for _, k := range b.kids {
			walk(k)
		}
	}
	walk(root)
	return out
}

// appendLink adds one run to the link before it when the two are the same
// anchor side by side on a line.
func appendLink(out []Link, p *Page, href string, r raster.Rect) []Link {
	l := Link{Rect: r}
	if isExternal(href) {
		l.URI = href
	} else {
		l.Path, l.Fragment = splitFragment(Resolve(p.Path(), href))
		if l.Fragment == "" {
			_, l.Fragment = splitFragment(href)
		}
	}
	if n := len(out); n > 0 {
		if v := &out[n-1]; v.URI == l.URI && v.Path == l.Path && v.Fragment == l.Fragment &&
			near(v.Rect.Y0, r.Y0) && near(v.Rect.Y1, r.Y1) {
			v.Rect.X0 = min(v.Rect.X0, r.X0)
			v.Rect.X1 = max(v.Rect.X1, r.X1)
			return out
		}
	}
	return append(out, l)
}

func near(a, b float32) bool { return a-b < 0.01 && b-a < 0.01 }

// isExternal reports an address that leaves the document.
func isExternal(href string) bool {
	if i := strings.Index(href, "://"); i > 0 {
		return true
	}
	switch {
	case strings.HasPrefix(href, "mailto:"), strings.HasPrefix(href, "tel:"),
		strings.HasPrefix(href, "data:"):
		return true
	}
	return false
}
