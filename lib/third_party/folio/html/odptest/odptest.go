// Package odptest writes OpenDocument presentations and drawings for
// tests, packaged (.odp, .odg) and flat (.fodp).
package odptest

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"strings"
)

// ns declares the OpenDocument namespaces the parts use.
const ns = `xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0" ` +
	`xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0" xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0" ` +
	`xmlns:presentation="urn:oasis:names:tc:opendocument:xmlns:presentation:1.0" xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0" ` +
	`xmlns:svg="urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0" xmlns:xlink="http://www.w3.org/1999/xlink" xmlns:dc="http://purl.org/dc/elements/1.1/"`

// styles are the common styles, the page layout and the master page: a
// default graphic style; a title style navy at 40 points, centred in the
// middle of its frame; an outline style at 28 points; a 10 by 5.625 inch
// page on a white background; and a master of a title placeholder whose
// prompt never shows and a teal bar along its foot.
const styles = `<office:styles>` +
	`<style:default-style style:family="graphic"><style:graphic-properties draw:fill-color="#729fcf" svg:stroke-color="#3465a4"/><style:text-properties fo:font-size="18pt"/></style:default-style>` +
	`<style:style style:name="Default-title" style:family="presentation"><style:graphic-properties draw:fill="none" draw:stroke="none" draw:textarea-vertical-align="middle"/>` +
	`<style:paragraph-properties fo:text-align="center"/><style:text-properties fo:font-size="40pt" fo:color="#000080"/></style:style>` +
	`<style:style style:name="Default-outline1" style:family="presentation"><style:graphic-properties draw:fill="none" draw:stroke="none"/><style:text-properties fo:font-size="28pt"/></style:style>` +
	`<style:style style:name="bar" style:family="graphic"><style:graphic-properties draw:fill="solid" draw:fill-color="#008080" draw:stroke="none"/></style:style>` +
	`</office:styles><office:automatic-styles>` +
	`<style:page-layout style:name="PM1"><style:page-layout-properties fo:page-width="10in" fo:page-height="5.625in"/></style:page-layout>` +
	`<style:style style:name="dp1" style:family="drawing-page"><style:drawing-page-properties draw:fill="solid" draw:fill-color="#ffffff"/></style:style>` +
	`</office:automatic-styles><office:master-styles><style:master-page style:name="Default" style:page-layout-name="PM1" draw:style-name="dp1">` +
	`<draw:frame presentation:class="title" presentation:style-name="Default-title" svg:x="0.5in" svg:y="0.25in" svg:width="9in" svg:height="1in"><draw:text-box><text:p>Click to add Title</text:p></draw:text-box></draw:frame>` +
	`<draw:rect draw:style-name="bar" svg:x="0in" svg:y="5.5in" svg:width="10in" svg:height="0.125in"/>` +
	`</style:master-page></office:master-styles>`

// automatic are the content's automatic styles: a green shape of no
// outline, a red line, a blue shape, a red and a blue shape, a yellow
// page, a frame of no fill or outline, and a bold run.
const automatic = `<office:automatic-styles>` +
	`<style:style style:name="green" style:family="graphic"><style:graphic-properties draw:fill="solid" draw:fill-color="#00ff00" draw:stroke="none"/></style:style>` +
	`<style:style style:name="redline" style:family="graphic"><style:graphic-properties draw:stroke="solid" svg:stroke-color="#ff0000" svg:stroke-width="0.05in"/></style:style>` +
	`<style:style style:name="blue" style:family="graphic"><style:graphic-properties draw:fill="solid" draw:fill-color="#0000ff" draw:stroke="none"/></style:style>` +
	`<style:style style:name="red" style:family="graphic"><style:graphic-properties draw:fill="solid" draw:fill-color="#ff0000" draw:stroke="none"/></style:style>` +
	`<style:style style:name="plain" style:family="graphic"><style:graphic-properties draw:fill="none" draw:stroke="none"/></style:style>` +
	`<style:style style:name="dp2" style:family="drawing-page"><style:drawing-page-properties draw:fill="solid" draw:fill-color="#ffff00"/></style:style>` +
	`<style:style style:name="T1" style:family="text"><style:text-properties fo:font-weight="bold"/></style:style>` +
	`</office:automatic-styles>`

