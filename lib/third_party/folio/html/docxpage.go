package html

import (
	"strconv"
	"strings"
)

// pageDecoration is what a section draws on its pages besides their
// text: the document's background colour over the whole page, under
// everything, and the section's page borders (w:pgBorders) on the pages
// they are shown on, their inner edge at their space from the text or
// their outer edge at it from the page's edge, under or over the text as
// their zOrder says.
func (c *docx) pageDecoration(sect *xnode) []pin {
	o := sectionPage(c.pageBox(sect))
	left, top, w, h := o.box()
	var out []pin
	box := func(x, y, bw, bh float64, style string) string {
		return c.head() + `<div style="position:absolute;left:` + px(round2(x)) + "px;top:" + px(round2(y)) + "px;width:" + px(round2(bw)) +
			"px;height:" + px(round2(bh)) + "px;" + esc(style) + `"></div></body></html>`
	}
	if c.background != "" {
		out = append(out, pin{markup: box(-float64(left), -float64(top), float64(o.Width), float64(o.Height), "background-color:"+c.background), behind: true})
	}
	bdr := sect.child("pgBorders")
	if bdr == nil {
		return out
	}
	var style []string
	var space, width [4]float64
	for i, side := range []string{"top", "right", "bottom", "left"} {
		b := bdr.child(side)
		if b == nil {
			continue
		}
		style = append(style, "border-"+side+":"+wordBorder(b))
		width[i] = wordBorderWidth(b)
		if n, err := strconv.ParseFloat(b.at("space"), 64); err == nil && n > 0 {
			space[i] = round2(float64(float64(n*4) / 3))
		}
	}
	if len(style) == 0 {
		return out
	}
	x, y := float64(-left)+space[3], float64(-top)+space[0]
	bw := float64(o.Width) - space[1] - space[3] - width[1] - width[3]
	bh := float64(o.Height) - space[0] - space[2] - width[0] - width[2]
	if bdr.at("offsetFrom") != "page" {
		x, y = -space[3]-width[3], -space[0]-width[0]
		bw, bh = float64(w)+space[1]+space[3], float64(h)+space[0]+space[2]
	}
	on := everyPage
	switch bdr.at("display") {
	case "firstPage":
		on = firstPage
	case "notFirstPage":
		on = laterPages
	}
	return append(out, pin{markup: box(x, y, bw, bh, strings.Join(style, ";")), behind: bdr.at("zOrder") == "back", on: on})
}

// bodySections are the properties of every section of a body in order,
// the body's own last, and whether a page break follows each: as the
// next section's type says (w:type), a new page unless it is continuous.
func bodySections(body *xnode) ([]*xnode, []bool) {
	var out []*xnode
	for _, k := range body.kids {
		if k.name == "p" {
			if sect := k.child("pPr").child("sectPr"); sect != nil {
				out = append(out, sect)
			}
		}
	}
	out = append(out, body.child("sectPr"))
	breaks := make([]bool, len(out))
	for i := range len(out) - 1 {
		breaks[i] = out[i+1].child("type").at("val") != "continuous"
	}
	return out, breaks
}

// openRegion starts the section being written in its columns
// (w:cols): as many as it has, its space apart, a rule between them
// where it asks for one, balanced where a section follows on the same
// page and filled in turn where none does, as Word lays them; nothing
// for a section of one.
func (c *docx) openRegion() {
	if c.running || c.region >= len(c.regions) {
		return
	}
	cols := c.regions[c.region].child("cols")
	n, err := strconv.Atoi(cols.at("num"))
	if err != nil || n < 1 {
		n = len(cols.all("col"))
	}
	if n < 2 {
		return
	}
	space := 48.0
	if v, ok := indentAt(cols, "space"); ok && v >= 0 {
		space = v
	}
	style := "column-count:" + strconv.Itoa(min(n, maxColumns)) + ";column-gap:" + px(space) + "px"
	if attrOn(cols.at("sep")) {
		style += ";column-rule:1px solid #000000"
	}
	if c.regionBreaks[c.region] || c.region == len(c.regions)-1 {
		style += ";column-fill:auto"
	}
	c.body.WriteString(`<div class="columns" style="` + style + `">`)
	c.inRegion = true
}

// closeRegion ends the columns of the section being written.
func (c *docx) closeRegion() {
	if c.inRegion {
		c.body.WriteString("</div>")
		c.inRegion = false
	}
}
