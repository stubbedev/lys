package html

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// The parts an OpenDocument text is served as.
const (
	odtBody  = "document.xhtml"
	odtSheet = "document.css"
)

// odfStyle is a style of an OpenDocument: its family, the style it is
// based on, its properties' elements, and the list style and master
// page it names.
type odfStyle struct {
	family, parent   string
	props            []*xnode
	list, masterPage string
}

// odfStyles are an OpenDocument's styles: by family and name, the
// default ones by family, the CSS of those made CSS, its list styles,
// its fonts' families by font name, and its page layouts.
type odfStyles struct {
	styles      map[string]*odfStyle
	defs        map[string]*odfStyle
	css         map[string]string
	lists       map[string]*xnode
	fonts       map[string]string
	pageLayouts []*xnode
}

// readODFStyles reads the styles, automatic styles and font faces of
// an OpenDocument's styles and content elements.
func readODFStyles(roots ...*xnode) *odfStyles {
	c := &odfStyles{styles: map[string]*odfStyle{}, defs: map[string]*odfStyle{}, css: map[string]string{}, lists: map[string]*xnode{},
		fonts: map[string]string{}}
	for _, root := range roots {
		for _, k := range root.child("font-face-decls").all("font-face") {
			if fam := strings.Trim(k.at("font-family"), `'"`); fam != "" {
				c.fonts[k.at("name")] = fam
			}
		}
		for _, sect := range []string{"styles", "automatic-styles"} {
			c.readStyles(root.child(sect))
		}
	}
	return c
}

// odfParts are a packaged OpenDocument's styles, content and meta
// elements, missing styles and meta parts empty.
func odfParts(o *ooxml) (styles, content, meta *xnode, err error) {
	part := func(name string) (*xnode, error) {
		b, err := o.read(name)
		if err != nil {
			return nil, err
		}
		return parseMixed(b)
	}
	if content, err = part("content.xml"); err != nil {
		return nil, nil, nil, fmt.Errorf("%w: reading content.xml: %w", ErrInvalid, err)
	}
	if styles, err = part("styles.xml"); err != nil {
		styles = &xnode{}
	}
	if meta, err = part("meta.xml"); err != nil {
		meta = &xnode{}
	}
	return styles, content, meta, nil
}

// odfMeta is the title, author and description of a meta element.
func odfMeta(m *xnode) Metadata {
	var out Metadata
	for _, k := range m.children() {
		v := strings.TrimSpace(k.content())
		switch k.name {
		case "title":
			out.Title = v
		case "creator", "initial-creator":
			if out.Author == "" || k.name == "creator" {
				out.Author = v
			}
		case "description":
			out.Description = v
		}
	}
	return out
}

// odt is an OpenDocument text being read into the markup of a document.
type odt struct {
	*odfStyles
	o       *ooxml
	body    *strings.Builder
	media   map[string]docPicture
	running bool
	inNote  bool
	notes   []footnote
	ends    []string
	noteN   int
	// counters are each list style's numbers by level, levels the
	// nesting of the lists being written, as list style and level.
	counters map[string][]int
	levels   []odfLevel
	meta     Metadata
}

// odfLevel is a list being written: its list style and its level.
type odfLevel struct {
	style string
	level int
}

// isFlatODF reports the head of a flat OpenDocument file (office:document).
func isFlatODF(b []byte) bool {
	s := string(b)
	return strings.Contains(s, "<office:document ") && strings.Contains(s, "urn:oasis:names:tc:opendocument:xmlns:office:1.0")
}

// openODT reads an OpenDocument text from its package: its styles, its
// body, its master page's page and running matter, and its metadata.
func openODT(o *ooxml) (*Document, error) {
	styles, content, meta, err := odfParts(o)
	if err != nil {
		return nil, err
	}
	return readODT(o, styles, content, meta)
}

// openFlatODF reads a flat OpenDocument (.fodt, .fods, .fodp, .fodg),
// its one document element holding its styles, content and metadata, its
// pictures as base64: a text, a spreadsheet, a presentation or a
// drawing, as its body says.
func openFlatODF(b []byte) (*Document, error) {
	root, err := parseMixed(b)
	if err != nil {
		return nil, err
	}
	if root.name != "document" {
		return nil, fmt.Errorf("%w: the flat document's root is %s", ErrInvalid, root.name)
	}
	o := &ooxml{mem: map[string][]byte{}}
	switch body := root.child("body"); {
	case body.child("spreadsheet") != nil:
		return readODS(o, root, root, root)
	case body.child("presentation") != nil, body.child("drawing") != nil:
		return readODP(o, root, root, root)
	}
	return readODT(o, root, root, root)
}

