package body

import (
	"fmt"
	"iter"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/stubbedev/lys/lib/htmlnode"
	"github.com/stubbedev/lys/lib/third_party/onehtml/css"
)

// forwardClass is on what a forward carries of the message it forwards: its
// styles, and the element around it. pageClass is on what stands in that for
// the body of its page.
const (
	forwardClass = "lys-forwarded"
	pageClass    = "lys-forwarded-page"
)

// Forward is a message as a forward carries it: its page as its sender laid it
// out, in one element its styles do not reach out of. No script goes along, no
// address that runs one and no picture that is there to be fetched and not
// seen.
type Forward struct {
	styles, part string
	// Text is what the message reads.
	Text string
	// Pictures are the Content-IDs of the pictures of the message it shows.
	Pictures []string
}

// NewForward is the message whose page is page, its Body's HTML, to forward.
func NewForward(page string) (Forward, error) {
	root, body, err := parsePage([]byte(page))
	if err != nil {
		return Forward{}, fmt.Errorf("the page to forward: %w", err)
	}
	s := forwarding()
	if base, ok := baseOf(root); ok {
		s.located.rebase(base)
	}
	withoutTrackers(root)
	s.clean(root)
	styles, err := scopedStyles(root)
	if err != nil {
		return Forward{}, fmt.Errorf("the styles to forward: %w", err)
	}
	around := element(atom.Div, html.Attribute{Key: "class", Val: forwardClass})
	around.AppendChild(standingFor(body))
	return forwardOf(styles, around)
}

// forwarding is a sanitizer of HTML that is sent on: its pictures stay where
// they are.
func forwarding() *sanitizer {
	return &sanitizer{
		located: locationsOf(&walker{}),
		cids:    map[string]bool{},
		remote: func(u string) (string, bool) {
			_, err := RemoteURL(u)
			return u, err == nil
		},
		carried: func(cid string) string { return ContentURL(url.PathEscape(cid)) },
	}
}

func forwardOf(styles string, around *html.Node) (Forward, error) {
	part, err := rendered(around)
	if err != nil {
		return Forward{}, err
	}
	text, err := htmlText(part, toRead, MaxText)
	if err != nil {
		return Forward{}, err
	}
	return Forward{styles: styles, part: string(part), Text: text, Pictures: picturesOf(styles, around)}, nil
}

// picturesOf are the Content-IDs of the pictures that styles and root, made
// safe already, show.
func picturesOf(styles string, root *html.Node) []string {
	s := forwarding()
	s.css(styles)
	for n := range root.Descendants() {
		if n.Type == html.ElementNode {
			s.attrs(n)
		}
	}
	return slices.Sorted(maps.Keys(s.cids))
}

// Display is the message safe to show, pictures those it shows by their
// Content-IDs, and the addresses of its remote ones, as Display.Remote lists
// them.
func (f Forward) Display(pictures map[string][]byte) (Markup, []string, error) {
	page, err := f.Below("")
	if err != nil {
		return Markup{}, nil, err
	}
	s, err := sanitize([]byte(page), locationsOf(&walker{}), "")
	if err != nil {
		return Markup{}, nil, err
	}
	out := Markup{HTML: s.markup, Pictures: make(map[string][]byte, len(pictures))}
	for cid, data := range pictures {
		out.Pictures[ContentURL(cid)] = data
	}
	return out, s.remote, nil
}

// Below is the page written with the message below what it holds.
func (f Forward) Below(written string) (string, error) {
	page, body, err := parsePage([]byte(written))
	if err != nil {
		return "", fmt.Errorf("the text above the message: %w", err)
	}
	part, err := html.ParseFragment(strings.NewReader(f.part), body)
	if err != nil {
		return "", fmt.Errorf("the message to forward: %w", err)
	}
	for _, n := range part {
		body.AppendChild(n)
	}
	if f.styles != "" {
		style := element(atom.Style, html.Attribute{Key: "class", Val: forwardClass})
		style.AppendChild(&html.Node{Type: html.TextNode, Data: f.styles})
		body.PrevSibling.AppendChild(style)
	}
	out, err := rendered(page)
	return string(out), err
}

// CutForward is page, one Below made, as it was written, and the message it
// carries, false for a page that carries none.
func CutForward(page string) (written string, f Forward, ok bool, err error) {
	root, body, err := parsePage([]byte(page))
	if err != nil {
		return "", Forward{}, false, err
	}
	around := body.LastChild
	for around != nil && around.Type != html.ElementNode {
		around = around.PrevSibling
	}
	if around == nil || !classed(around, forwardClass) {
		return page, Forward{}, false, nil
	}
	body.RemoveChild(around)
	var styles strings.Builder
	for _, n := range slices.Collect(root.Descendants()) {
		if n.DataAtom == atom.Style && classed(n, forwardClass) {
			styles.WriteString(textIn(n))
			n.Parent.RemoveChild(n)
		}
	}
	if f, err = forwardOf(styles.String(), around); err != nil {
		return "", Forward{}, false, err
	}
	rest, err := rendered(root)
	return string(rest), f, true, err
}

func classed(n *html.Node, class string) bool {
	return slices.Contains(strings.Fields(htmlnode.Attribute(n, "class")), class)
}

func textIn(n *html.Node) string {
	var b strings.Builder
	for c := range n.ChildNodes() {
		if c.Type == html.TextNode {
			b.WriteString(c.Data)
		}
	}
	return b.String()
}

// coloured are the attributes that colour a page, by the property of a style
// that does.
var coloured = []struct{ attribute, property string }{{"bgcolor", "background-color"}, {"text", "color"}}

