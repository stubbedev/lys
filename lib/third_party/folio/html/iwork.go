package html

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/iwa"
)

// The parts an iWork document is made: a Pages document's body and its
// style sheet, and the folder a Keynote document's pictures are kept
// under.
const (
	iworkBody    = "iwork.xhtml"
	iworkSheet   = "iwork.css"
	iworkPicture = "iwork-media/"
)

// ptPx is the CSS pixels in a point.
const ptPx = 96.0 / 72

// NewIWork lays out the content of an iWork document lib/iwa read: a
// Pages document's body text in its paragraph and character styles on
// its page, a Numbers document's tables as the worksheets of a
// workbook, each cell's shown text, numbers right-aligned, a Keynote
// document's slides, their text boxes and pictures where they are
// placed. One with nothing to show is ErrInvalid.
func NewIWork(d *iwa.Document) (*Document, error) {
	switch d.Kind {
	case iwa.Pages:
		return iworkPages(d)
	case iwa.Numbers:
		return iworkNumbers(d)
	case iwa.Keynote:
		return iworkKeynote(d)
	}
	return nil, fmt.Errorf("%w: an iWork document of kind %v", ErrInvalid, d.Kind)
}

// iworkHead begins a page that takes its style from sheet.
func iworkHead(sheet string) string {
	return `<?xml version="1.0" encoding="utf-8"?>` + "\n" + `<html xmlns="http://www.w3.org/1999/xhtml"><head>` +
		`<link rel="stylesheet" type="text/css" href="` + sheet + `"/></head><body>`
}

// iworkParagraphs writes paragraphs as HTML: each a p in its layout,
// its runs spans in their characters' style, line breaks as br.
func iworkParagraphs(b *strings.Builder, paras []iwa.Paragraph) {
	for _, p := range paras {
		b.WriteString(`<p style="` + iworkParagraphCSS(p.Style) + `">`)
		if len(p.Runs) == 0 {
			b.WriteString("<br/>")
		}
		for _, r := range p.Runs {
			css := iworkCharCSS(r.Style)
			if css != "" {
				b.WriteString(`<span style="` + css + `">`)
			}
			for i, line := range strings.Split(r.Text, "\n") {
				if i > 0 {
					b.WriteString("<br/>")
				}
				b.WriteString(xmlText(line))
			}
			if css != "" {
				b.WriteString("</span>")
			}
		}
		b.WriteString("</p>")
	}
}

// iworkPx is points as CSS pixels.
func iworkPx(pt float32) string { return px(round2(float64(pt) * ptPx)) }

// iworkParagraphCSS is a paragraph style as CSS.
func iworkParagraphCSS(s iwa.ParagraphStyle) string {
	align := map[iwa.Align]string{iwa.AlignLeft: "left", iwa.AlignRight: "right", iwa.AlignCenter: "center", iwa.AlignJustify: "justify", iwa.AlignNatural: "start"}[s.Align]
	return "text-align:" + align + ";margin:" + iworkPx(s.SpaceBefore) + "px " + iworkPx(s.RightIndent) + "px " + iworkPx(s.SpaceAfter) + "px " +
		iworkPx(s.LeftIndent) + "px;text-indent:" + iworkPx(s.FirstIndent) + "px"
}

// iworkCharCSS is a character style as CSS, "" for the default.
func iworkCharCSS(s iwa.CharStyle) string {
	var css []string
	if s.Bold {
		css = append(css, "font-weight:bold")
	}
	if s.Italic {
		css = append(css, "font-style:italic")
	}
	switch {
	case s.Underline && s.Strike:
		css = append(css, "text-decoration:underline line-through")
	case s.Underline:
		css = append(css, "text-decoration:underline")
	case s.Strike:
		css = append(css, "text-decoration:line-through")
	}
	if s.Size > 0 {
		css = append(css, "font-size:"+iworkPx(s.Size)+"px")
	}
	if s.Font != "" {
		css = append(css, "font-family:'"+strings.NewReplacer("'", "", `"`, "", "\\", "").Replace(s.Font)+"'")
	}
	if c := s.Color; c != nil {
		css = append(css, fmt.Sprintf("color:#%02x%02x%02x", iworkByte(c.R), iworkByte(c.G), iworkByte(c.B)))
	}
	return xmlAttr(strings.Join(css, ";"))
}