// pages are the two slides: the first of a title, a body of two points,
// the first bold, a picture (src), a green ellipse, a red line, a blue
// arrow and a frame of text of its own; the second on a yellow page of
// its own, of a title, a blue triangle, a group of a red and a blue
// square, a red bar 2 by 0.5 inches turned a quarter about its top left
// corner and moved to 8 by 4 inches (standing from 2 to 4 inches down
// about 8.25 across), and a blue square below the page's foot.
func pages(src string) string {
	return `<draw:page draw:name="page1" draw:master-page-name="Default">` +
		`<draw:frame presentation:class="title" presentation:style-name="Default-title" svg:x="0.5in" svg:y="0.25in" svg:width="9in" svg:height="1in"><draw:text-box><text:p>Quarterly Review</text:p></draw:text-box></draw:frame>` +
		`<draw:frame presentation:class="outline" presentation:style-name="Default-outline1" svg:x="0.5in" svg:y="1.5in" svg:width="5in" svg:height="2in"><draw:text-box>` +
		`<text:p><text:span text:style-name="T1">First</text:span> point</text:p><text:p>Second point</text:p></draw:text-box></draw:frame>` +
		`<draw:frame draw:style-name="plain" svg:x="6.5in" svg:y="1.5in" svg:width="1.5in" svg:height="1in">` + src + `</draw:frame>` +
		`<draw:custom-shape draw:style-name="green" svg:x="7in" svg:y="3in" svg:width="1.5in" svg:height="1.5in"><draw:enhanced-geometry draw:type="ellipse"/></draw:custom-shape>` +
		`<draw:line draw:style-name="redline" svg:x1="0.5in" svg:y1="5in" svg:x2="4in" svg:y2="5in"/>` +
		`<draw:custom-shape draw:style-name="blue" svg:x="4.5in" svg:y="4in" svg:width="1.5in" svg:height="0.75in"><draw:enhanced-geometry draw:type="right-arrow"/></draw:custom-shape>` +
		`<draw:frame draw:style-name="plain" svg:x="0.5in" svg:y="4.2in" svg:width="3in" svg:height="0.5in"><draw:text-box><text:p>Free text</text:p></draw:text-box></draw:frame>` +
		`</draw:page>` +
		`<draw:page draw:name="page2" draw:style-name="dp2" draw:master-page-name="Default">` +
		`<draw:frame presentation:class="title" presentation:style-name="Default-title" svg:x="0.5in" svg:y="0.25in" svg:width="9in" svg:height="1in"><draw:text-box><text:p>Second slide</text:p></draw:text-box></draw:frame>` +
		`<draw:polygon draw:style-name="blue" svg:x="1in" svg:y="2in" svg:width="2in" svg:height="2in" svg:viewBox="0 0 100 100" draw:points="0,100 50,0 100,100"/>` +
		`<draw:g><draw:rect draw:style-name="red" svg:x="5in" svg:y="2in" svg:width="1in" svg:height="1in"/><draw:rect draw:style-name="blue" svg:x="6in" svg:y="2in" svg:width="1in" svg:height="1in"/></draw:g>` +
		`<draw:custom-shape draw:style-name="red" svg:width="2in" svg:height="0.5in" draw:transform="rotate (1.5707963267949) translate (8in 4in)"><draw:enhanced-geometry draw:type="rectangle"/></draw:custom-shape>` +
		`<draw:rect draw:style-name="blue" svg:x="1in" svg:y="6in" svg:width="1in" svg:height="1in"/>` +
		`</draw:page>`
}

// meta is the title.
const meta = `<office:meta><dc:title>Review</dc:title></office:meta>`

// pack writes files as an OpenDocument package.
func pack(files ...[2]string) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, f := range files {
		w, err := z.Create(f[0])
		if err != nil {
			panic(err)
		}
		if _, err := w.Write([]byte(f[1])); err != nil {
			panic(err)
		}
	}
	if err := z.Close(); err != nil {
		panic(err)
	}
	return b.Bytes()
}

// Sample is an OpenDocument presentation package titled "Review" of the
// two slides pages says, its picture png.
func Sample(png []byte) []byte {
	return pack([2]string{"mimetype", "application/vnd.oasis.opendocument.presentation"},
		[2]string{"content.xml", `<office:document-content ` + ns + `>` + automatic + `<office:body><office:presentation>` + pages(`<draw:image xlink:href="Pictures/pic.png"/>`) +
			`</office:presentation></office:body></office:document-content>`},
		[2]string{"styles.xml", `<office:document-styles ` + ns + `>` + styles + `</office:document-styles>`},
		[2]string{"meta.xml", `<office:document-meta ` + ns + `>` + meta + `</office:document-meta>`},
		[2]string{"Pictures/pic.png", string(png)})
}

// Flat is Sample as a flat OpenDocument presentation (.fodp), its
// automatic styles one element, its picture held as base64.
func Flat(png []byte) []byte {
	merged := strings.Replace(styles, "<office:automatic-styles>", "<office:automatic-styles>"+
		strings.TrimSuffix(strings.TrimPrefix(automatic, "<office:automatic-styles>"), "</office:automatic-styles>"), 1)
	return []byte(`<?xml version="1.0" encoding="UTF-8"?><office:document ` + ns + ` office:mimetype="application/vnd.oasis.opendocument.presentation">` +
		meta + merged + `<office:body><office:presentation>` +
		pages(`<draw:image><office:binary-data>`+base64.StdEncoding.EncodeToString(png)+`</office:binary-data></draw:image>`) +
		`</office:presentation></office:body></office:document>`)
}

// Drawing is an OpenDocument drawing package (.odg) of one page on the
// presentation's master: a green ellipse and a line of text.
func Drawing() []byte {
	page := `<draw:page draw:name="page1" draw:master-page-name="Default">` +
		`<draw:ellipse draw:style-name="green" svg:x="1in" svg:y="1in" svg:width="2in" svg:height="1in"/>` +
		`<draw:frame draw:style-name="plain" svg:x="1in" svg:y="3in" svg:width="4in" svg:height="0.5in"><draw:text-box><text:p>A drawing</text:p></draw:text-box></draw:frame></draw:page>`
	return pack([2]string{"mimetype", "application/vnd.oasis.opendocument.graphics"},
		[2]string{"content.xml", `<office:document-content ` + ns + `>` + automatic + `<office:body><office:drawing>` + page + `</office:drawing></office:body></office:document-content>`},
		[2]string{"styles.xml", `<office:document-styles ` + ns + `>` + styles + `</office:document-styles>`})
}
