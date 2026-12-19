package html

import (
	"fmt"
	"maps"
	"math"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/iwa"
	"github.com/stubbedev/lys/lib/third_party/gomath"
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
		b.WriteString(`<p style="` + iworkParagraphCSS(p) + `">`)
		if p.Label != "" {
			css := ""
			if len(p.Runs) > 0 {
				css = iworkCharCSS(p.Runs[0].Style)
			}
			b.WriteString(`<span style="` + css + `">` + xmlText(p.Label) + "\u00a0</span>")
		}
		if len(p.Runs) == 0 && p.Label == "" {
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

// iworkListIndent is the points a level of a list indents its
// paragraphs by, where their style says no indent.
const iworkListIndent = 18

// iworkParagraphCSS is a paragraph's style as CSS, a paragraph of a list
// indented for its level where its style says no indent.
func iworkParagraphCSS(p iwa.Paragraph) string {
	s := p.Style
	if p.Level > 0 && s.LeftIndent == 0 {
		s.LeftIndent = float32(p.Level * iworkListIndent)
	}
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

func iworkByte(v float32) int { return int(float32(v*255) + 0.5) }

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
// right, its columns' widths and rows' heights, its merged ranges.
func iworkNumbers(d *iwa.Document) (*Document, error) {
	parts := map[string][]byte{}
	styles := &iworkStyles{at: map[string]int{}}
	styles.xf(iwa.Cell{})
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
			parts["xl/worksheets/sheet"+id+".xml"] = []byte(iworkWorksheet(t, styles))
			sheets.WriteString(`<sheet name="` + xmlAttr(name) + `" r:id="s` + id + `"/>`)
			rels.WriteString(`<Relationship Id="s` + id + `" Target="worksheets/sheet` + id + `.xml"/>`)
		}
	}
	if n == 0 {
		return nil, fmt.Errorf("%w: a Numbers document of no table", ErrInvalid)
	}
	parts["xl/workbook.xml"] = []byte(`<workbook xmlns:r="` + relNS + `"><sheets>` + sheets.String() + "</sheets></workbook>")
	parts["xl/_rels/workbook.xml.rels"] = []byte("<Relationships>" + rels.String() + "</Relationships>")
	parts["xl/styles.xml"] = []byte(styles.part())
	doc, err := openXLSX(&ooxml{mem: parts})
	if err != nil {
		return nil, err
	}
	doc.kind = KindNumbers
	return doc, nil
}

// iworkWorksheet is a table as a worksheet part.
func iworkWorksheet(t iwa.Table, styles *iworkStyles) string {
	g := newGridSheet(xlsxMaxRows, xlsxMaxCols)
	for col, w := range t.ColWidths {
		if w > 0 {
			g.col(col, col, int(float64(w)*ptPx/xlsxDigitPx*256), false)
		}
	}
	for row, h := range t.RowHeights {
		if h > 0 {
			g.row(row, gridRow{twips: int(float64(float64(h)*20) + 0.5), sized: true})
		}
	}
	for _, c := range t.Cells {
		cell := biffCell{col: c.Col, xf: styles.xf(c)}
		if c.Text != "" {
			cell.kind, cell.value = "inlineStr", "<is><t>"+xmlText(c.Text)+"</t></is>"
		}
		g.put(c.Row, cell)
	}
	for _, m := range t.Merges {
		g.merge(m.Row, m.Row+m.Rows-1, m.Col, m.Col+m.Cols-1)
	}
	return g.part()
}

// iworkStyles are the cell formats a workbook's cells take, each made
// once: its font, fill and border, and its alignment.
type iworkStyles struct {
	at                         map[string]int
	fonts, fills, borders, xfs []string
}

// xf is the cell format of c: its text's characters, its fill, its
// borders and its alignment (a number's right, where its style says
// none).
func (s *iworkStyles) xf(c iwa.Cell) int {
	st := c.Style
	var font strings.Builder
	t := st.Text
	if t.Bold {
		font.WriteString("<b/>")
	}
	if t.Italic {
		font.WriteString("<i/>")
	}
	if t.Underline {
		font.WriteString(`<u val="single"/>`)
	}
	if t.Strike {
		font.WriteString("<strike/>")
	}
	if t.Size > 0 {
		font.WriteString(`<sz val="` + strconv.FormatFloat(round2(float64(t.Size)), 'f', -1, 64) + `"/>`)
	}
	if t.Color != nil {
		font.WriteString(`<color rgb="` + iworkARGB(*t.Color) + `"/>`)
	}
	if t.Font != "" {
		font.WriteString(`<name val="` + xmlAttr(t.Font) + `"/>`)
	}
	fill := `<fill><patternFill patternType="none"/></fill>`
	if st.Fill != nil {
		fill = `<fill><patternFill patternType="solid"><fgColor rgb="` + iworkARGB(*st.Fill) + `"/></patternFill></fill>`
	}
	var border strings.Builder
	border.WriteString("<border>")
	for _, side := range []struct {
		name string
		i    int
	}{{"left", 3}, {"right", 1}, {"top", 0}, {"bottom", 2}} {
		l := st.Border[side.i]
		if l == nil {
			continue
		}
		weight := "thin"
		switch {
		case l.Width > 2:
			weight = "thick"
		case l.Width > 1:
			weight = "medium"
		}
		border.WriteString("<" + side.name + ` style="` + weight + `"><color rgb="` + iworkARGB(l.Color) + `"/></` + side.name + ">")
	}
	border.WriteString("</border>")
	align := ""
	switch {
	case st.Aligned:
		align = map[iwa.Align]string{iwa.AlignLeft: "left", iwa.AlignRight: "right", iwa.AlignCenter: "center", iwa.AlignJustify: "justify"}[st.Align]
	case c.Numeric:
		align = "right"
	}
	alignment := `<alignment vertical="` + map[iwa.VAlign]string{iwa.VAlignTop: "top", iwa.VAlignMiddle: "center", iwa.VAlignBottom: "bottom"}[st.VAlign] + `"`
	if align != "" {
		alignment += ` horizontal="` + align + `"`
	}
	alignment += "/>"
	key := font.String() + "|" + fill + "|" + border.String() + "|" + alignment
	if i, ok := s.at[key]; ok {
		return i
	}
	i := len(s.xfs)
	s.fonts = append(s.fonts, "<font>"+font.String()+"</font>")
	s.fills = append(s.fills, fill)
	s.borders = append(s.borders, border.String())
	s.xfs = append(s.xfs, `<xf fontId="`+strconv.Itoa(i)+`" fillId="`+strconv.Itoa(i)+`" borderId="`+strconv.Itoa(i)+`">`+alignment+"</xf>")
	s.at[key] = i
	return i
}

// part is the styles part of the formats made.
func (s *iworkStyles) part() string {
	return "<styleSheet><fonts>" + strings.Join(s.fonts, "") + "</fonts><fills>" + strings.Join(s.fills, "") + "</fills><borders>" +
		strings.Join(s.borders, "") + "</borders><cellXfs>" + strings.Join(s.xfs, "") + "</cellXfs></styleSheet>"
}

// iworkARGB is a colour as SpreadsheetML writes one, opaque.
func iworkARGB(c iwa.Color) string {
	return fmt.Sprintf("FF%02X%02X%02X", iworkByte(c.R), iworkByte(c.G), iworkByte(c.B))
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
		for j, sh := range s.Shapes {
			drawing, box := iworkShapeSVG(sh)
			if drawing == "" {
				continue
			}
			name := iworkPicture + strconv.Itoa(i+1) + "-shape" + strconv.Itoa(j+1) + ".svg"
			media[name] = []byte(drawing)
			frame := iwa.Rect{X: sh.Frame.X + float32(box[0]), Y: sh.Frame.Y + float32(box[1]), Size: iwa.Size{W: float32(box[2]), H: float32(box[3])}}
			b.WriteString(`<img class="shape" src="` + xmlAttr(name) + `" style="` + iworkFrame(frame) + `"/>`)
		}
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
		kind := "image/" + strings.TrimPrefix(path.Ext(name), ".")
		if path.Ext(name) == ".svg" {
			kind = "image/svg+xml"
		}
		doc.manifest = append(doc.manifest, Item{Path: name, Type: kind})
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

// iworkPolygonPresets are the DrawingML presets of regular polygons by
// their sides.
var iworkPolygonPresets = map[int]string{3: "triangle", 5: "pentagon", 7: "heptagon", 10: "decagon", 12: "dodecagon"}

// iworkShapeSVG is a Keynote shape drawn as an SVG drawing through the
// DrawingML geometry the slides of presentations draw with: its preset
// (a rectangle, a rounded one, a regular polygon, a four-pointed star,
// an arrow), else its points or its own path, filled and stroked,
// turned and flipped as its frame is; and the box the drawing takes
// about its frame's corner. A shape of no size draws nothing.
func iworkShapeSVG(s iwa.Shape) (string, [4]float64) {
	w, h := float64(s.Frame.W), float64(s.Frame.H)
	if w <= 0 || h <= 0 {
		return "", [4]float64{}
	}
	g := s.Geometry
	var paths []geomPath
	switch g.Kind {
	case iwa.GeomRoundRect:
		paths = presetPaths("roundRect", map[string]float64{"adj": math.Min(float64(g.Radius)/math.Min(w, h), 0.5) * 100000}, w, h)
	case iwa.GeomPolygon:
		if prst, ok := iworkPolygonPresets[g.Points]; ok {
			paths = presetPaths(prst, nil, w, h)
		} else {
			paths = iworkRegular(g.Points, 1, w, h)
		}
	case iwa.GeomStar:
		if g.Points == 4 {
			paths = presetPaths("star4", map[string]float64{"adj": float64(g.Inner) * 50000}, w, h)
		} else {
			paths = iworkRegular(g.Points, float64(g.Inner), w, h)
		}
	case iwa.GeomArrow:
		paths = presetPaths("rightArrow", nil, w, h)
	case iwa.GeomDoubleArrow:
		paths = presetPaths("leftRightArrow", nil, w, h)
	case iwa.GeomPath:
		var d strings.Builder
		for _, c := range g.Path {
			d.WriteByte(c.Op)
			for k, v := range c.Pts {
				if k > 0 {
					d.WriteByte(' ')
				}
				d.WriteString(f2(float64(v)))
			}
		}
		paths = []geomPath{{d: d.String(), filled: true, stroke: true}}
	default:
		paths = presetPaths("rect", nil, w, h)
	}
	fill, stroke, width := "none", "none", 0.0
	if s.Fill != nil {
		fill = fmt.Sprintf("#%02x%02x%02x", iworkByte(s.Fill.R), iworkByte(s.Fill.G), iworkByte(s.Fill.B))
	}
	if s.Stroke != nil {
		stroke = fmt.Sprintf("#%02x%02x%02x", iworkByte(s.Stroke.Color.R), iworkByte(s.Stroke.Color.G), iworkByte(s.Stroke.Color.B))
		width = float64(s.Stroke.Width)
	}
	turn := dmlTurn{rot: float64(s.Frame.Angle), flipH: s.Frame.FlipH}
	dx, dy, bw, bh := turn.bounds(w, h)
	box := [4]float64{dx - float64(width/2), dy - float64(width/2), bw + width, bh + width}
	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="` + f2(box[2]) + `" height="` + f2(box[3]) + `" viewBox="` + f2(box[0]) + " " + f2(box[1]) + " " + f2(box[2]) + " " + f2(box[3]) + `">` + turn.group(w, h))
	for _, p := range paths {
		pf, ps := "none", "none"
		if p.filled {
			pf = fill
		}
		if p.stroke {
			ps = stroke
		}
		b.WriteString(`<path d="` + p.d + `" fill="` + pf + `" stroke="` + ps + `" stroke-width="` + f2(width) + `"/>`)
	}
	b.WriteString("</g></svg>")
	return b.String(), box
}

// iworkRegular is a regular polygon of n corners over a w by h box, a
// star of n points where inner, the radius of its inner corners, is
// under 1.
func iworkRegular(n int, inner, w, h float64) []geomPath {
	steps := n
	if inner < 1 {
		steps = 2 * n
	}
	var d strings.Builder
	for i := range steps {
		r := 1.0
		if inner < 1 && i%2 == 1 {
			r = inner
		}
		sin, cos := gomath.Sincos(float64(i) * 2 * math.Pi / float64(steps))
		if i == 0 {
			d.WriteString("M")
		} else {
			d.WriteString("L")
		}
		d.WriteString(f2(float64(w/2)+float64(w/2*r*sin)) + " " + f2(float64(h/2)-float64(h/2*r*cos)))
	}
	d.WriteString("Z")
	return []geomPath{{d: d.String(), filled: true, stroke: true}}
}