func iworkByte(v float32) int { return int(v*255 + 0.5) }

// iworkPages lays out a Pages document's body on its page.
func iworkPages(d *iwa.Document) (*Document, error) {
	if len(d.Body) == 0 {
		return nil, fmt.Errorf("%w: a Pages document of no text", ErrInvalid)
	}
	var b strings.Builder
	b.WriteString(iworkHead(iworkSheet))
	iworkParagraphs(&b, d.Body)
	b.WriteString("</body></html>")
	body := []byte(b.String())
	sheet := []byte("body{margin:0;font-family:Helvetica,sans-serif;font-size:16px}\np{margin:0}\n")
	page := d.Page
	doc := &Document{kind: KindPages}
	if page.Size.W > 0 && page.Size.H > 0 {
		w := func(v float32) float32 { return float32(round2(float64(v) * ptPx)) }
		doc.natural = LayoutOptions{Width: w(page.Size.W), Height: w(page.Size.H), Margins: [4]float32{w(page.Top), w(page.Right), w(page.Bottom), w(page.Left)}}
	}
	doc.read = func(p string) ([]byte, error) {
		switch p {
		case iworkBody:
			return body, nil
		case iworkSheet:
			return sheet, nil
		}
		return nil, fmt.Errorf("%w: %s", ErrNotFound, p)
	}
	doc.spine = []Item{{Path: iworkBody, Type: "application/xhtml+xml", Linear: true}}
	doc.manifest = []Item{doc.spine[0], {Path: iworkSheet, Type: "text/css"}}
	return doc, nil
}

// iworkNumbers lays out a Numbers document's tables as the worksheets
// of a workbook: each a worksheet named for its sheet (and its table,
// where a sheet holds more than one), its cells' text, numbers aligned
// right, its columns' widths and rows' heights.
func iworkNumbers(d *iwa.Document) (*Document, error) {
	parts := map[string][]byte{}
	var sheets, rels strings.Builder
	n := 0
	for _, s := range d.Sheets {
		for _, t := range s.Tables {
			if n >= xlsxMaxSheet {
				break
			}
			n++
			name := s.Name
			if len(s.Tables) > 1 && t.Name != "" {
				name += " – " + t.Name
			}
			id := strconv.Itoa(n)
			parts["xl/worksheets/sheet"+id+".xml"] = []byte(iworkWorksheet(t))
			sheets.WriteString(`<sheet name="` + xmlAttr(name) + `" r:id="s` + id + `"/>`)
			rels.WriteString(`<Relationship Id="s` + id + `" Target="worksheets/sheet` + id + `.xml"/>`)
		}
	}
	if n == 0 {
		return nil, fmt.Errorf("%w: a Numbers document of no table", ErrInvalid)
	}
	parts["xl/workbook.xml"] = []byte(`<workbook xmlns:r="` + relNS + `"><sheets>` + sheets.String() + "</sheets></workbook>")
	parts["xl/_rels/workbook.xml.rels"] = []byte("<Relationships>" + rels.String() + "</Relationships>")
	parts["xl/styles.xml"] = []byte(`<styleSheet><fonts><font/><font/></fonts><fills><fill><patternFill patternType="none"/></fill>` +
		`<fill><patternFill patternType="none"/></fill></fills><borders><border/><border/></borders><cellXfs>` +
		`<xf fontId="0" fillId="0" borderId="0"/><xf fontId="1" fillId="1" borderId="1"><alignment horizontal="right"/></xf></cellXfs></styleSheet>`)
	doc, err := openXLSX(&ooxml{mem: parts})
	if err != nil {
		return nil, err
	}
	doc.kind = KindNumbers
	return doc, nil
}