// readODT reads an OpenDocument text from its styles, content and meta
// elements (the one document element of a flat file).
func readODT(o *ooxml, styles, content, meta *xnode) (*Document, error) {
	body := content.child("body").child("text")
	if body == nil {
		return nil, fmt.Errorf("%w: the document has no text body", ErrInvalid)
	}
	c := &odt{odfStyles: readODFStyles(styles, content), o: o, body: &strings.Builder{}, media: map[string]docPicture{}, counters: map[string][]int{}}
	c.meta = odfMeta(meta.child("meta"))
	page, matter := c.masterPage(styles.child("master-styles"), body)
	c.block(body, 0)
	if len(c.ends) > 0 {
		c.body.WriteString(`<div class="notes">` + strings.Join(c.ends, "") + `</div>`)
	}
	markup := []byte(c.head() + c.body.String() + "</body></html>")
	sheet := []byte("body{margin:0;-lys-tab-interval:48px 0px;font-size:16px}\np,h1,h2,h3,h4,h5,h6{margin:0;font-size:1em;font-weight:normal}\n" +
		"table{border-collapse:collapse}\ntd{vertical-align:top}\n" + textBoxSheet + noteSheet + c.defaultCSS())
	d := &Document{kind: KindODT, natural: page, meta: c.meta}
	if matter != nil {
		matter.footnotes = c.notes
		d.running = map[string]*runningMatter{odtBody: matter}
	} else if len(c.notes) > 0 {
		d.running = map[string]*runningMatter{odtBody: {path: odtBody, header: map[string]runningPart{}, footer: map[string]runningPart{}, footnotes: c.notes}}
	}
	d.read = func(p string) ([]byte, error) {
		switch p {
		case odtBody:
			return markup, nil
		case odtSheet:
			return sheet, nil
		}
		if m, ok := c.media[p]; ok {
			return m.data, nil
		}
		return nil, fmt.Errorf("%w: %s", ErrNotFound, p)
	}
	d.spine = []Item{{Path: odtBody, Type: "application/xhtml+xml", Linear: true}}
	d.manifest = []Item{d.spine[0], {Path: odtSheet, Type: "text/css"}}
	for _, name := range slices.Sorted(maps.Keys(c.media)) {
		d.manifest = append(d.manifest, Item{Path: name, Type: c.media[name].kind})
	}
	return d, nil
}

// head is the markup a part of the document opens with.
func (c *odt) head() string {
	return `<?xml version="1.0" encoding="utf-8"?>` + "\n" + `<html xmlns="http://www.w3.org/1999/xhtml"><head>` +
		`<link rel="stylesheet" type="text/css" href="` + odtSheet + `"/><title>` + esc(c.meta.Title) + `</title></head><body>`
}

// readStyles reads a styles element: its styles by family and name, its
// default styles by family, and its list styles.
func (c *odfStyles) readStyles(n *xnode) {
	for _, k := range n.children() {
		switch k.name {
		case "style":
			s := &odfStyle{family: k.at("family"), parent: k.at("parent-style-name"), list: k.at("list-style-name"), masterPage: k.at("master-page-name")}
			for _, p := range k.children() {
				if strings.HasSuffix(p.name, "-properties") {
					s.props = append(s.props, p)
				}
			}
			c.styles[s.family+":"+k.at("name")] = s
		case "default-style":
			s := &odfStyle{family: k.at("family")}
			for _, p := range k.children() {
				if strings.HasSuffix(p.name, "-properties") {
					s.props = append(s.props, p)
				}
			}
			c.defs[s.family] = s
		case "list-style":
			c.lists[k.at("name")] = k
		case "page-layout":
			c.pageLayouts = append(c.pageLayouts, k)
		}
	}
}

// defaultCSS is the stylesheet rules of the default paragraph style.
func (c *odfStyles) defaultCSS() string {
	if s := c.defs["paragraph"]; s != nil {
		if css := c.propsCSS(s.props); css != "" {
			return "body{" + css + "}\n"
		}
	}
	return ""
}

