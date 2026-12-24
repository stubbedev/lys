package body

import (
	"bytes"
	"iter"
	"net/url"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/stubbedev/lys/lib/mediatype"
)

// block is one piece of what a message shows, in the order it shows them:
// text or HTML in UTF-8, or a picture, which part and cid name, and location
// where its part has one.
type block struct {
	media    string
	data     []byte
	part     string
	cid      string
	location string
}

// content is what a part shows: rich in the best version its sender gives,
// and plain in the one for a reader of text, which holds no picture. The two
// differ below a multipart/alternative alone.
type content struct{ rich, plain []block }

func both(b block) content { return content{rich: []block{b}, plain: []block{b}} }

func (c content) then(next content) content {
	return content{rich: append(c.rich, next.rich...), plain: append(c.plain, next.plain...)}
}

func (b block) visible() bool {
	switch b.media {
	case mediatype.Text:
		return hasInk(b.data)
	case mediatype.HTML:
		return htmlVisible(b.data)
	}
	return true
}

func (b block) isHTML() bool    { return b.media == mediatype.HTML }
func (b block) isPicture() bool { return !b.isHTML() && b.media != mediatype.Text }

// hasInk reports text that shows: a character that is neither white space
// nor one that only acts on its neighbours.
func hasInk(text []byte) bool {
	return bytes.ContainsFunc(text, func(r rune) bool { return !unicode.IsSpace(r) && !unicode.In(r, unicode.Cc, unicode.Cf) })
}

// shownBlocks is blocks without those that show nothing, or all of them
// where none shows.
func shownBlocks(blocks []block) []block {
	if !slices.ContainsFunc(blocks, block.visible) {
		return blocks
	}
	return slices.DeleteFunc(slices.Clone(blocks), func(b block) bool { return !b.visible() })
}

// version is what a multipart/alternative of versions shows (RFC 2046
// section 5.1.4): the last with HTML in it, or the last without, of those
// that show anything; and as plain the first that is text alone.
func version(versions []content) content {
	var out content
	html := false
	for _, v := range versions {
		if !slices.ContainsFunc(v.rich, block.visible) {
			continue
		}
		if has := slices.ContainsFunc(v.rich, func(b block) bool { return b.isHTML() && b.visible() }); has || !html {
			out, html = v, has
		}
	}
	for _, v := range versions {
		if slices.ContainsFunc(v.plain, block.visible) && !slices.ContainsFunc(v.plain, block.isHTML) {
			out.plain = v.plain
			break
		}
	}
	return out
}

// textOf is blocks as text of up to limit bytes, each block on lines of its
// own.
func textOf(blocks []block, limit int) string {
	var b strings.Builder
	for _, bl := range blocks {
		if b.Len() >= limit {
			break
		}
		if b.Len() > 0 && !strings.HasSuffix(b.String(), "\n") {
			b.WriteByte('\n')
		}
		switch {
		case bl.isHTML():
			b.WriteString(htmlText(bl.data, limit))
		case !bl.isPicture():
			b.Write(bl.data)
		}
	}
	return string(clip([]byte(b.String()), limit))
}

// hidden are the elements whose text no page shows.
var hidden = map[atom.Atom]bool{atom.Script: true, atom.Style: true, atom.Title: true, atom.Noscript: true, atom.Template: true}

// shownToken is a token of HTML outside the hidden elements: an element that
// starts, or text.
type shownToken struct {
	start atom.Atom
	text  []byte
}

func shownTokens(doc []byte) iter.Seq[shownToken] {
	return func(yield func(shownToken) bool) {
		z := html.NewTokenizer(bytes.NewReader(doc))
		var within atom.Atom
		for {
			kind := z.Next()
			switch kind {
			case html.ErrorToken:
				return
			case html.StartTagToken, html.SelfClosingTagToken:
				name, _ := z.TagName()
				tag := atom.Lookup(name)
				if within == 0 && hidden[tag] && kind == html.StartTagToken {
					within = tag
				}
				if within == 0 && !yield(shownToken{start: tag}) {
					return
				}
			case html.EndTagToken:
				if name, _ := z.TagName(); within != 0 && atom.Lookup(name) == within {
					within = 0
				}
			case html.TextToken:
				if within == 0 && !yield(shownToken{text: z.Text()}) {
					return
				}
			}
		}
	}
}

// htmlVisible reports HTML with text or a picture in it.
func htmlVisible(doc []byte) bool {
	for t := range shownTokens(doc) {
		if t.start == atom.Img || hasInk(t.text) {
			return true
		}
	}
	return false
}

func htmlText(doc []byte, limit int) string {
	var b strings.Builder
	for t := range shownTokens(doc) {
		switch t.start {
		case atom.Br, atom.P, atom.Div, atom.Tr, atom.Li:
			b.WriteByte('\n')
		}
		if t.text != nil {
			b.Write(t.text)
			b.WriteByte(' ')
		}
		if b.Len() >= limit {
			break
		}
	}
	return string(clip([]byte(b.String()), limit))
}

