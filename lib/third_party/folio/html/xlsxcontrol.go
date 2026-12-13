package html

import (
	"cmp"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// The limits a sheet's form controls are read within: how many it
// draws, and how many items a list or drop-down shows.
const (
	xlsxMaxControls = 1 << 10
	xlsxMaxItems    = 64
)

// xlsxControl is a form control on a sheet: its kind (an objectType:
// CheckBox, Radio, Button, Drop, List, Label, GBox, Spin, Scroll,
// EditBox), its label, whether it is checked (or, at "Mixed", neither),
// the items a list or drop-down offers and the one selected (from one,
// 0 for none), and where it lies.
type xlsxControl struct {
	kind, label, checked string
	items                []string
	selected             int
	box                  xlsxBox
}

// vmlKinds are the form controls' kinds by the ObjectType their legacy
// (VML) drawing gives them.
var vmlKinds = map[string]string{
	"Checkbox": "CheckBox", "Radio": "Radio", "Button": "Button", "Drop": "Drop", "List": "List",
	"Label": "Label", "GBox": "GBox", "Spin": "Spin", "Scroll": "Scroll", "Edit": "EditBox",
}

// sheetControls are the form controls of the sheet at part, whose part
// is root and whose cells hold vals, on its grid g: those its controls
// list (each its ctrlProp part's properties, its anchor, and the label
// its legacy drawing's shape of the same id gives it), and those only
// its legacy drawing holds (VML shapes of a control's ObjectType, their
// properties and anchors their ClientData's).
func (c *xlsx) sheetControls(part string, root *xnode, vals map[[2]int]xlsxValue, g xlsxGrid) []xlsxControl {
	shapes := c.vmlShapes(part, root)
	var out []xlsxControl
	listed := map[string]bool{}
	for _, n := range root.child("controls").children() {
		ctl := chosen(n)
		if ctl.name != "control" || len(out) >= xlsxMaxControls {
			continue
		}
		props, err := c.o.part(c.o.target(part, ctl.rel("id")))
		if err != nil || props.at("objectType") == "" {
			continue
		}
		anchor := ctl.child("controlPr").child("anchor")
		if anchor == nil {
			continue
		}
		id := ctl.at("shapeId")
		listed[id] = true
		k := xlsxControl{kind: props.at("objectType"), checked: props.at("checked"), box: g.cellBox(anchor.child("from"), anchor.child("to"))}
		k.label = vmlLabel(shapes[id])
		if k.label == "" {
			k.label = ctl.at("name")
		}
		k.items = c.controlItems(props.at("fmlaRange"), vals)
		k.selected, _ = strconv.Atoi(props.at("sel"))
		out = append(out, k)
	}
	for _, id := range shapeOrder(shapes) {
		s := shapes[id]
		data := s.child("ClientData")
		kind, ok := vmlKinds[data.at("ObjectType")]
		if !ok || listed[id] || len(out) >= xlsxMaxControls {
			continue
		}
		box, ok := g.vmlBox(data.child("Anchor").content())
		if !ok {
			continue
		}
		k := xlsxControl{kind: kind, label: vmlLabel(s), box: box}
		switch strings.TrimSpace(data.child("Checked").content()) {
		case "1":
			k.checked = "Checked"
		case "2":
			k.checked = "Mixed"
		}
		k.items = c.controlItems(strings.TrimSpace(data.child("FmlaRange").content()), vals)
		k.selected, _ = strconv.Atoi(strings.TrimSpace(data.child("Sel").content()))
		out = append(out, k)
	}
	return out
}

// vmlShapes are the shapes of the legacy (VML) drawing of the sheet at
// part, whose part is root, by the number their id ends in (a control's
// shapeId); none for a sheet with no legacy drawing.
func (c *xlsx) vmlShapes(part string, root *xnode) map[string]*xnode {
	out := map[string]*xnode{}
	vml, err := c.o.part(c.o.target(part, root.child("legacyDrawing").rel("id")))
	if err != nil {
		return out
	}
	for _, s := range vml.all("shape") {
		id := s.at("spid")
		if id == "" {
			id = s.at("id")
		}
		if i := strings.LastIndexByte(id, 's'); i >= 0 {
			id = id[i+1:]
		}
		if len(out) < xlsxMaxControls {
			out[id] = s
		}
	}
	return out
}

// shapeOrder are the ids of shapes in order, by their numbers, and as
// texts where those tie.
func shapeOrder(shapes map[string]*xnode) []string {
	num := func(s string) int {
		n, _ := strconv.Atoi(s)
		return n
	}
	return slices.SortedFunc(maps.Keys(shapes), func(a, b string) int { return cmp.Or(cmp.Compare(num(a), num(b)), strings.Compare(a, b)) })
}

// vmlLabel is the text of a VML shape's text box, its lines joined.
func vmlLabel(s *xnode) string {
	box := s.child("textbox")
	if box == nil {
		return ""
	}
	var b strings.Builder
	var walk func(n *xnode, depth int)
	walk = func(n *xnode, depth int) {
		if depth > ooxmlMaxDepth {
			return
		}
		b.WriteString(n.text + " ")
		for _, k := range n.kids {
			walk(k, depth+1)
		}
	}
	walk(box, 0)
	return strings.Join(strings.Fields(b.String()), " ")
}

// vmlBox is where a VML ClientData Anchor (a left column and offset in
// pixels, a top row and offset, a right column and offset, a bottom row
// and offset) puts its shape on the grid; false for one it cannot read.
func (g xlsxGrid) vmlBox(anchor string) (xlsxBox, bool) {
	f := strings.Split(anchor, ",")
	if len(f) != 8 {
		return xlsxBox{}, false
	}
	var v [8]int
	for i, s := range f {
		n, err := strconv.Atoi(strings.TrimSpace(s))
		if err != nil || n < 0 || n > xlsxMaxRows {
			return xlsxBox{}, false
		}
		v[i] = n
	}
	x0, y0 := g.x(min(v[0], xlsxMaxCols))+v[1], g.y(v[2])+v[3]
	x1, y1 := g.x(min(v[4], xlsxMaxCols))+v[5], g.y(v[6])+v[7]
	return xlsxBox{x0, y0, x1 - x0, y1 - y0}, x1 > x0 && y1 > y0
}

// controlItems are the texts of the cells a list or drop-down's range
// names, on its sheet, whose cells hold vals, or the one it names, at
// most xlsxMaxItems of them.
func (c *xlsx) controlItems(ref string, vals map[[2]int]xlsxValue) []string {
	if ref == "" {
		return nil
	}
	if r, ok := c.names[strings.ToLower(ref)]; ok {
		ref = r
	}
	sheet, cells, qualified := xlsxCutSheet(ref)
	if qualified {
		part, ok := c.parts[strings.ToLower(sheet)]
		if !ok {
			return nil
		}
		vals = c.partValues(part)
	}
	a, ok := areaOf(cells)
	if !ok {
		return nil
	}
	var out []string
	for y := a.y0; y <= a.y1 && len(out) < xlsxMaxItems; y++ {
		for x := a.x0; x <= a.x1 && len(out) < xlsxMaxItems; x++ {
			out = append(out, valueText(vals[[2]int{x, y}]))
		}
	}
	return out
}

// writeControls writes a sheet's form controls over its table, each a
// picture of it in its state.
func (c *xlsx) writeControls(b *strings.Builder, controls []xlsxControl) {
	for _, k := range controls {
		if c.o.full(b.Len()) || k.box.w <= 0 || k.box.h <= 0 || k.box.w >= 1<<15 || k.box.h >= 1<<15 {
			continue
		}
		name := "control" + strconv.Itoa(len(c.pages)) + ".svg"
		c.pages[name] = []byte(k.svg())
		b.WriteString(`<div class="drawing" style="left:` + strconv.Itoa(k.box.x) + "px;top:" + strconv.Itoa(k.box.y) + "px;width:" + strconv.Itoa(k.box.w) +
			"px;height:" + strconv.Itoa(k.box.h) + `px"><img src="` + name + `" alt="` + esc(k.label) + `" style="width:` + strconv.Itoa(k.box.w) +
			"px;height:" + strconv.Itoa(k.box.h) + `px"/></div>`)
	}
}

// svg is the control drawn in its state, as Excel draws it: a check box
// ticked, crossed out in grey where mixed; an option button dotted where
// chosen; a button raised with its label; a drop-down showing its
// selected item beside its button; a list its items, the selected one
// highlighted; a group box framing its label; a label its text; a spin
// button or scroll bar its arrows; an edit box its frame.
func (k xlsxControl) svg() string {
	w, h := float64(k.box.w), float64(k.box.h)
	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="` + f2(w) + `" height="` + f2(h) + `" viewBox="0 0 ` + f2(w) + " " + f2(h) +
		`" font-family="Calibri, sans-serif" font-size="12">`)
	label := func(x float64) {
		b.WriteString(`<text x="` + f2(x) + `" y="` + f2(h/2+4) + `" fill="#000000">` + esc(k.label) + `</text>`)
	}
	mid := h / 2
	item := func(i int) string {
		if i >= 1 && i <= len(k.items) {
			return k.items[i-1]
		}
		return ""
	}
	switch k.kind {
	case "CheckBox":
		b.WriteString(`<rect x="2" y="` + f2(mid-6) + `" width="12" height="12" fill="#ffffff" stroke="#333333"/>`)
		switch k.checked {
		case "Checked":
			b.WriteString(`<path d="M4.5 ` + f2(mid) + `L7 ` + f2(mid+3) + `L11.5 ` + f2(mid-3.5) + `" fill="none" stroke="#000000" stroke-width="1.75"/>`)
		case "Mixed":
			b.WriteString(`<rect x="4.5" y="` + f2(mid-3.5) + `" width="7" height="7" fill="#808080"/>`)
		}
		label(19)
	case "Radio":
		b.WriteString(`<circle cx="8" cy="` + f2(mid) + `" r="6" fill="#ffffff" stroke="#333333"/>`)
		if k.checked == "Checked" {
			b.WriteString(`<circle cx="8" cy="` + f2(mid) + `" r="3" fill="#000000"/>`)
		}
		label(19)
	case "Button":
		b.WriteString(`<rect x="0.5" y="0.5" width="` + f2(w-1) + `" height="` + f2(h-1) + `" rx="2" fill="#e1e1e1" stroke="#adadad"/>`)
		b.WriteString(`<text x="` + f2(w/2) + `" y="` + f2(mid+4) + `" text-anchor="middle" fill="#000000">` + esc(k.label) + `</text>`)
	case "Drop":
		b.WriteString(`<rect x="0.5" y="0.5" width="` + f2(w-1) + `" height="` + f2(h-1) + `" fill="#ffffff" stroke="#a6a6a6"/>`)
		b.WriteString(`<text x="4" y="` + f2(mid+4) + `" fill="#000000">` + esc(item(k.selected)) + `</text>`)
		drawDropDown(&b, k.box.w, k.box.h)
	case "List":
		b.WriteString(`<rect x="0.5" y="0.5" width="` + f2(w-1) + `" height="` + f2(h-1) + `" fill="#ffffff" stroke="#a6a6a6"/>`)
		for i := range k.items {
			y := float64(2 + 15*i)
			if y+15 > h {
				break
			}
			fill := "#000000"
			if i+1 == k.selected {
				b.WriteString(`<rect x="1" y="` + f2(y) + `" width="` + f2(w-2) + `" height="15" fill="#0078d7"/>`)
				fill = "#ffffff"
			}
			b.WriteString(`<text x="4" y="` + f2(y+12) + `" fill="` + fill + `">` + esc(k.items[i]) + `</text>`)
		}
	case "GBox":
		b.WriteString(`<rect x="0.5" y="7.5" width="` + f2(w-1) + `" height="` + f2(h-8) + `" fill="none" stroke="#a6a6a6"/>`)
		if k.label != "" {
			b.WriteString(`<rect x="6" y="0" width="` + f2(textWidth(k.label)+4) + `" height="14" fill="#ffffff"/><text x="8" y="11" fill="#000000">` + esc(k.label) + `</text>`)
		}
	case "Spin", "Scroll":
		b.WriteString(`<rect x="0.5" y="0.5" width="` + f2(w-1) + `" height="` + f2(h-1) + `" fill="#f0f0f0" stroke="#a6a6a6"/>`)
		if k.kind == "Spin" || h > w {
			b.WriteString(`<path d="M` + f2(w/2-4) + ` 9L` + f2(w/2+4) + ` 9L` + f2(w/2) + ` 4Z" fill="#404040"/><path d="M` + f2(w/2-4) + " " + f2(h-9) + `L` + f2(w/2+4) + " " + f2(h-9) + `L` + f2(w/2) + " " + f2(h-4) + `Z" fill="#404040"/>`)
		} else {
			b.WriteString(`<path d="M9 ` + f2(mid-4) + `L9 ` + f2(mid+4) + `L4 ` + f2(mid) + `Z" fill="#404040"/><path d="M` + f2(w-9) + " " + f2(mid-4) + `L` + f2(w-9) + " " + f2(mid+4) + `L` + f2(w-4) + " " + f2(mid) + `Z" fill="#404040"/>`)
		}
	case "EditBox":
		b.WriteString(`<rect x="0.5" y="0.5" width="` + f2(w-1) + `" height="` + f2(h-1) + `" fill="#ffffff" stroke="#7a7a7a"/>`)
	default:
		label(2)
	}
	b.WriteString("</svg>")
	return b.String()
}
