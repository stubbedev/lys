// Package odttest writes OpenDocument texts for tests, packaged (.odt)
// and flat (.fodt).
package odttest

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"strings"
)

// ns declares the OpenDocument namespaces the parts use.
const ns = `xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0" ` +
	`xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0" xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0" ` +
	`xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0" xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0" ` +
	`xmlns:xlink="http://www.w3.org/1999/xlink" xmlns:svg="urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0" ` +
	`xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:meta="urn:oasis:names:tc:opendocument:xmlns:meta:1.0"`

// fonts declares the document's font.
const fonts = `<office:font-face-decls><style:font-face style:name="Liberation Sans" svg:font-family="'Arial'"/></office:font-face-decls>`

// styles are the common styles, the page layout and the master page: a
// default paragraph style at 12 points in Arial, a heading style bold
// at 18, a 576 by 384 pixel page with margins of 48, and a header
// numbering its pages.
const styles = `<office:styles><style:default-style style:family="paragraph"><style:text-properties style:font-name="Liberation Sans" fo:font-size="12pt"/></style:default-style>` +
	`<style:style style:name="Standard" style:family="paragraph"/>` +
	`<style:style style:name="Heading_1" style:family="paragraph" style:parent-style-name="Standard"><style:text-properties fo:font-size="18pt" fo:font-weight="bold"/></style:style>` +
	`</office:styles><office:automatic-styles><style:page-layout style:name="pm1"><style:page-layout-properties fo:page-width="6in" fo:page-height="4in" ` +
	`fo:margin-top="0.5in" fo:margin-bottom="0.5in" fo:margin-left="0.5in" fo:margin-right="0.5in"/></style:page-layout></office:automatic-styles>` +
	`<office:master-styles><style:master-page style:name="Standard" style:page-layout-name="pm1"><style:header>` +
	`<text:p text:style-name="Header">Page <text:page-number>9</text:page-number></text:p></style:header></style:master-page></office:master-styles>`

// automatic are the content's automatic styles: a centred bold
// paragraph, red italic and underlined text, a table 12 centimetres
// wide of two 6 centimetre columns, a yellow cell with blue borders, a
// picture's frame, a numbered list of two levels and a bulleted one.
const automatic = `<office:automatic-styles>` +
	`<style:style style:name="P1" style:family="paragraph" style:parent-style-name="Standard"><style:paragraph-properties fo:text-align="center"/><style:text-properties fo:font-weight="bold"/></style:style>` +
	`<style:style style:name="T1" style:family="text"><style:text-properties fo:font-style="italic" fo:color="#ff0000"/></style:style>` +
	`<style:style style:name="T2" style:family="text"><style:text-properties style:text-underline-style="solid"/></style:style>` +
	`<style:style style:name="Tbl" style:family="table"><style:table-properties style:width="12cm"/></style:style>` +
	`<style:style style:name="Col" style:family="table-column"><style:table-column-properties style:column-width="6cm"/></style:style>` +
	`<style:style style:name="Cell" style:family="table-cell"><style:table-cell-properties fo:background-color="#ffff00" fo:border="0.75pt solid #0000ff"/></style:style>` +
	`<style:style style:name="fr1" style:family="graphic"><style:graphic-properties style:wrap="none"/></style:style>` +
	`<text:list-style style:name="L1">` +
	`<text:list-level-style-number text:level="1" style:num-suffix="." style:num-format="1"><style:list-level-properties text:list-level-position-and-space-mode="label-alignment">` +
	`<style:list-level-label-alignment text:label-followed-by="listtab" fo:text-indent="-0.25in" fo:margin-left="0.5in"/></style:list-level-properties></text:list-level-style-number>` +
	`<text:list-level-style-number text:level="2" style:num-suffix=")" style:num-format="a" text:display-levels="2"><style:list-level-properties text:list-level-position-and-space-mode="label-alignment">` +
	`<style:list-level-label-alignment text:label-followed-by="listtab" fo:text-indent="-0.5in" fo:margin-left="1in"/></style:list-level-properties></text:list-level-style-number></text:list-style>` +
	`<text:list-style style:name="L2"><text:list-level-style-bullet text:level="1" text:bullet-char="•"><style:list-level-properties text:list-level-position-and-space-mode="label-alignment">` +
	`<style:list-level-label-alignment text:label-followed-by="listtab" fo:text-indent="-0.25in" fo:margin-left="0.5in"/></style:list-level-properties></text:list-level-style-bullet></text:list-style>` +
	`</office:automatic-styles>`