// standingFor is the element that stands for body, with all it holds.
func standingFor(body *html.Node) *html.Node {
	page := element(atom.Div, html.Attribute{Key: "class", Val: strings.TrimSpace(pageClass + " " + htmlnode.Attribute(body, "class"))})
	var style strings.Builder
	for _, c := range coloured {
		if v := htmlnode.Attribute(body, c.attribute); css.ValidDeclaration(c.property, v) {
			style.WriteString(c.property + ":" + v + ";")
		}
	}
	style.WriteString(htmlnode.Attribute(body, "style"))
	if style.Len() > 0 {
		page.Attr = append(page.Attr, html.Attribute{Key: "style", Val: style.String()})
	}
	for _, key := range []string{"id", "dir", "lang"} {
		v := htmlnode.Attribute(body, key)
		if v == "" && key != "id" {
			v = htmlnode.Attribute(body.Parent, key)
		}
		if v != "" {
			page.Attr = append(page.Attr, html.Attribute{Key: key, Val: v})
		}
	}
	for c := body.FirstChild; c != nil; c = body.FirstChild {
		body.RemoveChild(c)
		page.AppendChild(c)
	}
	return page
}

// withoutTrackers takes the remote pictures nobody sees out of root.
func withoutTrackers(root *html.Node) {
	for _, n := range slices.Collect(root.Descendants()) {
		if n.DataAtom != atom.Img {
			continue
		}
		if _, remote := remoteURL(strings.TrimSpace(htmlnode.Attribute(n, "src"))); remote && (htmlnode.Hides(n) || speck(n)) {
			n.Parent.RemoveChild(n)
		}
	}
}

// speck reports a picture said to be at most a pixel wide and high.
func speck(img *html.Node) bool {
	said := map[string]string{"width": htmlnode.Attribute(img, "width"), "height": htmlnode.Attribute(img, "height")}
	if tree, err := css.ParseDeclarations(htmlnode.Attribute(img, "style")); err == nil {
		for n := range tree.Nodes() {
			if key := strings.ToLower(n.Name()); said[key] != "" || key == "width" || key == "height" {
				said[key] = n.ValueText()
			}
		}
	}
	within := func(v string) bool {
		px, err := strconv.ParseFloat(strings.TrimSuffix(strings.ToLower(strings.TrimSpace(v)), "px"), 64)
		return err == nil && px <= 1
	}
	return within(said["width"]) && within(said["height"])
}

// scopedStyles takes the styles out of root, and is them for what lies in a
// forwarded part alone.
func scopedStyles(root *html.Node) (string, error) {
	var b strings.Builder
	for _, n := range slices.Collect(root.Descendants()) {
		if n.DataAtom != atom.Style || n.Namespace != "" {
			continue
		}
		tree, err := css.ParseStylesheet(textIn(n))
		if err != nil {
			return "", err
		}
		n.Parent.RemoveChild(n)
		media := htmlnode.Attribute(n, "media")
		if media != "" {
			b.WriteString("@media " + media + "{")
		}
		scope(&b, tree.Nodes())
		if media != "" {
			b.WriteString("}")
		}
	}
	return b.String(), nil
}

// scope writes rules for a forwarded part alone. What reaches the whole page
// whatever it is scoped to, a font's name and another sheet, is left out.
func scope(b *strings.Builder, rules iter.Seq[css.Node]) {
	for n := range rules {
		switch n.AtRuleKind() {
		case css.AtMedia, css.AtSupports, css.AtContainer, css.AtLayer:
			if !n.HasBlock() {
				continue
			}
			b.WriteString("@" + n.Name() + " " + n.Prelude().Trim().String() + "{")
			scope(b, n.Children())
			b.WriteString("}\n")
		case css.AtKeyframes:
			b.WriteString(n.Raw() + "\n")
		case "":
			if n.Kind() != css.NodeQualifiedRule {
				continue
			}
			for i, selector := range n.Prelude().Split() {
				if i > 0 {
					b.WriteString(",")
				}
				b.WriteString(scopedSelector(slices.Collect(selector.Trim().All())))
			}
			b.WriteString("{" + n.Block().String() + "}\n")
		}
	}
}

// scopedSelector is selector for what lies in a forwarded part, where what
// stands for the page's body is meant by body, by html and by :root.
func scopedSelector(selector []css.ComponentValue) string {
	page := false
	for {
		n := namesPage(selector)
		if n == 0 {
			break
		}
		page, selector = true, selector[n:]
		inner := slices.IndexFunc(selector, combines)
		if inner < 0 {
			break
		}
		below := selector[inner:]
		for len(below) > 0 && combines(below[0]) {
			below = below[1:]
		}
		if namesPage(below) == 0 {
			break
		}
		selector = below
	}
	var b strings.Builder
	b.WriteString("." + forwardClass)
	if page {
		b.WriteString(">." + pageClass)
	} else {
		b.WriteString(" ")
	}
	for _, v := range selector {
		b.WriteString(v.String())
	}
	return b.String()
}

func combines(v css.ComponentValue) bool {
	return v.Token().Kind == css.TokenWhitespace || v.String() == ">"
}

// namesPage is how many values at the start of selector name the page.
func namesPage(selector []css.ComponentValue) int {
	said := func(i int, names ...string) bool {
		return i < len(selector) && slices.ContainsFunc(names, func(name string) bool { return strings.EqualFold(selector[i].String(), name) })
	}
	switch {
	case said(0, "html", "body"):
		return 1
	case said(0, ":") && said(1, "root"):
		return 2
	}
	return 0
}