// styleCSS is the CSS of a style of family, with that of the styles it
// is based on before its own, which win.
func (c *odfStyles) styleCSS(family, name string) string {
	key := family + ":" + name
	if css, ok := c.css[key]; ok {
		return css
	}
	css := c.propsCSS(c.chain(family, name))
	c.css[key] = css
	return css
}

// chain is the properties' elements of a style of family and the styles
// it is based on, the furthest first, so a nearer one's win.
func (c *odfStyles) chain(family, name string) []*xnode {
	var styles []*odfStyle
	for at, depth := c.styles[family+":"+name], 0; at != nil && depth < ooxmlMaxDepth; at, depth = c.styles[family+":"+at.parent], depth+1 {
		styles = append(styles, at)
		if at.parent == "" {
			break
		}
	}
	var out []*xnode
	for _, st := range slices.Backward(styles) {
		out = append(out, st.props...)
	}
	return out
}

// styleOf is a style of family by name, or the one it is based on that
// sets what pick finds.
func (c *odfStyles) styleOf(family, name string, pick func(*odfStyle) string) string {
	for at, depth := c.styles[family+":"+name], 0; at != nil && depth < ooxmlMaxDepth; at, depth = c.styles[family+":"+at.parent], depth+1 {
		if v := pick(at); v != "" {
			return v
		}
	}
	return ""
}

// odfBoxProps are the XSL-FO properties CSS reads as they are.
var odfBoxProps = []string{"border", "border-top", "border-bottom", "border-left", "border-right", "padding", "padding-top", "padding-bottom",
	"padding-left", "padding-right", "margin", "margin-top", "margin-bottom", "margin-left", "margin-right", "text-indent", "line-height",
	"font-size", "font-weight", "font-style", "color", "font-variant", "text-transform", "letter-spacing", "width", "height"}

// propsCSS is the CSS of properties' elements: those XSL-FO and CSS
// share, as they are, and those of ODF's own made CSS.
func (c *odfStyles) propsCSS(props []*xnode) string {
	var css []string
	for _, p := range props {
		for _, a := range p.attr {
			v := strings.TrimSpace(a.Value)
			name := a.Name.Local
			switch {
			case a.Name.Space == "urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0" && slices.Contains(odfBoxProps, name):
				if v != "" && v != "none" || strings.HasPrefix(name, "border") {
					css = append(css, name+":"+v)
				}
			case name == "background-color" && v != "transparent":
				css = append(css, "background-color:"+v)
			case name == "text-align":
				css = append(css, "text-align:"+map[string]string{"start": "left", "end": "right", "left": "left", "right": "right", "center": "center", "justify": "justify"}[v])
			case name == "font-name":
				if fam, ok := c.fonts[v]; ok {
					css = append(css, "font-family:"+cssFamily(fam))
				}
			case name == "font-family" && a.Name.Space != "urn:oasis:names:tc:opendocument:xmlns:style:1.0":
				css = append(css, "font-family:"+cssFamily(strings.Trim(v, `'"`)))
			case name == "text-underline-style":
				if v != "none" {
					css = append(css, "text-decoration:underline")
				}
			case name == "text-line-through-style":
				if v != "none" {
					css = append(css, "text-decoration:line-through")
				}
			case name == "text-position":
				switch f := strings.Fields(v); {
				case len(f) == 0 || f[0] == "0%":
				case f[0] == "sub" || strings.HasPrefix(f[0], "-"):
					css = append(css, "vertical-align:sub;font-size:smaller")
				default:
					css = append(css, "vertical-align:super;font-size:smaller")
				}
			case name == "vertical-align" && p.name == "table-cell-properties":
				css = append(css, "vertical-align:"+map[string]string{"top": "top", "middle": "middle", "bottom": "bottom", "automatic": "top"}[v])
			case name == "column-width" || name == "width" && p.name == "table-properties":
				css = append(css, "width:"+v)
			case name == "break-before" && v == "page":
				css = append(css, "page-break-before:always")
			case name == "break-after" && v == "page":
				css = append(css, "page-break-after:always")
			}
		}
	}
	return strings.Join(css, ";")
}

