package html

import (
	"strconv"
	"strings"
)

// pinPrefix starts the id of a paragraph drawings are pinned to; a
// Word bookmark's name cannot hold its '-'.
const pinPrefix = "lys-para-"

// sectionProps are the properties of the sections of a body, in order:
// those the paragraphs that break a section carry, then the body's own.
func sectionProps(body *xnode) []*xnode {
	var out []*xnode
	for _, k := range body.kids {
		if sect := breaksSection(k); sect != nil {
			out = append(out, sect)
		}
	}
	return append(out, body.child("sectPr"))
}

// sectionPage is the page a section sets up, a size it leaves out
// taking the default.
func sectionPage(o LayoutOptions) LayoutOptions {
	return o.or(&LayoutOptions{})
}

// wrapping is how the text of a page goes round an anchored drawing.
type wrapping uint8

const (
	wrapNone wrapping = iota
	wrapAround
	wrapTopBottom
)

// wrappingOf is how an anchor's text goes round its drawing: wrapSquare,
// wrapTight and wrapThrough beside it, wrapTopAndBottom above and below
// it, and wrapNone (or none given) not at all.
func wrappingOf(a *xnode) wrapping {
	for _, k := range a.kids {
		switch k.name {
		case "wrapSquare", "wrapTight", "wrapThrough":
			return wrapAround
		case "wrapTopAndBottom":
			return wrapTopBottom
		}
	}
	return wrapNone
}

// anchorArea is the stretch of the page, in CSS pixels from its left or
// top edge, a drawing is positioned against; relative marks one placed
// against its paragraph or line, whose place on the page is not known
// until the text is laid out.
type anchorArea struct {
	start, end float64
	relative   bool
}

// horizontalArea is the area positionH's relativeFrom names on page o: a
// character or column is taken as the margins, and the inside and
// outside margins as the left and right.
func horizontalArea(from string, o LayoutOptions) anchorArea {
	left, _, w, _ := o.box()
	width := float64(o.Width)
	switch from {
	case "page":
		return anchorArea{0, width, false}
	case "leftMargin", "insideMargin":
		return anchorArea{0, float64(left), false}
	case "rightMargin", "outsideMargin":
		return anchorArea{float64(left + w), width, false}
	}
	return anchorArea{float64(left), float64(left + w), false}
}

// verticalArea is the area positionV's relativeFrom names on page o.
func verticalArea(from string, o LayoutOptions) anchorArea {
	_, top, _, h := o.box()
	height := float64(o.Height)
	switch from {
	case "page":
		return anchorArea{0, height, false}
	case "margin":
		return anchorArea{float64(top), float64(top + h), false}
	case "topMargin", "insideMargin":
		return anchorArea{0, float64(top), false}
	case "bottomMargin", "outsideMargin":
		return anchorArea{float64(top + h), height, false}
	}
	return anchorArea{0, 0, true}
}

// place is where a drawing size long starts in an area, by the position
// pos gives: an offset from the area's start (posOffset), a share of its
// length (pctPosHOffset, pctPosVOffset), or an alignment.
func (a anchorArea) place(pos *xnode, size float64) float64 {
	for _, k := range pos.children() {
		switch k.name {
		case "posOffset":
			return a.start + emuSigned(strings.TrimSpace(k.text))
		case "pctPosHOffset", "pctPosVOffset":
			if n, err := strconv.ParseFloat(strings.TrimSpace(k.text), 64); err == nil {
				return a.start + float64(float64(float64(a.end-a.start)*n)/100000)
			}
		case "align":
			switch strings.TrimSpace(k.text) {
			case "center":
				return a.start + float64((a.end-a.start-size)/2)
			case "right", "bottom", "outside":
				return a.end - size
			}
			return a.start
		}
	}
	return a.start
}

// anchored writes a drawing anchored to its paragraph rather than set
// in its line, where its anchor places it on the page of the section
// being written, the text going round it as it wraps: beside it a float
// moved to its place across the column, above and below it a block;
// not at all, a drawing pinned to the page its paragraph lands on, where
// it places it on the page or against the paragraph. A header's or
// footer's is pinned to every page that shows it, or placed absolutely
// against its paragraph, which it is not cut from by a page's end. A
// drawing holding a text box is written before its paragraph, so one
// placed against its paragraph there is placed in a box of no height.
func (c *docx) anchored(a *xnode) string {
	if attrOn(a.child("docPr").at("hidden")) {
		return ""
	}
	o := c.page
	left, top, w, _ := o.box()
	ext := a.child("extent")
	width, height := emu(ext.at("cx")), emu(ext.at("cy"))
	h, v := a.child("positionH"), a.child("positionV")
	x := horizontalArea(h.at("relativeFrom"), o).place(h, width)
	va := verticalArea(v.at("relativeFrom"), o)
	y := va.place(v, height)
	if va.relative {
		y = va.place(v, 0)
	}
	dist := func(name string) float64 { return emu(a.at(name)) }
	col := x - float64(left)
	switch wrappingOf(a) {
	case wrapAround:
		side, margin := "left", [4]float64{dist("distT"), dist("distR"), dist("distB"), max(col, 0)}
		if x+float64(width/2) > float64(left)+float64(float64(w)/2) {
			side, margin = "right", [4]float64{dist("distT"), max(float64(left+w)-x-width, 0), dist("distB"), dist("distL")}
		}
		if va.relative {
			margin[0] = max(y, 0)
		}
		return c.drawn(a, "float:"+side+";margin:"+px(margin[0])+"px "+px(margin[1])+"px "+px(margin[2])+"px "+px(margin[3])+"px")
	case wrapTopBottom:
		above := dist("distT")
		if va.relative {
			above = max(y, 0)
		}
		return c.drawn(a, "display:block;margin:"+px(above)+"px 0 "+px(dist("distB"))+"px "+px(max(col, 0))+"px")
	}
	behind := attrOn(a.at("behindDoc"))
	switch {
	case va.relative && c.running:
		placed := c.drawn(a, "position:absolute;left:"+px(col)+"px;top:"+px(y)+"px")
		if hasTextBox(a) {
			return `<div style="position:relative;height:0">` + placed + `</div>`
		}
		return placed
	case c.running:
		c.pins = append(c.pins, pin{markup: c.pinMarkup(a, col, y-float64(top)), behind: behind})
		return ""
	case va.relative:
		c.pins = append(c.pins, pin{fragment: c.paraID, markup: c.pinMarkup(a, col, y), behind: behind, follow: true})
		return ""
	}
	c.pins = append(c.pins, pin{fragment: c.paraID, markup: c.pinMarkup(a, col, y-float64(top)), behind: behind})
	return ""
}

// pinMarkup is the markup of a part holding a drawing alone, placed at
// x, y from the top left corner of the page's column.
func (c *docx) pinMarkup(a *xnode, x, y float64) string {
	return c.head() + c.drawn(a, "position:absolute;left:"+px(x)+"px;top:"+px(y)+"px") + "</body></html>"
}
