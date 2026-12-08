package html

import (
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
			href = "#" + anchor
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
			c.body.WriteString(`<a class="ref" href="#` + esc(args[0]) + `">`)
			f.linked = true
		}
	case "PAGE", "NUMPAGES", "SECTIONPAGES":
		if c.running {
			token := pageToken
			if code != "PAGE" {
				token = pagesToken
			}
			c.body.WriteString(token)
			f.replaced = true
		}
	}
}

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
// name, each as the markup of a part styled as the body is.
func (c *docx) runningMatter(sect *xnode) *runningMatter {
	m := &runningMatter{path: docxBody, header: map[string]string{}, footer: map[string]string{}}
	if mar := sect.child("pgMar"); mar != nil {
		m.headerAt, m.footerAt = twips(mar.at("header")), twips(mar.at("footer"))
	}
	m.titlePg = sect.child("titlePg") != nil && sect.child("titlePg").at("val") != "0"
	body, part := c.body, c.part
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
		c.body, c.part, c.running, c.fields = &strings.Builder{}, path, true, nil
		c.body.WriteString(`<?xml version="1.0" encoding="utf-8"?>` + "\n" + `<html xmlns="http://www.w3.org/1999/xhtml"><head>` +
			`<link rel="stylesheet" type="text/css" href="` + docxSheet + `"/></head><body>`)
		c.block(root, 0)
		c.closeLists(0)
		c.body.WriteString("</body></html>")
		set[kind] = c.body.String()
	}
	c.body, c.part, c.running, c.fields = body, part, false, nil
	if len(m.header) == 0 && len(m.footer) == 0 {
		return nil
	}
	return m
}
