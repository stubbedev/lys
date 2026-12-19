package style

import (
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
)

// The grid-lanes shorthand (CSS Grid 3 drafts, the WPT "grid-lanes-shorthand"
// tests): the grid axis' track list, an optional area string naming its tracks,
// and the orientation, in any order, as
//
//	[ <string> ]? <track-list> || <'grid-lanes-direction'>
//
// The orientation says which of grid-template-columns and grid-template-rows
// holds the track list (columns for normal and column, rows for row), the
// other one reset to none, and an omitted orientation is column. The string
// names the tracks one by one, so with rows it becomes one area string per
// name.

// expandGridLanes expands the grid-lanes shorthand into its four longhands.
func expandGridLanes(p Prop, v value) ([]longval, bool) {
	t := v.t
	cs := components(v)
	if len(cs) == 0 {
		return nil, false
	}
	var areas []string
	var dir []string
	trackLo, trackHi := -1, -1 // component range of the track list
	last := ""                 // what the previous component was: "track", "dir" or "str"
	nStr, nDir := 0, 0
	for i := 0; i < len(cs); i++ {
		c := cs[i]
		switch {
		case t.Kind(c[0]) == css.String:
			nStr++
			if nStr > 1 {
				return nil, false
			}
			areas = strings.Fields(t.Value(c[0]))
			if len(areas) == 0 {
				return nil, false
			}
			last = "str"
		case t.Kind(c[0]) == css.Ident && isLanesDirWord(t.Value(c[0])):
			nDir++
			if nDir > 1 {
				return nil, false
			}
			j := i
			for j+1 < len(cs) && t.Kind(cs[j+1][0]) == css.Ident && isLanesDirWord(t.Value(cs[j+1][0])) {
				j++
			}
			for k := i; k <= j; k++ {
				dir = append(dir, asciiLower(t.Value(cs[k][0])))
			}
			i = j
			last = "dir"
		default:
			if trackLo >= 0 && last != "track" {
				return nil, false // the track list is not split
			}
			if trackLo < 0 {
				trackLo = i
			}
			trackHi = i + 1
			last = "track"
		}
	}
	dirText, ok := lanesDirection(dir)
	if !ok {
		return nil, false
	}
	var tracks string
	if trackLo >= 0 {
		first, lastC := cs[trackLo], cs[trackHi-1]
		tv := newValue(t, first[0], lastC[1])
		if !validLaneTracks(tv, cs[trackLo:trackHi]) {
			return nil, false
		}
		tracks = serializeTokens(t, first[0], lastC[1])
	}
	rows := len(dir) > 0 && dir[0] == "row"
	areaText := "none"
	if len(areas) > 0 {
		if rows {
			areaText = `"` + strings.Join(areas, `" "`) + `"`
		} else {
			areaText = `"` + strings.Join(areas, " ") + `"`
		}
	}
	if tracks == "" {
		tracks = "none"
	}
	cols, rws := tracks, "none"
	if rows {
		cols, rws = "none", tracks
	}
	mk := func(name, text string) longval {
		tv, _ := textValue(text)
		return longval{mustProp(name), tv}
	}
	return []longval{
		mk("grid-template-columns", cols), mk("grid-template-rows", rws),
		mk("grid-template-areas", areaText), mk("grid-lanes-direction", dirText),
	}, true
}

func isLanesDirWord(w string) bool {
	switch asciiLower(w) {
	case "normal", "row", "column", "fill-reverse", "track-reverse":
		return true
	}
	return false
}

// lanesDirection checks a run of direction words: normal alone, or row or
// column followed by fill-reverse and track-reverse, each at most once. No
// words at all is column.
func lanesDirection(ws []string) (string, bool) {
	switch {
	case len(ws) == 0:
		return "column", true
	case ws[0] == "normal":
		return "normal", len(ws) == 1
	case ws[0] != "row" && ws[0] != "column":
		return "", false
	}
	fill, track := false, false
	for _, w := range ws[1:] {
		switch {
		case w == "fill-reverse" && !fill:
			fill = true
		case w == "track-reverse" && !track:
			track = true
		default:
			return "", false
		}
	}
	return strings.Join(ws, " "), true
}

// validLaneTracks checks the components of a track list: none, or line names
// in brackets (never two blocks in a row, never empty), track sizes and
// repeat() with a count or auto-fill/auto-fit. Grid 1 §7.2.
func validLaneTracks(v value, cs [][2]int) bool {
	t := v.t
	if len(cs) == 1 && identIn(pieceValue(v, cs[0][0], cs[0][1]), "none") {
		return true
	}
	prevNames, tracks := false, 0
	for _, c := range cs {
		switch {
		case t.Kind(c[0]) == css.LBracket:
			if prevNames || !validLineNames(t, c[0]) {
				return false
			}
			prevNames = true
			continue
		case t.Kind(c[0]) == css.Function && asciiEq(t.Value(c[0]), "repeat"):
			if !validRepeat(v, c[0]) {
				return false
			}
		case validTrackSize(v, c[0], c[1]):
		default:
			return false
		}
		prevNames = false
		tracks++
	}
	return tracks > 0
}