// masterPage reads the master page the body's first paragraph names, or
// the default one: its page layout's size and margins, and its headers
// and footers as running matter, nil for none.
func (c *odt) masterPage(masters *xnode, body *xnode) (LayoutOptions, *runningMatter) {
	name := ""
	if first := findChild(body, "p", 0); first != nil {
		name = c.styleOf("paragraph", first.at("style-name"), func(s *odfStyle) string { return s.masterPage })
	}
	var master *xnode
	for _, m := range masters.all("master-page") {
		if master == nil || m.at("name") == name || name == "" && m.at("name") == "Standard" {
			master = m
		}
	}
	page := LayoutOptions{Width: 816, Height: 1056, Margins: [4]float32{96, 96, 96, 96}}
	if master == nil {
		return page, nil
	}
	var layout *xnode
	for _, s := range c.pageLayouts {
		if s.at("name") == master.at("page-layout-name") {
			layout = s
		}
	}
	pp := layout.child("page-layout-properties")
	for i, at := range []string{"page-width", "page-height"} {
		if v := cssPixels(pp.at(at)); v > 0 {
			if i == 0 {
				page.Width = float32(v)
			} else {
				page.Height = float32(v)
			}
		}
	}
	for i, at := range []string{"margin-top", "margin-right", "margin-bottom", "margin-left"} {
		if v := pp.at(at); v != "" {
			page.Margins[i] = float32(cssPixels(v))
		}
	}
	m := &runningMatter{path: odtBody, header: map[string]runningPart{}, footer: map[string]runningPart{}, headerAt: page.Margins[0], footerAt: page.Margins[2]}
	for _, part := range []struct {
		el, kind string
		set      map[string]runningPart
	}{{"header", "default", m.header}, {"header-left", "even", m.header}, {"header-first", "first", m.header},
		{"footer", "default", m.footer}, {"footer-left", "even", m.footer}, {"footer-first", "first", m.footer}} {
		n := master.child(part.el)
		if n == nil || n.at("display") == "false" {
			continue
		}
		c.running = true
		markup := c.capture(func() { c.block(n, 0) })
		c.running = false
		part.set[part.kind] = runningPart{markup: c.head() + markup + "</body></html>"}
		switch part.kind {
		case "even":
			m.evenOdd = true
		case "first":
			m.titlePg = true
		}
	}
	if len(m.header) == 0 && len(m.footer) == 0 {
		return page, nil
	}
	if len(m.header) > 0 {
		page.Margins[0] += odfRunningRoom(layout.child("header-style").child("header-footer-properties"), "margin-bottom")
	}
	if len(m.footer) > 0 {
		page.Margins[2] += odfRunningRoom(layout.child("footer-style").child("header-footer-properties"), "margin-top")
	}
	return page, m
}

// odfRunningMinHeight is the room a header or footer takes whose style
// gives none: a line of the default size and a little space.
const odfRunningMinHeight = 28

// odfRunningRoom is the room a header or footer of properties p takes
// from the page's text: its height, at least its minimum, and its
// spacing from the text (the margin named gap); a page's own margin
// lies outside it, between it and the page's edge.
func odfRunningRoom(p *xnode, gap string) float32 {
	h := cssPixels(p.at("min-height"))
	if v := cssPixels(p.at("height")); v > h {
		h = v
	}
	if h <= 0 {
		h = odfRunningMinHeight
	}
	return float32(h + cssPixels(p.at(gap)))
}

// capture is what write writes, apart from the body.
func (c *odt) capture(write func()) string {
	body := c.body
	c.body = &strings.Builder{}
	write()
	out := c.body.String()
	c.body = body
	return out
}

// block writes the block elements of n: paragraphs, headings, lists,
// tables, sections and indexes.
func (c *odt) block(n *xnode, depth int) {
	if depth > ooxmlMaxDepth {
		return
	}
	for _, k := range n.kids {
		switch k.name {
		case "p", "h":
			c.paragraph(k, depth)
		case "list":
			c.list(k, depth)
		case "table":
			c.table(k, depth)
		case "section", "index-body", "table-of-content", "illustration-index", "alphabetical-index", "bibliography", "user-index",
			"object-index", "table-index":
			c.block(k, depth+1)
		}
	}
}

// paragraph writes a paragraph or a heading, in its style, its list's
// marker first when it is an item's.
func (c *odt) paragraph(p *xnode, depth int) {
	tag := "p"
	if p.name == "h" {
		level, _ := strconv.Atoi(p.at("outline-level"))
		tag = "h" + strconv.Itoa(min(max(level, 1), 6))
	}
	css := c.styleCSS("paragraph", p.at("style-name"))
	marker := ""
	if len(c.levels) > 0 {
		var listCSS string
		marker, listCSS = c.marker()
		css = strings.Trim(css+";"+listCSS, ";")
	}
	c.body.WriteString("<" + tag + styleAttr(css) + ">" + marker)
	empty := c.body.Len()
	c.inline(p, depth)
	if c.body.Len() == empty {
		c.body.WriteString("<br/>")
	}
	c.body.WriteString("</" + tag + ">")
}

