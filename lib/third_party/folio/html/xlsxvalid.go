package html

import "strings"

// xlsxMaxListCells bounds the cells a sheet's list validations mark.
const xlsxMaxListCells = 1 << 16

// listCells are the cells of the sheet at root, whose rows hold vals,
// that a list validation offers a drop-down of values in: those its
// dataValidations, and the extended ones (x14:dataValidations) of its
// extensions, cover with a list whose drop-down shows (showDropDown,
// despite its name, hides it).
func listCells(root *xnode, vals map[[2]int]xlsxValue) [][2]int {
	budget := xlsxMaxListCells
	var out [][2]int
	add := func(v *xnode, sqref string) {
		if v.at("type") != "list" || attrOn(v.at("showDropDown")) {
			return
		}
		out = append(out, sqrefCells(sqref, vals, &budget)...)
	}
	for _, v := range root.child("dataValidations").all("dataValidation") {
		add(v, v.at("sqref"))
	}
	for _, ext := range root.child("extLst").all("ext") {
		for _, v := range ext.child("dataValidations").all("dataValidation") {
			add(v, strings.TrimSpace(v.child("sqref").content()))
		}
	}
	return out
}

// xlsxDropDown is the most a drop-down button is wide and high, and a
// cell's text stays clear of it.
const xlsxDropDown = 15

// drawDropDown draws a drop-down button at the right edge of a w by h
// pixel cell, as Excel draws a list's or a filter's: a grey square with
// a dark arrow pointing down.
func drawDropDown(b *strings.Builder, w, h int) {
	side := min(h-2, xlsxDropDown, w-2)
	if side < 6 {
		return
	}
	x, y := float64(w-side-1), float64(float64(h-side)/2)
	s := float64(side)
	b.WriteString(`<rect x="` + f2(x) + `" y="` + f2(y) + `" width="` + f2(s) + `" height="` + f2(s) + `" fill="#f0f0f0" stroke="#a6a6a6" stroke-width="0.75"/>`)
	cx, cy, r := x+float64(s/2), y+float64(s/2), float64(s/4)
	b.WriteString(`<path d="M` + f2(cx-r) + " " + f2(cy-float64(r/2)) + "L" + f2(cx+r) + " " + f2(cy-float64(r/2)) + "L" + f2(cx) + " " + f2(cy+float64(r/2)) + `Z" fill="#404040"/>`)
}
