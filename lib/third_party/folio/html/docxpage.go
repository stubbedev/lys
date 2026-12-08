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