// textStyle sets plain text as its sender broke it, a long word broken too.
const textStyle = "font:inherit;white-space:pre-wrap;overflow-wrap:anywhere"

// emptyPage is the page plain text is shown on. It colours nothing, so the
// look it is shown in does.
const emptyPage = `<!DOCTYPE html><html><body style="margin:0;padding:1em"></body></html>`

// TextPage is the page of a plain text message.
func TextPage(text []byte) ([]byte, error) {
	page, body, err := parsePage([]byte(emptyPage))
	if err != nil {
		return nil, err
	}
	body.AppendChild(textNode(text, "margin:0"))
	return rendered(page)
}

// textNode is text less its control characters, which a page would show as
// boxes; a form feed and a lone carriage return break the line.
func textNode(text []byte, margin string) *html.Node {
	clean := strings.Map(func(r rune) rune {
		switch {
		case r == '\t' || r == '\n':
			return r
		case r == '\r' || r == '\f':
			return '\n'
		case unicode.IsControl(r):
			return -1
		}
		return r
	}, strings.ReplaceAll(string(text), "\r\n", "\n"))
	n := element(atom.Pre, html.Attribute{Key: "style", Val: margin + ";" + textStyle})
	n.AppendChild(&html.Node{Type: html.TextNode, Data: clean})
	return n
}

func pictureNode(cid string) *html.Node {
	return element(atom.Img, html.Attribute{Key: "src", Val: ContentURL(url.PathEscape(cid))}, html.Attribute{Key: "style", Val: "display:block;max-width:100%"})
}

func element(tag atom.Atom, attrs ...html.Attribute) *html.Node {
	return &html.Node{Type: html.ElementNode, DataAtom: tag, Data: tag.String(), Attr: attrs}
}

// parseHTML is doc's tree, that of a page whose scripts do not run.
func parseHTML(doc []byte) (*html.Node, error) {
	return html.ParseWithOptions(bytes.NewReader(doc), html.ParseOptionEnableScripting(false))
}

// parsePage is doc's tree and its body, one put there for a page of frames.
func parsePage(doc []byte) (page, body *html.Node, err error) {
	page, err = parseHTML(doc)
	if err != nil {
		return nil, nil, err
	}
	for n := range page.Descendants() {
		if n.DataAtom == atom.Body {
			return page, n, nil
		}
	}
	body = element(atom.Body)
	page.LastChild.AppendChild(body)
	return page, body, nil
}

func rendered(page *html.Node) ([]byte, error) {
	var b bytes.Buffer
	if err := html.Render(&b, page); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// document is blocks as one page of HTML: the first HTML among them, or an
// empty page, with the others before and after what it holds.
func document(blocks []block) ([]byte, error) {
	if len(blocks) == 1 && blocks[0].isHTML() {
		return blocks[0].data, nil
	}
	base := slices.IndexFunc(blocks, block.isHTML)
	doc := []byte(emptyPage)
	if base >= 0 {
		doc = blocks[base].data
	}
	page, body, err := parsePage(doc)
	if err != nil {
		return nil, err
	}
	first := body.FirstChild
	for i, b := range blocks {
		if i == base {
			first = nil
			continue
		}
		n, err := blockNode(b)
		if err != nil {
			return nil, err
		}
		body.InsertBefore(n, first)
	}
	return rendered(page)
}

func blockNode(b block) (*html.Node, error) {
	switch {
	case b.isPicture():
		return pictureNode(b.cid), nil
	case !b.isHTML():
		return textNode(b.data, "margin:1em 0"), nil
	}
	page, body, err := parsePage(b.data)
	if err != nil {
		return nil, err
	}
	div := element(atom.Div)
	var styles []*html.Node
	for n := range page.Descendants() {
		if n.DataAtom == atom.Style && n.Parent.DataAtom == atom.Head {
			styles = append(styles, n)
		}
	}
	for _, n := range styles {
		n.Parent.RemoveChild(n)
		div.AppendChild(n)
	}
	for n := body.FirstChild; n != nil; n = body.FirstChild {
		body.RemoveChild(n)
		div.AppendChild(n)
	}
	return div, nil
}

// withoutNamed is blocks less the pictures an HTML block of them shows
// where it names them.
func withoutNamed(blocks []block) []block {
	named := func(p block) bool {
		return p.isPicture() && slices.ContainsFunc(blocks, func(b block) bool {
			names := func(address string) bool { return bytes.Contains(b.data, []byte(address)) }
			return b.isHTML() && (names(ContentURL(p.cid)) || names(ContentURL(url.PathEscape(p.cid))) || p.location != "" && names(p.location))
		})
	}
	return slices.DeleteFunc(slices.Clone(blocks), named)
}
