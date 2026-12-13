package html

import (
	"strconv"
	"strings"
)

// The limits a sheet's slicers are read within: how many slicers it
// draws, and how many items each holds.
const (
	xlsxMaxSlicers     = 1 << 8
	xlsxMaxSlicerItems = 1 << 10
)

// xlsxSlicer is a slicer on a sheet, drawn from its cache: its caption
// and whether it is hidden, its items in their order, how many columns
// its buttons take and how tall they are in pixels, the first item it
// shows, whether items with no data are greyed, and its style's name.
type xlsxSlicer struct {
	caption                   string
	captionHidden, greyNoData bool
	items                     []slicerItem
	columns, start            int
	rowHeight                 float64
	style                     string
}

// slicerItem is an item of a slicer: its name, whether it is selected
// (the slicer filters to it), and whether the data holds none of it.
type slicerItem struct {
	name             string
	selected, noData bool
}

// sheetSlicers are the slicers of the sheet at part by their names:
// those its slicer parts hold whose caches the workbook keeps as a
// pivot table's (tabular), each item named by its pivot cache's field.
func (c *xlsx) sheetSlicers(part string) map[string]xlsxSlicer {
	parts := c.o.targetsOfType(part, "/slicer")
	if len(parts) == 0 {
		return nil
	}
	caches := map[string]*xnode{}
	for _, p := range c.o.targetsOfType("xl/workbook.xml", "/slicerCache") {
		if n, err := c.o.part(p); err == nil {
			caches[n.at("name")] = n
		}
	}
	out := map[string]xlsxSlicer{}
	for _, p := range parts {
		root, err := c.o.part(p)
		if err != nil {
			continue
		}
		for _, sl := range root.all("slicer") {
			if len(out) >= xlsxMaxSlicers {
				return out
			}
			cache, ok := caches[sl.at("cache")]
			if !ok {
				continue
			}
			items, grey, ok := c.slicerItems(cache)
			if !ok {
				continue
			}
			s := xlsxSlicer{caption: sl.at("caption"), items: items, columns: 1, rowHeight: 241300.0 / emuPerPixel, greyNoData: grey,
				style: sl.at("style"), captionHidden: sl.at("showCaption") == "0" || sl.at("showCaption") == "false"}
			if s.caption == "" {
				s.caption = sl.at("name")
			}
			if n, err := strconv.Atoi(sl.at("columnCount")); err == nil && n > 0 {
				s.columns = min(n, 1<<6)
			}
			if n, err := strconv.ParseInt(sl.at("rowHeight"), 10, 64); err == nil && n > 0 {
				s.rowHeight = float64(min(n, 1<<24)) / emuPerPixel
			}
			if n, err := strconv.Atoi(sl.at("startItem")); err == nil && n > 0 {
				s.start = min(n, len(items))
			}
			out[sl.at("name")] = s
		}
	}
	return out
}

// slicerItems are the items of the slicer cache cache, kept as a pivot
// table's (tabular): in its order, each named by the shared item of its
// source field in the pivot cache whose Office 2010 id it names, its
// selection and whether it has data; and whether items with no data
// are greyed (the cache's crossFilter, unless none). False for a cache
// kept otherwise (OLAP, a table's) or naming no pivot cache the
// workbook has.
func (c *xlsx) slicerItems(cache *xnode) ([]slicerItem, bool, bool) {
	tab := cache.child("data").child("tabular")
	if tab == nil {
		return nil, false, false
	}
	names, ok := c.pivotFieldItems(tab.at("pivotCacheId"), cache.at("sourceName"))
	if !ok {
		return nil, false, false
	}
	var out []slicerItem
	for _, i := range tab.child("items").all("i") {
		if len(out) >= xlsxMaxSlicerItems {
			break
		}
		x, err := strconv.Atoi(i.at("x"))
		if err != nil || x < 0 || x >= len(names) {
			continue
		}
		out = append(out, slicerItem{name: names[x], selected: attrOn(i.at("s")), noData: attrOn(i.at("nd"))})
	}
	return out, tab.at("crossFilter") != "none", true
}

// pivotFieldItems are the names of the shared items of the field named
// field in the workbook's pivot cache whose Office 2010 id
// (x14:pivotCacheDefinition's pivotCacheId) is id: a string, number,
// error or date as it is written, a logical as TRUE or FALSE, a missing
// item as (blank); false for no such cache or field.
func (c *xlsx) pivotFieldItems(id, field string) ([]string, bool) {
	for _, p := range c.o.targetsOfType("xl/workbook.xml", "/pivotCacheDefinition") {
		def, err := c.o.part(p)
		if err != nil || findChild(def, "pivotCacheDefinition", 0).at("pivotCacheId") != id {
			continue
		}
		for _, f := range def.child("cacheFields").all("cacheField") {
			if f.at("name") != field {
				continue
			}
			var names []string
			for _, it := range f.child("sharedItems").children() {
				if len(names) >= xlsxMaxSlicerItems {
					break
				}
				names = append(names, sharedItemName(it))
			}
			return names, true
		}
		return nil, false
	}
	return nil, false
}