// inline writes the inline content of n: text, spans, links, spaces,
// tabs, line breaks, bookmarks, notes, frames and fields' text.
func (c *odt) inline(n *xnode, depth int) {
	if depth > ooxmlMaxDepth {
		return
	}
	for _, k := range n.kids {
		switch k.name {
		case "":
			c.body.WriteString(esc(k.text))
		case "span":
			css := c.styleCSS("text", k.at("style-name"))
			c.body.WriteString("<span" + styleAttr(css) + ">")
			c.inline(k, depth+1)
			c.body.WriteString("</span>")
		case "a":
			c.body.WriteString(`<a href="` + esc(k.at("href")) + `">`)
			c.inline(k, depth+1)
			c.body.WriteString("</a>")
		case "s":
			n, _ := strconv.Atoi(k.at("c"))
			c.body.WriteString(strings.Repeat(" ", min(max(n, 1), 1024)))
		case "tab":
			c.body.WriteString("&#9;")
		case "line-break":
			c.body.WriteString("<br/>")
		case "bookmark", "bookmark-start":
			c.body.WriteString(`<a id="` + esc(k.at("name")) + `"></a>`)
		case "note":
			c.note(k, depth)
		case "frame":
			c.frame(k, depth)
		case "page-number", "page-count":
			if c.running {
				c.body.WriteString(countTokens[map[string]string{"page-number": "PAGE", "page-count": "NUMPAGES"}[k.name]])
				continue
			}
			c.inline(k, depth+1)
		case "annotation", "annotation-end", "bookmark-end", "soft-page-break", "change-start", "change-end", "tracked-changes":
		default:
			c.inline(k, depth+1)
		}
	}
}

// note writes a note's citation and keeps its body: a footnote's for the
// foot of the page the citation lands on, an endnote's for after the
// text, linked to.
func (c *odt) note(n *xnode, depth int) {
	if c.inNote || c.running {
		return
	}
	c.noteN++
	mark := strings.TrimSpace(n.child("note-citation").content())
	if mark == "" {
		mark = strconv.Itoa(c.noteN)
	}
	id := "lys-odfnote-" + strconv.Itoa(c.noteN)
	c.inNote = true
	text := c.capture(func() { c.block(n.child("note-body"), depth+1) })
	c.inNote = false
	if n.at("note-class") == "endnote" {
		c.ends = append(c.ends, `<div class="note" id="`+id+`">`+leadWith(text, `<sup>`+esc(mark)+`</sup> `)+`</div>`)
		c.body.WriteString(`<a class="note-ref" href="#` + id + `"><sup>` + esc(mark) + `</sup></a>`)
		return
	}
	ref := "lys-fnref-" + strconv.Itoa(c.noteN)
	c.notes = append(c.notes, footnote{fragment: ref, markup: c.head() + `<div class="footnote">` + leadWith(text, `<sup>`+esc(mark)+`</sup> `) + `</div></body></html>`})
	c.body.WriteString(`<a class="note-ref" id="` + ref + `"><sup>` + esc(mark) + `</sup></a>`)
}

// leadWith is markup with lead at the start of its first paragraph's
// content, or before it all where it holds none.
func leadWith(markup, lead string) string {
	at := strings.Index(markup, "<p")
	if at < 0 {
		return lead + markup
	}
	end := strings.IndexByte(markup[at:], '>')
	if end < 0 {
		return lead + markup
	}
	end += at + 1
	return markup[:end] + lead + markup[end:]
}

