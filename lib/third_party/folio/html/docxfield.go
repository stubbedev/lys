package html

import (
	"maps"
	"strconv"
	"strings"
)

// docxField is a field open where a document is written: its
// instruction, whether its result is being written, whether that result
// is a link the writing opened, and whether the result is left out for
// a value the page gives (a header's page number).
type docxField struct {
	instr          string
	result, linked bool
	replaced       bool
}

// docxMaxFields bounds how deeply fields nest.
const docxMaxFields = 64

func (c *docx) fieldBegin() {
	if len(c.fields) < docxMaxFields {
		c.fields = append(c.fields, docxField{})
	}
}

// fieldSeparate begins a field's result: a hyperlink or a reference
// with \h opens its link; a page number or count in a header or footer
// writes the token the page fills in, its cached result left out.
func (c *docx) fieldSeparate() {
	n := len(c.fields)
	if n == 0 {
		return
	}
	f := &c.fields[n-1]
	f.result = true
	if c.hidden() {
		return
	}
	code, args := fieldCode(f.instr)
	switch code {
	case "HYPERLINK":
		href := ""
		if anchor := fieldSwitch(args, `\l`); anchor != "" {
			href = c.anchor(anchor)
		} else if len(args) > 0 && !strings.HasPrefix(args[0], `\`) {
			href = args[0]
			if anchor := fieldSwitch(args, `\l`); anchor != "" {
				href += "#" + anchor
			}
		}
		if href != "" {
			c.body.WriteString(`<a href="` + esc(href) + `">`)
			f.linked = true
		}
	case "REF", "PAGEREF", "NOTEREF":
		if len(args) > 0 && hasSwitch(args, `\h`) {
			c.body.WriteString(`<a class="ref" href="` + esc(c.anchor(args[0])) + `">`)
			f.linked = true
		}
	case "PAGE", "NUMPAGES", "SECTIONPAGES":
		if c.running {
			c.body.WriteString(countTokens[code])
			f.replaced = true
		}
	}
}

// countTokens are the tokens of the fields running matter fills in
// with a page's count, by field code.
var countTokens = map[string]string{"PAGE": pageToken, "NUMPAGES": pagesToken, "SECTIONPAGES": sectionPagesToken}

// fieldEnd closes the innermost field and the link it opened.
func (c *docx) fieldEnd() {
	n := len(c.fields)
	if n == 0 {
		return
	}
	if c.fields[n-1].linked {
		c.body.WriteString("</a>")
	}
	c.fields = c.fields[:n-1]
}

// closeFieldLinks closes the links of the fields still open where a
// paragraph ends, which a link may not outlast; they open no more.
func (c *docx) closeFieldLinks() {
	for i := len(c.fields) - 1; i >= 0; i-- {
		if c.fields[i].linked {
			c.body.WriteString("</a>")
			c.fields[i].linked = false
		}
	}
}

// hidden reports whether what is written now is left out: a field's
// instruction, or a result a page value replaces.
func (c *docx) hidden() bool {
	for _, f := range c.fields {
		if !f.result || f.replaced {
			return true
		}
	}
	return false
}

// fieldCode splits a field instruction into its code, upper case, and
// its arguments, quoted ones unquoted.
func fieldCode(instr string) (string, []string) {
	var args []string
	var cur strings.Builder
	quoted, have := false, false
	for _, r := range instr {
		switch {
		case r == '"':
			quoted = !quoted
			have = true
		case !quoted && (r == ' ' || r == '\t'):
			if have {
				args = append(args, cur.String())
				cur.Reset()
				have = false
			}
		default:
			cur.WriteRune(r)
			have = true
		}
	}
	if have {
		args = append(args, cur.String())
	}
	if len(args) == 0 {
		return "", nil
	}
	return strings.ToUpper(args[0]), args[1:]
}

// fieldSwitch is the argument after a field switch, "" for none.
func fieldSwitch(args []string, sw string) string {
	for i, a := range args {
		if strings.EqualFold(a, sw) && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

func hasSwitch(args []string, sw string) bool {
	for _, a := range args {
		if strings.EqualFold(a, sw) {
			return true
		}
	}
	return false
}

// runningMatter writes the headers and footers a section's properties
// name, each as the markup of a part styled as the body is; a kind the
// section names none of it takes from the section before it (prev), as
// Word carries headers on.
func (c *docx) runningMatter(sect *xnode, prev *runningMatter, pins []pin) *runningMatter {
	m := &runningMatter{path: docxBody, header: map[string]runningPart{}, footer: map[string]runningPart{}, evenOdd: c.evenOdd, pins: pins}
	if prev != nil {
		maps.Copy(m.header, prev.header)
		maps.Copy(m.footer, prev.footer)
	}
	if mar := sect.child("pgMar"); mar != nil {
		m.headerAt, m.footerAt = twips(mar.at("header")), twips(mar.at("footer"))
	}
	m.titlePg = sect.child("titlePg") != nil && sect.child("titlePg").at("val") != "0"
	if n, err := strconv.Atoi(sect.child("pgNumType").at("start")); err == nil && n > 0 {
		m.startAt = n
	}
	body, part, page := c.body, c.part, c.page
	c.page = sectionPage(c.pageBox(sect))
	for _, ref := range sect.children() {
		set := m.header
		switch ref.name {
		case "headerReference":
		case "footerReference":
			set = m.footer
		default:
			continue
		}
		path := c.o.target("word/document.xml", ref.rel("id"))
		root, err := c.o.part(path)
		if err != nil {
			continue
		}
		kind := ref.at("type")
		if kind == "" {
			kind = "default"
		}
		c.body, c.part, c.running, c.fields, c.pins = &strings.Builder{}, path, true, nil, nil
		c.body.WriteString(c.head())
		c.block(root, 0)
		c.closeLists(0)
		c.body.WriteString("</body></html>")
		set[kind] = runningPart{markup: c.body.String(), pins: c.pins}
	}
	c.body, c.part, c.running, c.fields, c.pins, c.page = body, part, false, nil, nil, page
	if len(m.header) == 0 && len(m.footer) == 0 && len(m.pins) == 0 {
		return nil
	}
	return m
}

// head is the markup a part of the document opens with.
func (c *docx) head() string {
	return `<?xml version="1.0" encoding="utf-8"?>` + "\n" + `<html xmlns="http://www.w3.org/1999/xhtml"><head>` +
		`<link rel="stylesheet" type="text/css" href="` + docxSheet + `"/><title>` + esc(c.title()) + `</title></head><body>`
}

// sectionPath is the part the i'th section of the body is written as.
func sectionPath(i int) string {
	if i == 0 {
		return docxBody
	}
	return "document-" + strconv.Itoa(i+1) + ".xhtml"
}

// startPart starts the part of the next section of the body, on the
// page that section sets up.
func (c *docx) startPart() {
	c.body = &strings.Builder{}
	c.body.WriteString(c.head())
	c.pins = nil
	c.page = sectionPage(c.pageBox(c.sectProps[min(len(c.sections), len(c.sectProps)-1)]))
}

// endSection ends the part of the section the properties sect end.
func (c *docx) endSection(sect *xnode) {
	c.closeLists(0)
	c.closeFieldLinks()
	c.body.WriteString("</body></html>")
	c.sections = append(c.sections, docxSection{path: sectionPath(len(c.sections)), markup: c.body.String(), sect: sect, pins: c.pins})
}

// anchor is the address of a bookmark: the part of the section it is
// in, and its name.
func (c *docx) anchor(name string) string {
	if path, ok := c.bookmarks[name]; ok {
		return path + "#" + name
	}
	return "#" + name
}

// scanBookmarks finds the part each bookmark of a body is written in,
// counting the sections its paragraphs end.
func scanBookmarks(body *xnode) map[string]string {
	out := map[string]string{}
	section := 0
	var walk func(n *xnode, depth int)
	walk = func(n *xnode, depth int) {
		if depth > ooxmlMaxDepth {
			return
		}
		for _, k := range n.kids {
			if k.name == "bookmarkStart" {
				if name := k.at("name"); name != "" {
					if _, ok := out[name]; !ok {
						out[name] = sectionPath(section)
					}
				}
			}
			walk(k, depth+1)
		}
	}
	for _, k := range body.kids {
		walk(k, 0)
		if breaksSection(k) != nil {
			section++
		}
	}
	return out
}

// evenAndOddHeaders reports the document's settings giving even pages
// headers and footers of their own.
func (c *docx) evenAndOddHeaders() bool {
	root, err := c.o.part("word/settings.xml")
	if err != nil {
		return false
	}
	return root.on("evenAndOddHeaders")
}

// breaksSection is the properties of the section paragraph k of a body
// ends on a page break, nil for a paragraph that ends none or ends a
// continuous one, whose text runs on on the same page.
func breaksSection(k *xnode) *xnode {
	if k.name != "p" {
		return nil
	}
	sect := k.child("pPr").child("sectPr")
	if sect == nil || sect.child("type").at("val") == "continuous" {
		return nil
	}
	return sect
}
