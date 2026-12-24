package body

import (
	"slices"
	"strings"

	"golang.org/x/net/html"
)

// svgKept are the elements an SVG drawing keeps, in lower case: those that
// draw or say how, none that runs, moves, holds HTML or names a picture.
var svgKept = map[string]bool{
	"svg": true, "g": true, "defs": true, "symbol": true, "use": true, "switch": true, "a": true, "style": true,
	"path": true, "rect": true, "circle": true, "ellipse": true, "line": true, "polyline": true, "polygon": true,
	"text": true, "tspan": true, "textpath": true,
	"lineargradient": true, "radialgradient": true, "stop": true, "pattern": true, "marker": true,
	"clippath": true, "mask": true, "filter": true,
	"feblend": true, "fecolormatrix": true, "fecomponenttransfer": true, "fecomposite": true, "feconvolvematrix": true,
	"fediffuselighting": true, "fedisplacementmap": true, "fedistantlight": true, "fedropshadow": true, "feflood": true,
	"fefunca": true, "fefuncb": true, "fefuncg": true, "fefuncr": true, "fegaussianblur": true, "femerge": true,
	"femergenode": true, "femorphology": true, "feoffset": true, "fepointlight": true, "fespecularlighting": true,
	"fespotlight": true, "fetile": true, "feturbulence": true,
}

const xlink = "xlink"

// svg keeps of the drawing n what draws.
func (s *sanitizer) svg(n *html.Node) {
	s.svgAttrs(n)
	for c := n.FirstChild; c != nil; {
		next := c.NextSibling
		switch {
		case c.Type == html.TextNode:
		case c.Type != html.ElementNode || !svgKept[strings.ToLower(c.Data)] || !s.svgStyle(c):
			n.RemoveChild(c)
		default:
			s.svg(c)
		}
		c = next
	}
}

// svgAttrs takes from n its handlers, and its addresses but those of links
// and of the drawing itself.
func (s *sanitizer) svgAttrs(n *html.Node) {
	n.Attr = slices.DeleteFunc(n.Attr, func(a html.Attribute) bool {
		key := strings.ToLower(a.Key)
		switch {
		case key == "href" && (a.Namespace == "" || a.Namespace == xlink):
			return !hasPrefixFold(a.Val, []string{fragment}) && (n.Data != "a" || !hasPrefixFold(a.Val, linkSchemes))
		case a.Namespace != "", strings.HasPrefix(key, "on"), fetched[key]:
			return true
		}
		return false
	})
	for i, a := range n.Attr {
		if strings.EqualFold(a.Key, "style") {
			n.Attr[i].Val = s.css(a.Val)
		}
	}
}

// svgStyle cleans n where it is a style sheet, and reports false for one
// whose text would end it early when it is written as HTML.
func (s *sanitizer) svgStyle(n *html.Node) bool {
	if !strings.EqualFold(n.Data, "style") {
		return true
	}
	for c := range n.ChildNodes() {
		if c.Type != html.TextNode || strings.Contains(c.Data, "<") {
			return false
		}
		c.Data = s.css(c.Data)
	}
	return true
}