// iworkWorksheet is a table as a worksheet part.
func iworkWorksheet(t iwa.Table) string {
	g := newGridSheet(xlsxMaxRows, xlsxMaxCols)
	for col, w := range t.ColWidths {
		if w > 0 {
			g.col(col, col, int(float64(w)*ptPx/xlsxDigitPx*256), false)
		}
	}
	for row, h := range t.RowHeights {
		if h > 0 {
			g.row(row, gridRow{twips: int(float64(h)*20 + 0.5), sized: true})
		}
	}
	for _, c := range t.Cells {
		xf := 0
		if c.Numeric {
			xf = 1
		}
		g.put(c.Row, biffCell{col: c.Col, xf: xf, kind: "inlineStr", value: "<is><t>" + xmlText(c.Text) + "</t></is>"})
	}
	return g.part()
}

// iworkKeynote lays out a Keynote document's slides at its slide size:
// each a page of its pictures and text boxes where they are placed.
func iworkKeynote(d *iwa.Document) (*Document, error) {
	if len(d.Slides) == 0 {
		return nil, fmt.Errorf("%w: a Keynote document of no slide", ErrInvalid)
	}
	w, h := float64(d.SlideSize.W), float64(d.SlideSize.H)
	doc := &Document{kind: KindKeynote, natural: LayoutOptions{Width: float32(w), Height: float32(h)}}
	pages := map[string][]byte{}
	media := map[string][]byte{}
	for i, s := range d.Slides {
		if i >= pptxMaxSlide {
			break
		}
		var b strings.Builder
		b.WriteString(iworkHead(pptxSheet) + `<div class="slide">`)
		for j, p := range s.Pictures {
			name := iworkPicture + strconv.Itoa(i+1) + "-" + strconv.Itoa(j+1) + path.Ext(p.Name)
			media[name] = p.Data
			b.WriteString(`<img class="shape" src="` + xmlAttr(name) + `" style="` + iworkFrame(p.Frame) + `"/>`)
		}
		for _, box := range s.Boxes {
			b.WriteString(`<div class="shape" style="` + iworkFrame(box.Frame) + `">`)
			iworkParagraphs(&b, box.Paragraphs)
			b.WriteString("</div>")
		}
		b.WriteString("</div></body></html>")
		name := slideName(i)
		pages[name] = []byte(b.String())
		item := Item{Path: name, Type: "application/xhtml+xml", Linear: true}
		doc.spine = append(doc.spine, item)
		doc.manifest = append(doc.manifest, item)
		doc.outline = append(doc.outline, Outline{Title: iworkTitle(s, i), Path: name})
	}
	sheet := slidesSheet(w, h)
	doc.manifest = append(doc.manifest, Item{Path: pptxSheet, Type: "text/css"})
	for _, name := range slices.Sorted(maps.Keys(media)) {
		doc.manifest = append(doc.manifest, Item{Path: name, Type: "image/" + strings.TrimPrefix(path.Ext(name), ".")})
	}
	doc.read = func(p string) ([]byte, error) {
		if b, ok := pages[p]; ok {
			return b, nil
		}
		if b, ok := media[p]; ok {
			return b, nil
		}
		if p == pptxSheet {
			return sheet, nil
		}
		return nil, fmt.Errorf("%w: %s", ErrNotFound, p)
	}
	return doc, nil
}

// iworkFrame is a frame as the position and size of a shape.
func iworkFrame(r iwa.Rect) string {
	return "left:" + px(round2(float64(r.X))) + "px;top:" + px(round2(float64(r.Y))) + "px;width:" + px(round2(float64(r.W))) + "px;height:" + px(round2(float64(r.H))) + "px"
}

// iworkTitle is a slide's title in its outline: its first text box's
// first line, else its number.
func iworkTitle(s iwa.Slide, i int) string {
	for _, b := range s.Boxes {
		for _, p := range b.Paragraphs {
			var t strings.Builder
			for _, r := range p.Runs {
				t.WriteString(r.Text)
			}
			if title := strings.Join(strings.Fields(t.String()), " "); title != "" {
				return title
			}
		}
	}
	return "Slide " + strconv.Itoa(i+1)
}