// body is the text: a heading, a centred bold paragraph, a paragraph of
// red italic and underlined runs, a kept space, a link and a footnote
// and a bookmark, a numbered list of two levels, a bulleted item, a
// table row, a picture (src) in line and a link back to the bookmark.
func body(src string) string {
	return `<office:body><office:text>` +
		`<text:h text:style-name="Heading_1" text:outline-level="1">A Heading</text:h>` +
		`<text:p text:style-name="P1">Centred bold</text:p>` +
		`<text:p text:style-name="Standard">Plain, <text:span text:style-name="T1">red italic</text:span>,<text:s/><text:span text:style-name="T2">underlined</text:span> and ` +
		`<text:a xlink:type="simple" xlink:href="https://example.com/">a link</text:a>.<text:note text:id="ftn1" text:note-class="footnote"><text:note-citation>1</text:note-citation>` +
		`<text:note-body><text:p>A footnote.</text:p></text:note-body></text:note><text:bookmark text:name="here"/></text:p>` +
		`<text:list text:style-name="L1"><text:list-item><text:p>One</text:p><text:list><text:list-item><text:p>Sub</text:p></text:list-item></text:list></text:list-item>` +
		`<text:list-item><text:p>Two</text:p></text:list-item></text:list>` +
		`<text:list text:style-name="L2"><text:list-item><text:p>Dot</text:p></text:list-item></text:list>` +
		`<table:table table:name="T" table:style-name="Tbl"><table:table-column table:style-name="Col" table:number-columns-repeated="2"/>` +
		`<table:table-row><table:table-cell table:style-name="Cell"><text:p>Cell one</text:p></table:table-cell><table:table-cell><text:p>Cell two</text:p></table:table-cell></table:table-row></table:table>` +
		`<text:p>Picture <draw:frame draw:style-name="fr1" text:anchor-type="as-char" svg:width="1in" svg:height="0.5in">` + src + `</draw:frame> and ` +
		`<text:a xlink:type="simple" xlink:href="#here">back</text:a></text:p>` +
		`</office:text></office:body>`
}

// meta is the title and author.
const meta = `<office:meta><dc:title>Notes</dc:title><dc:creator>Ann</dc:creator></office:meta>`

// Sample is an OpenDocument text package titled "Notes" by Ann on a 576
// by 384 pixel page with margins of 48 and a header numbering its pages:
// a heading; a centred bold paragraph; red italic and underlined runs, a
// link, a footnote and a bookmark; a numbered list of two levels and a
// bulleted item; a two-cell table row, its first cell yellow with blue
// borders; a picture (png, 96 by 48 pixels) in line, and a link back to
// the bookmark.
func Sample(png []byte) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, f := range []struct{ name, body string }{
		{"mimetype", "application/vnd.oasis.opendocument.text"},
		{"content.xml", `<office:document-content ` + ns + `>` + fonts + automatic + body(`<draw:image xlink:href="Pictures/red.png"/>`) + `</office:document-content>`},
		{"styles.xml", `<office:document-styles ` + ns + `>` + fonts + styles + `</office:document-styles>`},
		{"meta.xml", `<office:document-meta ` + ns + `>` + meta + `</office:document-meta>`},
		{"Pictures/red.png", string(png)},
	} {
		w, err := z.Create(f.name)
		if err != nil {
			panic(err)
		}
		if _, err := w.Write([]byte(f.body)); err != nil {
			panic(err)
		}
	}
	if err := z.Close(); err != nil {
		panic(err)
	}
	return b.Bytes()
}

// Flat is Sample as a flat OpenDocument text (.fodt), its picture held
// as base64 in its frame.
func Flat(png []byte) []byte {
	stylesAuto := strings.Replace(styles, "</office:styles><office:automatic-styles>", "</office:styles><office:automatic-styles>"+
		strings.TrimSuffix(strings.TrimPrefix(automatic, "<office:automatic-styles>"), "</office:automatic-styles>"), 1)
	return []byte(`<?xml version="1.0" encoding="UTF-8"?><office:document ` + ns + ` office:mimetype="application/vnd.oasis.opendocument.text">` +
		meta + fonts + stylesAuto + body(`<draw:image><office:binary-data>`+base64.StdEncoding.EncodeToString(png)+`</office:binary-data></draw:image>`) +
		`</office:document>`)
}