// validLineNames: a bracketed, non-empty list of custom identifiers (not span,
// auto or a CSS-wide keyword).
func validLineNames(t *css.Tokens, i int) bool {
	lo, hi := t.Inner(i)
	n := 0
	for k := lo; k < hi; k++ {
		switch t.Kind(k) {
		case css.Whitespace:
		case css.Ident:
			id := asciiLower(t.Value(k))
			if id == "span" || id == "auto" || isCSSWide(id) {
				return false
			}
			n++
		default:
			return false
		}
	}
	return n > 0 && t.Closed(i)
}

func validRepeat(v value, i int) bool {
	t := v.t
	lo, hi := t.Inner(i)
	comma := -1
	for k := lo; k < hi; k = t.Next(k) {
		if t.Kind(k) == css.Comma {
			comma = k
			break
		}
	}
	if comma < 0 {
		return false
	}
	a, b := t.TrimWS(lo, comma)
	switch {
	case b == a+1 && t.Kind(a) == css.Ident:
		if id := asciiLower(t.Value(a)); id != "auto-fill" && id != "auto-fit" {
			return false
		}
	case b == a+1 && t.Kind(a) == css.Number && t.IsInteger(a) && t.Number(a) >= 1:
	default:
		return false
	}
	inner := newValue(t, comma+1, hi)
	cs := components(inner)
	prevNames, tracks := false, 0
	for _, c := range cs {
		switch {
		case t.Kind(c[0]) == css.LBracket:
			if prevNames || !validLineNames(t, c[0]) {
				return false
			}
			prevNames = true
		case validTrackSize(inner, c[0], c[1]):
			prevNames = false
			tracks++
		default:
			return false
		}
	}
	return tracks > 0
}

// validTrackSize: a length-percentage, a flexible length, auto, min-content,
// max-content, minmax() or fit-content().
func validTrackSize(v value, lo, hi int) bool {
	t := v.t
	if hi != t.Next(lo) {
		return false
	}
	switch t.Kind(lo) {
	case css.Ident:
		id := asciiLower(t.Value(lo))
		return id == "auto" || id == "min-content" || id == "max-content"
	case css.Dimension:
		if asciiEq(t.Unit(lo), "fr") {
			return t.Number(lo) >= 0
		}
	case css.Function:
		switch asciiLower(t.Value(lo)) {
		case "minmax":
			ilo, ihi := t.Inner(lo)
			var parts [][2]int
			t.SplitComma(ilo, ihi, func(a, b int) bool { parts = append(parts, [2]int{a, b}); return true })
			if len(parts) != 2 {
				return false
			}
			return trackBreadth(v, parts[0], false) && trackBreadth(v, parts[1], true)
		case "fit-content":
			ilo, ihi := t.Inner(lo)
			a, b := t.TrimWS(ilo, ihi)
			return a < b && t.Kind(a) != css.Ident && lengthPercentage(newValue(t, a, b))
		}
	}
	return lengthPercentage(pieceValue(v, lo, hi))
}

// trackBreadth: one side of minmax(); only the second may be flexible.
func trackBreadth(v value, r [2]int, flex bool) bool {
	a, b := v.t.TrimWS(r[0], r[1])
	if a >= b || v.t.Next(a) != b {
		return false
	}
	if v.t.Kind(a) == css.Dimension && asciiEq(v.t.Unit(a), "fr") {
		return flex && v.t.Number(a) >= 0
	}
	if v.t.Kind(a) == css.Function && asciiEq(v.t.Value(a), "minmax") {
		return false
	}
	return validTrackSize(v, a, b) && v.t.Kind(a) != css.Function || lengthPercentage(newValue(v.t, a, b))
}

// lengthPercentage: a non-negative length or percentage, calc() included.
func lengthPercentage(v value) bool { return accepts(mustProp("padding-left"), v) }

// lanesString serializes the grid-lanes shorthand from its longhands, as the
// WPT serialization tests expect: the area string (one name per track when
// the orientation is row), the track list of the orientation's axis, and the
// orientation. It is empty when the longhands cannot be written as one value.
func lanesString(rows, cols, areas, dir string) string {
	rowDir := strings.HasPrefix(dir, "row")
	tracks := cols
	if rowDir {
		tracks = rows
	}
	var parts []string
	if areas != "none" {
		var names []string
		strs := strings.Split(areas, `" "`)
		if !rowDir && len(strs) > 1 {
			return ""
		}
		for _, s := range strs {
			names = append(names, strings.Trim(s, `"`))
		}
		parts = append(parts, `"`+strings.Join(names, " ")+`"`)
	}
	if tracks != "none" {
		parts = append(parts, tracks)
	}
	return strings.Join(append(parts, dir), " ")
}
