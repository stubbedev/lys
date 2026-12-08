// Package odstest writes OpenDocument spreadsheets for tests, packaged
// (.ods) and flat (.fods).
package odstest

import (
	"archive/zip"
	"bytes"
)

// ns declares the OpenDocument namespaces the parts use.
const ns = `xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0" ` +
	`xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0" xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0" ` +
	`xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0" xmlns:xlink="http://www.w3.org/1999/xlink" ` +
	`xmlns:svg="urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0" xmlns:dc="http://purl.org/dc/elements/1.1/"`

// styles are the common styles: the default cell style at 10 points in
// Arial.
const styles = `<office:font-face-decls><style:font-face style:name="Liberation Sans" svg:font-family="Arial"/></office:font-face-decls>` +
	`<office:styles><style:style style:name="Default" style:family="table-cell"><style:text-properties style:font-name="Liberation Sans" fo:font-size="10pt"/></style:style></office:styles>`

// automatic are the content's automatic styles: columns 2 and 1 inches
// wide, a row half an inch tall, a bold centred cell, a yellow cell with
// thin blue borders, a red italic cell, and a hidden table.
const automatic = `<office:automatic-styles>` +
	`<style:style style:name="co1" style:family="table-column"><style:table-column-properties style:column-width="2in"/></style:style>` +
	`<style:style style:name="co2" style:family="table-column"><style:table-column-properties style:column-width="1in"/></style:style>` +
	`<style:style style:name="ro2" style:family="table-row"><style:table-row-properties style:row-height="0.5in"/></style:style>` +
	`<style:style style:name="ce1" style:family="table-cell" style:parent-style-name="Default"><style:paragraph-properties fo:text-align="center"/><style:text-properties fo:font-weight="bold"/></style:style>` +
	`<style:style style:name="ce2" style:family="table-cell" style:parent-style-name="Default"><style:table-cell-properties fo:background-color="#ffff00" fo:border="0.75pt solid #0000ff"/></style:style>` +
	`<style:style style:name="ce3" style:family="table-cell" style:parent-style-name="Default"><style:text-properties fo:font-style="italic" fo:color="#ff0000"/></style:style>` +
	`<style:style style:name="ta2" style:family="table"><style:table-properties table:display="false"/></style:style>` +
	`</office:automatic-styles>`

// cell is a cell of a value type and attributes showing text.
func cell(attrs, text string) string {
	return `<table:table-cell ` + attrs + `><text:p>` + text + `</text:p></table:table-cell>`
}

// body is the spreadsheet: Data, of a bold centred header, an inline
// string, a number, a percentage, a date and a logical shown as their
// formats wrote them and a value in a hidden column; a tall row of a
// yellow bordered cell spanning two columns and a red italic one; a
// hidden row; a link out and a link to the second sheet; and the empty
// rows and columns a spreadsheet application repeats to its grid's end.
// Other, of one cell; Secret, hidden, of one cell.
const body = `<office:body><office:spreadsheet>` +
	`<table:table table:name="Data">` +
	`<table:table-column table:style-name="co1"/><table:table-column table:style-name="co2" table:number-columns-repeated="2"/>` +
	`<table:table-column table:style-name="co2" table:visibility="collapse"/><table:table-column table:number-columns-repeated="1020" table:default-cell-style-name="Default"/>` +
	`<table:table-row>` + `<table:table-cell table:style-name="ce1" office:value-type="string"><text:p>Header</text:p></table:table-cell>` +
	`<table:table-cell office:value-type="string"><text:p>inline</text:p></table:table-cell><table:table-cell table:number-columns-repeated="1022"/></table:table-row>` +
	`<table:table-row><table:table-cell office:value-type="float" office:value="3.14159"><text:p>3.14</text:p></table:table-cell>` +
	`<table:table-cell office:value-type="percentage" office:value="0.125"><text:p>12.5%</text:p></table:table-cell>` +
	`<table:table-cell office:value-type="date" office:date-value="2023-03-15"><text:p>03/15/23</text:p></table:table-cell>` +
	`<table:table-cell office:value-type="float" office:value="999"><text:p>999</text:p></table:table-cell>` +
	`<table:table-cell office:value-type="boolean" office:boolean-value="true"><text:p>TRUE</text:p></table:table-cell></table:table-row>` +
	`<table:table-row table:style-name="ro2"><table:table-cell table:style-name="ce2" table:number-columns-spanned="2" office:value-type="string"><text:p>Filled</text:p></table:table-cell>` +
	`<table:covered-table-cell/><table:table-cell table:style-name="ce3" office:value-type="string"><text:p>red</text:p></table:table-cell></table:table-row>` +
	`<table:table-row table:visibility="collapse"><table:table-cell office:value-type="string"><text:p>Hidden row</text:p></table:table-cell></table:table-row>` +
	`<table:table-row><table:table-cell office:value-type="string"><text:p><text:a xlink:href="https://example.com/s">Link</text:a></text:p></table:table-cell>` +
	`<table:table-cell office:value-type="string"><text:p><text:a xlink:href="#Other.A1">To Other</text:a></text:p></table:table-cell></table:table-row>` +
	`<table:table-row table:number-rows-repeated="1048570"><table:table-cell table:number-columns-repeated="1024"/></table:table-row>` +
	`</table:table>` +
	`<table:table table:name="Other"><table:table-row>` + `<table:table-cell office:value-type="string"><text:p>Second sheet</text:p></table:table-cell></table:table-row></table:table>` +
	`<table:table table:name="Secret" table:style-name="ta2"><table:table-row><table:table-cell office:value-type="string"><text:p>Hidden sheet</text:p></table:table-cell></table:table-row></table:table>` +
	`</office:spreadsheet></office:body>`

// meta is the title.
const meta = `<office:meta><dc:title>Ledger</dc:title></office:meta>`

// Sample is an OpenDocument spreadsheet package titled "Ledger": the
// sheets body says.
func Sample() []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, f := range []struct{ name, body string }{
		{"mimetype", "application/vnd.oasis.opendocument.spreadsheet"},
		{"content.xml", `<office:document-content ` + ns + `>` + automatic + body + `</office:document-content>`},
		{"styles.xml", `<office:document-styles ` + ns + `>` + styles + `</office:document-styles>`},
		{"meta.xml", `<office:document-meta ` + ns + `>` + meta + `</office:document-meta>`},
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

// Flat is Sample as a flat OpenDocument spreadsheet (.fods).
func Flat() []byte {
	return []byte(`<?xml version="1.0" encoding="UTF-8"?><office:document ` + ns + ` office:mimetype="application/vnd.oasis.opendocument.spreadsheet">` +
		meta + styles + automatic + body + `</office:document>`)
}