// frame writes a frame: its picture, or its text box's paragraphs, at
// its size; one anchored as a character in its line, one anchored to
// its paragraph floated to the side its wrapping and place say.
func (c *odt) frame(f *xnode, depth int) {
	w, h := cssPixels(f.at("width")), cssPixels(f.at("height"))
	var css []string
	if f.at("anchor-type") != "as-char" {
		wrap := c.styleOf("graphic", f.at("style-name"), func(s *odfStyle) string {
			for _, p := range s.props {
				if v := p.at("wrap"); v != "" {
					return v
				}
			}
			return ""
		})
		switch wrap {
		case "left", "right", "parallel", "dynamic", "biggest":
			side := "left"
			if wrap == "left" || cssPixels(f.at("x")) > 0 {
				side = "right"
			}
			if wrap == "right" {
				side = "left"
			}
			css = append(css, "float:"+side)
		default:
			css = append(css, "display:block")
		}
	}
	size := ""
	if w > 0 {
		size += "width:" + px(round2(w)) + "px;"
	}
	if h > 0 && f.child("text-box") == nil {
		size += "height:" + px(round2(h)) + "px;"
	}
	if img := f.child("image"); img != nil {
		src := c.picture(img)
		if src == "" {
			return
		}
		c.body.WriteString(`<img src="` + esc(src) + `" style="` + esc(size+strings.Join(css, ";")) + `"/>`)
		return
	}
	if box := f.child("text-box"); box != nil {
		css = append(css, "display:inline-block", "vertical-align:top", strings.TrimSuffix(size, ";"))
		c.body.WriteString(`<span style="` + esc(strings.Join(css, ";")) + `">`)
		inner := c.capture(func() { c.block(box, depth+1) })
		c.body.WriteString(inner + "</span>")
	}
}

// picture is the path a frame's image is served by: its file in the
// package, or its base64 data in a flat file; "" for none.
func (c *odt) picture(img *xnode) string {
	if data := img.child("binary-data"); data != nil {
		b, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(data.content()), ""))
		if err != nil {
			return ""
		}
		name := "media/image" + strconv.Itoa(len(c.media)+1)
		c.media[name] = docPicture{data: b, kind: sniffPicture(b), name: name}
		return name
	}
	href := strings.TrimPrefix(img.at("href"), "./")
	if href == "" || strings.Contains(href, "://") {
		return ""
	}
	b, err := c.o.read(href)
	if err != nil {
		return ""
	}
	c.media[href] = docPicture{data: b, kind: chmType(href), name: href}
	return href
}

// sniffPicture is the media type of a picture by its bytes.
func sniffPicture(b []byte) string {
	switch {
	case bytes.HasPrefix(b, []byte("\x89PNG")):
		return "image/png"
	case bytes.HasPrefix(b, []byte("\xff\xd8")):
		return "image/jpeg"
	case bytes.HasPrefix(b, []byte("GIF8")):
		return "image/gif"
	}
	return "application/octet-stream"
}

// list writes a list: each item's paragraphs with its marker, its
// nested lists a level deeper, numbered on from the list before where
// it continues it.
func (c *odt) list(l *xnode, depth int) {
	if depth > ooxmlMaxDepth {
		return
	}
	style := l.at("style-name")
	if style == "" && len(c.levels) > 0 {
		style = c.levels[len(c.levels)-1].style
	}
	level := len(c.levels)
	if level == 0 && l.at("continue-numbering") != "true" && l.at("continue-list") == "" {
		c.counters[style] = nil
	}
	c.levels = append(c.levels, odfLevel{style: style, level: level})
	defer func() { c.levels = c.levels[:len(c.levels)-1] }()
	for _, item := range l.all("list-item") {
		counted := false
		for _, k := range item.kids {
			switch k.name {
			case "p", "h":
				if !counted {
					c.count(style, level)
					counted = true
					c.paragraph(k, depth+1)
					continue
				}
				saved := c.levels
				c.levels = nil
				c.paragraph(k, depth+1)
				c.levels = saved
			case "list":
				c.list(k, depth+1)
			case "table":
				c.table(k, depth+1)
			}
		}
	}
}

// count counts an item of a list style at a level, the levels below
// starting again.
func (c *odt) count(style string, level int) {
	n := c.counters[style]
	for len(n) <= level {
		n = append(n, 0)
	}
	if n[level] == 0 {
		if lv := c.listLevel(style, level); lv != nil {
			if v, err := strconv.Atoi(lv.at("start-value")); err == nil {
				n[level] = v - 1
			}
		}
	}
	n[level]++
	c.counters[style] = n[:level+1]
}

// listLevel is the list style's level element, nil for none.
func (c *odt) listLevel(style string, level int) *xnode {
	for _, k := range c.lists[style].children() {
		if lv, _ := strconv.Atoi(k.at("level")); lv == level+1 {
			return k
		}
	}
	return nil
}