// sharedItemName is how a pivot cache's shared item reads.
func sharedItemName(it *xnode) string {
	switch it.name {
	case "m":
		return "(blank)"
	case "b":
		if attrOn(it.at("v")) {
			return "TRUE"
		}
		return "FALSE"
	case "d":
		return strings.TrimSuffix(it.at("v"), "T00:00:00")
	}
	return it.at("v")
}

// slicerColors are the colours a slicer style draws with: its frame's
// fill and line, its caption's, and its items' fill, line and text,
// selected or not, and the text of those with no data.
type slicerColors struct {
	back, frame, caption                  string
	onFill, onLine, onText                string
	offFill, offLine, offText, noDataText string
}

// slicerColorsOf are the colours of the built-in slicer style named
// name, in theme th: Light 1 to 6 and Dark 1 to 6 over the six accents,
// Other 1 and 2 over the second dark colour and the first; the first
// light style for a name that is none of them, a workbook's own style
// among them.
func slicerColorsOf(name string, th ooxmlTheme) slicerColors {
	kind, n := "Light", 1
	for _, k := range []string{"Light", "Dark", "Other"} {
		if rest, ok := strings.CutPrefix(name, "SlicerStyle"+k); ok {
			if v, err := strconv.Atoi(rest); err == nil && v >= 1 && v <= 6 && (k != "Other" || v <= 2) {
				kind, n = k, v
			}
		}
	}
	base := th.colors["accent"+strconv.Itoa(n)]
	if kind == "Other" {
		base = th.colors[[...]string{"dk2", "dk1"}[n-1]]
	}
	if kind == "Dark" {
		return slicerColors{back: tinted(base, -0.5), frame: tinted(base, -0.5), caption: "#ffffff",
			onFill: base, onLine: tinted(base, 0.4), onText: "#ffffff",
			offFill: tinted(base, -0.25), offLine: tinted(base, -0.25), offText: "#ffffff", noDataText: tinted(base, 0.2)}
	}
	return slicerColors{back: "#ffffff", frame: tinted(base, 0.4), caption: "#000000",
		onFill: tinted(base, 0.6), onLine: tinted(base, 0.4), onText: "#000000",
		offFill: "#ffffff", offLine: "#d9d9d9", offText: "#000000", noDataText: "#bfbfbf"}
}

// svg is the slicer drawn at box's size in its style, in theme th, as
// Excel draws it: its caption over its items' buttons, from the first
// it shows, across its columns and down while they fit, those selected
// filled, those with no data greyed where the cache says so.
func (s xlsxSlicer) svg(th ooxmlTheme, box xlsxBox) string {
	col := slicerColorsOf(s.style, th)
	w, h := float64(box.w), float64(box.h)
	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="` + f2(w) + `" height="` + f2(h) + `" viewBox="0 0 ` + f2(w) + " " + f2(h) +
		`" font-family="Calibri, sans-serif" font-size="14">`)
	b.WriteString(`<rect x="0.5" y="0.5" width="` + f2(w-1) + `" height="` + f2(h-1) + `" fill="` + col.back + `" stroke="` + col.frame + `"/>`)
	const pad, gap, captionH = 6.0, 4.0, 30.0
	top := pad
	if !s.captionHidden {
		b.WriteString(`<text x="` + f2(pad+2) + `" y="20" fill="` + col.caption + `">` + esc(s.caption) + `</text>`)
		top = captionH
	}
	cols := float64(s.columns)
	bw := (w - 2*pad - float64(gap*(cols-1))) / cols
	if bw <= 0 {
		b.WriteString("</svg>")
		return b.String()
	}
	for i, it := range s.items[s.start:] {
		x := pad + float64(float64(i%s.columns)*(bw+gap))
		y := top + float64(float64(i/s.columns)*(s.rowHeight+gap))
		if y+s.rowHeight > h-pad {
			break
		}
		fill, line, text := col.offFill, col.offLine, col.offText
		if it.selected {
			fill, line, text = col.onFill, col.onLine, col.onText
		}
		if it.noData && s.greyNoData {
			text = col.noDataText
		}
		b.WriteString(`<svg x="` + f2(x) + `" y="` + f2(y) + `" width="` + f2(bw) + `" height="` + f2(s.rowHeight) + `">` +
			`<rect x="0.5" y="0.5" width="` + f2(bw-1) + `" height="` + f2(s.rowHeight-1) + `" rx="2" fill="` + fill + `" stroke="` + line + `"/>` +
			`<text x="6" y="` + f2(float64(s.rowHeight/2)+5) + `" fill="` + text + `">` + esc(it.name) + `</text></svg>`)
	}
	b.WriteString("</svg>")
	return b.String()
}
