package html

import (
	"strconv"
	"strings"
)

// xlsxMaxLinked bounds the cells a sheet's hyperlinks cover, its
// ranges written out cell by cell.
const xlsxMaxLinked = 1 << 16

// xlsxSheetRef is one sheet of a workbook: what it is called, its part
// and the page it becomes.
type xlsxSheetRef struct {
	name, part, path string
}

// readSheets lists the workbook's sheets, at most xlsxMaxSheet, and
// learns their pages by name and the names the workbook defines; a
// hidden sheet, which Excel does not show, is left out.
func (c *xlsx) readSheets(root *xnode) []xlsxSheetRef {
	var refs []xlsxSheetRef
	for i, s := range root.child("sheets").all("sheet") {
		if i >= xlsxMaxSheet {
			break
		}
		if st := s.at("state"); st == "hidden" || st == "veryHidden" {
			continue
		}
		part := c.o.target("xl/workbook.xml", s.rel("id"))
		if part == "" || !c.o.has(part) {
			continue
		}
		name := s.at("name")
		if name == "" {
			name = "Sheet " + strconv.Itoa(i+1)
		}
		ref := xlsxSheetRef{name: name, part: part, path: "sheet" + strconv.Itoa(i+1) + ".xhtml"}
		refs = append(refs, ref)
		c.paths[strings.ToLower(name)] = ref.path
	}
	for _, n := range root.child("definedNames").all("definedName") {
		if n.at("localSheetId") == "" {
			c.names[strings.ToLower(n.at("name"))] = strings.TrimSpace(n.text)
		}
	}
	return refs
}

// sheetLinks is where each cell of a sheet's hyperlinks leads, the
// sheet at part showing as the page path: out of the workbook through
// a relationship, to a place in it by location, or both, a location
// then being the address's fragment.
func (c *xlsx) sheetLinks(part, path string, root *xnode) map[[2]int]string {
	links := map[[2]int]string{}
	for _, h := range root.child("hyperlinks").all("hyperlink") {
		href := c.o.external(part, h.rel("id"))
		loc := h.at("location")
		switch {
		case href != "" && loc != "":
			href += "#" + loc
		case href == "" && loc != "":
			href = c.place(loc, path)
		}
		if href == "" {
			continue
		}
		from, to, _ := strings.Cut(h.at("ref"), ":")
		if to == "" {
			to = from
		}
		x0, y0 := cellRef(strings.ReplaceAll(from, "$", ""))
		x1, y1 := cellRef(strings.ReplaceAll(to, "$", ""))
		if x0 < 0 || x1 < x0 || y1 < y0 {
			continue
		}
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				if len(links) >= xlsxMaxLinked {
					return links
				}
				if _, ok := links[[2]int{x, y}]; !ok {
					links[[2]int{x, y}] = href
				}
			}
		}
	}
	return links
}

// place is the address of a place in the workbook a location names, as
// a hyperlink's location or a HYPERLINK formula's "#" target writes it:
// a cell or range of a sheet (Sheet2!A1, 'My sheet'!$B$3:$C$4), of the
// sheet at path (A1), or a name the workbook defines. It is the row of
// the sheet's page the place starts in, the page itself for a place in
// a row the sheet holds nothing in, and "" for a sheet the workbook
// does not have.
func (c *xlsx) place(loc, path string) string {
	loc = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(loc), "#"))
	if ref, ok := c.names[strings.ToLower(loc)]; ok {
		loc = ref
	}
	sheet, ref, qualified := xlsxCutSheet(loc)
	if qualified {
		p, ok := c.paths[strings.ToLower(sheet)]
		if !ok {
			return ""
		}
		path = p
	}
	first, _, _ := strings.Cut(ref, ":")
	if _, row := cellRef(strings.ReplaceAll(first, "$", "")); row > 0 {
		return path + "#" + xlsxRowID(row)
	}
	return path
}

// xlsxCutSheet splits a reference into the sheet it names, unquoted,
// and the cells, reporting whether it names one.
func xlsxCutSheet(ref string) (sheet, cells string, ok bool) {
	if strings.HasPrefix(ref, "'") {
		var b strings.Builder
		for i := 1; i < len(ref); i++ {
			if ref[i] != '\'' {
				b.WriteByte(ref[i])
				continue
			}
			if i+1 < len(ref) && ref[i+1] == '\'' {
				b.WriteByte('\'')
				i++
				continue
			}
			if i+1 < len(ref) && ref[i+1] == '!' {
				return b.String(), ref[i+2:], true
			}
			return "", ref, false
		}
		return "", ref, false
	}
	if i := strings.LastIndexByte(ref, '!'); i >= 0 {
		return ref[:i], ref[i+1:], true
	}
	return "", ref, false
}

// xlsxRowID is the id the row numbered row (from one) carries on its
// sheet's page.
func xlsxRowID(row int) string { return "r" + strconv.Itoa(row) }

// formulaLink is where a cell whose formula is a HYPERLINK leads, its
// first argument a text the formula writes out; "" for any other cell,
// and for a target the formula computes.
func (c *xlsx) formulaLink(cell *xnode, path string) string {
	f := cell.child("f")
	if f == nil {
		return ""
	}
	src := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(f.text), "="))
	src = strings.TrimPrefix(src, "_xlfn.")
	const fn = "HYPERLINK("
	if len(src) < len(fn) || !strings.EqualFold(src[:len(fn)], fn) {
		return ""
	}
	target, ok := xlsxStringArg(strings.TrimSpace(src[len(fn):]))
	switch {
	case !ok || target == "":
		return ""
	case strings.HasPrefix(target, "#"):
		return c.place(target, path)
	}
	return target
}

// xlsxStringArg is the text a formula's argument at the head of s
// writes as a literal, its doubled quotes made single, reporting
// whether it is one.
func xlsxStringArg(s string) (string, bool) {
	if !strings.HasPrefix(s, `"`) {
		return "", false
	}
	var b strings.Builder
	for i := 1; i < len(s); i++ {
		if s[i] != '"' {
			b.WriteByte(s[i])
			continue
		}
		if i+1 < len(s) && s[i+1] == '"' {
			b.WriteByte('"')
			i++
			continue
		}
		if rest := strings.TrimSpace(s[i+1:]); strings.HasPrefix(rest, ",") || strings.HasPrefix(rest, ")") {
			return b.String(), true
		}
		return "", false
	}
	return "", false
}
