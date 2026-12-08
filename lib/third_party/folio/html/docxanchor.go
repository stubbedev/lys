package html

import (
	"strconv"
	"strings"
)

// pinPrefix starts the id of a paragraph drawings are pinned to; a
// Word bookmark's name cannot hold its '-'.
const pinPrefix = "lys-para-"

// sectionProps are the properties of the parts a body is written as:
// of each section a page break follows, then of the body's last.
func sectionProps(body *xnode) []*xnode {
	regions, breaks := bodySections(body)
	var out []*xnode
	for i, sect := range regions {
		if breaks[i] || i == len(regions)-1 {
			out = append(out, sect)
		}
	}
	return out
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
			return a.aligned(alignmentOf(strings.TrimSpace(k.text)), size)
		}
	}
	return a.start
}

// alignment is where a drawing aligns in its area, along either axis.
type alignment uint8

const (
	alignStart alignment = iota
	alignCenter
	alignEnd
)

// alignmentOf is the alignment an anchor's align element names: center,
// right, bottom or outside at the end, the rest at the start.
func alignmentOf(v string) alignment {
	switch v {
	case "center":
		return alignCenter
	case "right", "bottom", "outside":
		return alignEnd
	}
	return alignStart
}

// aligned is where a drawing size long starts aligned al in the area.
func (a anchorArea) aligned(al alignment, size float64) float64 {
	switch al {
	case alignCenter:
		return a.start + float64((a.end-a.start-size)/2)
	case alignEnd:
		return a.end - size
	}
	return a.start
}

// floating is a drawing anchored to its paragraph rather than set in its
// line: its size, x from the page's left edge, y from the page's top
// edge or, relative, from its paragraph's; how the text wraps round it,
// at the distances dist (top, right, bottom, left) from it; whether it
// lies behind the text, and whether it holds a text box.
type floating struct {
	x, y, w, h   float64
	relative     bool
	wrap         wrapping
	dist         [4]float64
	behind, text bool
}

// place writes a floating drawing, which draw writes styled as it is
// given, on page o, the text going round it as it wraps: beside it a
// float moved to its place across the column, above and below it a
// block; not at all, a drawing pinned to the page its paragraph (the
// element fragment) lands on, placed on the page or against the
// paragraph, a part opening with head. A header's or footer's (running)
// is pinned to every page that shows it, or placed absolutely against
// its paragraph, which it is not cut from by a page's end. A drawing
// holding a text box is written before its paragraph, so one placed
// against its paragraph there is placed in a box of no height. It is the
// markup written in the text, and the pin, if any.
func (f floating) place(o LayoutOptions, running bool, fragment, head string, draw func(style string) string) (string, *pin) {
	left, top, w, _ := o.box()
	col := f.x - float64(left)
	switch f.wrap {
	case wrapAround:
		side, margin := "left", [4]float64{f.dist[0], f.dist[1], f.dist[2], max(col, 0)}
		if f.x+float64(f.w/2) > float64(left)+float64(float64(w)/2) {
			side, margin = "right", [4]float64{f.dist[0], max(float64(left+w)-f.x-f.w, 0), f.dist[2], f.dist[3]}
		}
		if f.relative {
			margin[0] = max(f.y, 0)
		}
		return draw("float:" + side + ";margin:" + px(margin[0]) + "px " + px(margin[1]) + "px " + px(margin[2]) + "px " + px(margin[3]) + "px"), nil
	case wrapTopBottom:
		above := f.dist[0]
		if f.relative {
			above = max(f.y, 0)
		}
		return draw("display:block;margin:" + px(above) + "px 0 " + px(f.dist[2]) + "px " + px(max(col, 0)) + "px"), nil
	}
	pinned := func(y float64) string {
		return head + draw("position:absolute;left:"+px(col)+"px;top:"+px(y)+"px") + "</body></html>"
	}
	switch {
	case f.relative && running:
		placed := draw("position:absolute;left:" + px(col) + "px;top:" + px(f.y) + "px")
		if f.text {
			return `<div style="position:relative;height:0">` + placed + `</div>`, nil
		}
		return placed, nil
	case running:
		return "", &pin{markup: pinned(f.y - float64(top)), behind: f.behind}
	case f.relative:
		return "", &pin{fragment: fragment, markup: pinned(f.y), behind: f.behind, follow: true}
	}
	return "", &pin{fragment: fragment, markup: pinned(f.y - float64(top)), behind: f.behind}
}

// anchored writes a drawing anchored to its paragraph rather than set
// in its line, where its anchor places it on the page of the section
// being written, as floating.place does.
func (c *docx) anchored(a *xnode) string {
	if attrOn(a.child("docPr").at("hidden")) {
		return ""
	}
	ext := a.child("extent")
	f := floating{w: emu(ext.at("cx")), h: emu(ext.at("cy")), wrap: wrappingOf(a), behind: attrOn(a.at("behindDoc")), text: hasTextBox(a)}
	h, v := a.child("positionH"), a.child("positionV")
	f.x = horizontalArea(h.at("relativeFrom"), c.page).place(h, f.w)
	va := verticalArea(v.at("relativeFrom"), c.page)
	f.y, f.relative = va.place(v, f.h), va.relative
	if va.relative {
		f.y = va.place(v, 0)
	}
	f.dist = [4]float64{emu(a.at("distT")), emu(a.at("distR")), emu(a.at("distB")), emu(a.at("distL"))}
	markup, pn := f.place(c.page, c.running, c.paraID, c.head(), func(style string) string { return c.drawn(a, style) })
	if pn != nil {
		c.pins = append(c.pins, *pn)
	}
	return markup
}