// odfFormats are the number formats of ODF as Word names them.
var odfFormats = map[string]string{"1": "decimal", "i": "lowerRoman", "I": "upperRoman", "a": "lowerLetter", "A": "upperLetter"}

// marker is the marker of the item whose first paragraph is being
// written, and the CSS of the indent its level gives it: its bullet, or
// its number (with those of the levels above it its level displays)
// between its prefix and suffix.
func (c *odt) marker() (string, string) {
	cur := c.levels[len(c.levels)-1]
	lv := c.listLevel(cur.style, cur.level)
	if lv == nil {
		return "", ""
	}
	text := ""
	switch lv.name {
	case "list-level-style-bullet":
		text = lv.at("bullet-char")
	case "list-level-style-number":
		format := lv.at("num-format")
		if format == "" {
			break
		}
		shown, _ := strconv.Atoi(lv.at("display-levels"))
		n := c.counters[cur.style]
		var parts []string
		for l := max(cur.level-max(shown, 1)+1, 0); l <= cur.level && l < len(n); l++ {
			f := format
			if l != cur.level {
				if up := c.listLevel(cur.style, l); up != nil {
					f = up.at("num-format")
				}
			}
			parts = append(parts, wordNumber(odfFormats[f], n[l]))
		}
		text = lv.at("num-prefix") + strings.Join(parts, ".") + lv.at("num-suffix")
	}
	props := lv.child("list-level-properties")
	align := props.child("list-level-label-alignment")
	margin, indent := cssPixels(align.at("margin-left")), cssPixels(align.at("text-indent"))
	if align == nil {
		margin = cssPixels(props.at("space-before")) + cssPixels(props.at("min-label-width"))
		indent = -cssPixels(props.at("min-label-width"))
	}
	css := "margin-left:" + px(round2(margin)) + "px;text-indent:" + px(round2(indent)) + "px"
	if text == "" {
		return "", css
	}
	suffix := "tab"
	if v := align.at("label-followed-by"); v == "space" || v == "nothing" {
		suffix = v
	}
	textCSS := c.styleCSS("text", lv.at("style-name"))
	return markerBox(text, wordLevel{suffix: suffix}, max(-indent, 0), textCSS), css
}

// table writes a table: its columns' widths on its first row's cells,
// its cells spanning the rows and columns they say, the covered ones
// left out.
func (c *odt) table(t *xnode, depth int) {
	if depth > ooxmlMaxDepth {
		return
	}
	var widths []string
	for _, col := range t.all("table-column") {
		n, _ := strconv.Atoi(col.at("number-columns-repeated"))
		for range min(max(n, 1), xlsxMaxCols) {
			widths = append(widths, c.styleCSS("table-column", col.at("style-name")))
		}
	}
	c.body.WriteString("<table" + styleAttr(c.styleCSS("table", t.at("style-name"))) + ">")
	var rows []*xnode
	for _, k := range t.kids {
		switch k.name {
		case "table-row":
			rows = append(rows, k)
		case "table-header-rows", "table-rows":
			rows = append(rows, k.all("table-row")...)
		}
	}
	for r, row := range rows {
		c.body.WriteString("<tr" + styleAttr(c.styleCSS("table-row", row.at("style-name"))) + ">")
		col := 0
		for _, cell := range row.kids {
			if cell.name != "table-cell" && cell.name != "covered-table-cell" {
				continue
			}
			span, _ := strconv.Atoi(cell.at("number-columns-spanned"))
			span = max(span, 1)
			if cell.name == "covered-table-cell" {
				col++
				continue
			}
			css := c.styleCSS("table-cell", cell.at("style-name"))
			if r == 0 && col < len(widths) && span == 1 {
				css = strings.Trim(widths[col]+";"+css, ";")
			}
			attrs := ""
			if span > 1 {
				attrs += ` colspan="` + strconv.Itoa(span) + `"`
			}
			if rs, _ := strconv.Atoi(cell.at("number-rows-spanned")); rs > 1 {
				attrs += ` rowspan="` + strconv.Itoa(rs) + `"`
			}
			c.body.WriteString("<td" + attrs + styleAttr(css) + ">")
			c.block(cell, depth+1)
			c.body.WriteString("</td>")
			col += span
		}
		c.body.WriteString("</tr>")
	}
	c.body.WriteString("</table>")
}
