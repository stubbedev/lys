package onerender

import (
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml"
)

// GridBreadthKind says what a [GridBreadth] holds.
type GridBreadthKind uint8

// The kinds of track breadth. The zero value is auto.
const (
	// GridAuto is the keyword auto.
	GridAuto GridBreadthKind = iota
	// GridLength is a length or percentage; Len holds it.
	GridLength
	// GridFlex is a flexible length; Fr holds the factor.
	GridFlex
	// GridMinContent and GridMaxContent are the intrinsic keywords.
	GridMinContent
	GridMaxContent
	// GridFitContent is fit-content(); Len holds its argument.
	GridFitContent
)

// GridBreadth is one sizing function of a grid track.
type GridBreadth struct {
	Kind GridBreadthKind
	Len  Length
	Fr   float64
}

// GridTrackSize is the minimum and maximum sizing functions of a track. A
// single length is minmax(length, length); auto is minmax(auto, auto); a
// flexible length is minmax(auto, <flex>); fit-content(x) is minmax(auto,
// fit-content(x)).
type GridTrackSize struct{ Min, Max GridBreadth }

// GridRepeat says how a [GridTrackPart] repeats.
type GridRepeat uint8

// The repeat modes of a part of a track list.
const (
	// GridRepeatNone is a part used once.
	GridRepeatNone GridRepeat = iota
	// GridRepeatCount is repeat(<integer>, ...).
	GridRepeatCount
	// GridRepeatAutoFill is repeat(auto-fill, ...).
	GridRepeatAutoFill
	// GridRepeatAutoFit is repeat(auto-fit, ...).
	GridRepeatAutoFit
)

// GridTrackPart is a run of tracks of a track list, possibly repeated.
// Names[i] holds the line names before track i and Names[len(Tracks)] the
// names after the last track.
type GridTrackPart struct {
	Repeat GridRepeat
	Count  int
	Tracks []GridTrackSize
	Names  [][]string
}

// GridTemplate is a grid-template-columns or grid-template-rows value. No
// parts means none. A subgrid keeps only line names: SubNames lists the names
// of each line in order and, when SubAutoAt is not negative, SubAuto holds
// the line names of an auto-fill repeat that stands at that index.
type GridTemplate struct {
	Parts      []GridTrackPart
	Subgrid    bool
	SubNames   [][]string
	SubAuto    [][]string
	SubAutoAt  int
	hasSubAuto bool
}

// GridLineKind says what a [GridLine] holds.
type GridLineKind uint8

// The kinds of grid line reference. The zero value is auto.
const (
	GridLineAuto GridLineKind = iota
	// GridLineNumber is an integer, optionally with a name: Num and Name.
	GridLineNumber
	// GridLineName is a bare name.
	GridLineName
	// GridLineSpan is span with a count (Num, at least 1) and optional name.
	GridLineSpan
)

// GridLine is a grid-row-start, grid-row-end, grid-column-start or
// grid-column-end value.
type GridLine struct {
	Kind GridLineKind
	Num  int
	Name string
}

// GridStyle holds the grid container and grid item properties of a style.
// The zero value is the initial value of every property.
type GridStyle struct {
	// Columns, Rows and Areas are grid-template-columns, grid-template-rows
	// and grid-template-areas. A malformed areas value is dropped.
	Columns, Rows GridTemplate
	Areas         GridAreas
	// AutoColumns and AutoRows are grid-auto-columns and grid-auto-rows; an
	// empty list is a single auto track.
	AutoColumns, AutoRows []GridTrackSize
	// FlowColumn is grid-auto-flow: column; Dense is its dense keyword.
	FlowColumn, Dense bool
	// ColStart, ColEnd, RowStart and RowEnd place an item.
	ColStart, ColEnd, RowStart, RowEnd GridLine
	// Order is the order property.
	Order int
	// JustifyItems, AlignItems, JustifySelf and AlignSelf align items in
	// their grid areas; JustifyContent and AlignContent align the tracks.
	JustifyItems, AlignItems, JustifySelf, AlignSelf, JustifyContent, AlignContent Alignment
	// RowGap and ColumnGap are the gutters; auto stands for normal.
	RowGap, ColumnGap Length
	// Lanes marks a grid lanes container (display: grid-lanes or
	// inline-grid-lanes, CSS Grid 3). LanesAxis picks the grid axis: 0 from the
	// templates, 1 rows, 2 columns. TrackReverse lays the tracks out from the
	// end of the grid axis, FillReverse stacks items from the end of the
	// stacking axis, LanesDense is grid-lanes-pack: dense.
	Lanes                     bool
	LanesAxis                 uint8
	TrackReverse, FillReverse bool
	LanesDense                bool
	// FlowTolerance is flow-tolerance (fit-tolerance): a length or percentage,
	// or auto for normal; FlowInfinite is the keyword infinite.
	FlowTolerance Length
	FlowInfinite  bool
}

// GridAreas is a parsed grid-template-areas value.
type GridAreas struct {
	Rows, Cols int
	Areas      []GridArea
}

// GridArea is a named rectangle of grid-template-areas, in zero-based track
// indices: rows [Row0, Row1) and columns [Col0, Col1).
type GridArea struct {
	Name                   string
	Row0, Row1, Col0, Col1 int
}

// IsGridContainer reports whether the display makes a grid container.
func (s *Style) IsGridContainer() bool {
	return s.Display == DisplayGrid || s.Display == DisplayInlineGrid
}

// maxGridTracks bounds the tracks of one axis, explicit and implicit, as
// browsers do.
const maxGridTracks = 10000

// gridToken is a piece of a grid value: a bracketed name list, a quoted
// string, a function call or a plain word.
func gridTokens(s string) []string {
	var out []string
	i := 0
	for i < len(s) {
		c := s[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		case c == '/' || c == ',':
			out = append(out, string(c))
			i++
		case c == '[':
			j := strings.IndexByte(s[i:], ']')
			if j < 0 {
				out = append(out, s[i:])
				return out
			}
			out = append(out, s[i:i+j+1])
			i += j + 1
		case c == '"' || c == '\'':
			j := strings.IndexByte(s[i+1:], c)
			if j < 0 {
				out = append(out, s[i:])
				return out
			}
			out = append(out, s[i:i+j+2])
			i += j + 2
		default:
			j := i
			depth := 0
			for j < len(s) {
				d := s[j]
				if d == '(' {
					depth++
				} else if d == ')' {
					depth--
					if depth <= 0 {
						j++
						break
					}
				} else if depth == 0 && (d == ' ' || d == '\t' || d == '\n' || d == '/' || d == ',' || d == '[') {
					break
				}
				j++
			}
			out = append(out, s[i:j])
			i = j
		}
	}
	return out
}

func isNameList(t string) bool { return len(t) >= 2 && t[0] == '[' && t[len(t)-1] == ']' }

func parseNameList(t string) []string {
	f := strings.Fields(t[1 : len(t)-1])
	for _, n := range f {
		switch asciiLower(n) {
		case "span", "auto", "inherit", "initial", "unset", "default":
			return nil
		}
	}
	return f
}

// parseGridBreadth reads one sizing function; minOK is false where a flexible
// length is not allowed.
func parseGridBreadth(t string, flexOK bool) (GridBreadth, bool) {
	t = asciiLower(strings.TrimSpace(t))
	switch t {
	case "auto":
		return GridBreadth{}, true
	case "min-content":
		return GridBreadth{Kind: GridMinContent}, true
	case "max-content":
		return GridBreadth{Kind: GridMaxContent}, true
	}
	if strings.HasSuffix(t, "fr") {
		v, err := strconv.ParseFloat(t[:len(t)-2], 64)
		if err != nil || v < 0 || !flexOK {
			return GridBreadth{}, false
		}
		return GridBreadth{Kind: GridFlex, Fr: v}, true
	}
	l, ok := ParseLength(t)
	if !ok || !l.IsLengthPercentage() {
		return GridBreadth{}, false
	}
	if l.Kind == LengthPx && l.Px < 0 || l.Kind == LengthPercent && l.Pct < 0 {
		return GridBreadth{}, false
	}
	return GridBreadth{Kind: GridLength, Len: l}, true
}

// parseGridTrackSize reads <track-size>: a breadth, minmax() or
// fit-content().
func parseGridTrackSize(t string) (GridTrackSize, bool) {
	lt := asciiLower(strings.TrimSpace(t))
	switch {
	case strings.HasPrefix(lt, "minmax(") && strings.HasSuffix(lt, ")"):
		parts := splitTopCommas(lt[7 : len(lt)-1])
		if len(parts) != 2 {
			return GridTrackSize{}, false
		}
		mn, ok1 := parseGridBreadth(parts[0], false)
		mx, ok2 := parseGridBreadth(parts[1], true)
		if !ok1 || !ok2 {
			return GridTrackSize{}, false
		}
		return GridTrackSize{mn, mx}, true
	case strings.HasPrefix(lt, "fit-content(") && strings.HasSuffix(lt, ")"):
		a, ok := ParseLength(lt[12 : len(lt)-1])
		if !ok || !a.IsLengthPercentage() {
			return GridTrackSize{}, false
		}
		return GridTrackSize{Max: GridBreadth{Kind: GridFitContent, Len: a}}, true
	}
	b, ok := parseGridBreadth(lt, true)
	if !ok {
		return GridTrackSize{}, false
	}
	if b.Kind == GridFlex {
		return GridTrackSize{Max: b}, true
	}
	return GridTrackSize{b, b}, true
}

func (b GridBreadth) fixed() bool { return b.Kind == GridLength }

// fixedSize reports whether a track is a <fixed-size>: at least one fixed
// breadth.
func (t GridTrackSize) fixedSize() bool {
	return t.Min.fixed() || t.Max.fixed()
}

// parseTrackList reads a grid-template-columns or -rows value. ok is false
// for a malformed value, which a browser drops.
func parseTrackList(s string) (GridTemplate, bool) { return parseTrackListIn(s, false) }

// parseTrackListIn is parseTrackList for a grid lanes container when lanes is
// set: auto repeats may then hold intrinsic tracks (CSS Grid 3 section
// 3.1.1).
func parseTrackListIn(s string, lanes bool) (GridTemplate, bool) {
	s = strings.TrimSpace(s)
	t := GridTemplate{SubAutoAt: -1}
	if s == "" || asciiLower(s) == "none" {
		return t, true
	}
	toks := gridTokens(s)
	if len(toks) > 0 && asciiLower(toks[0]) == "subgrid" {
		return parseSubgridList(toks[1:])
	}
	var pending []string
	var part *GridTrackPart // the current run of plain tracks
	hasAuto := false
	flush := func() {
		if part != nil {
			part.Names = append(part.Names, pending)
			pending = nil
			t.Parts = append(t.Parts, *part)
			part = nil
		}
	}
	nTracks := 0
	for _, tk := range toks {
		switch {
		case isNameList(tk):
			names := parseNameList(tk)
			if names == nil && strings.TrimSpace(tk[1:len(tk)-1]) != "" {
				return GridTemplate{SubAutoAt: -1}, false
			}
			pending = append(pending, names...)
		case strings.HasPrefix(asciiLower(tk), "repeat(") && strings.HasSuffix(tk, ")"):
			lead := pending
			pending = nil
			flush()
			if len(lead) > 0 {
				// Names before a repeat sit on its first line only, not on the
				// first line of every repetition: they get a part of their own.
				t.Parts = append(t.Parts, GridTrackPart{Names: [][]string{lead}})
			}
			rp, ok := parseRepeat(tk[7:len(tk)-1], nil, lanes)
			if !ok {
				return GridTemplate{SubAutoAt: -1}, false
			}
			if rp.Repeat == GridRepeatAutoFill || rp.Repeat == GridRepeatAutoFit {
				if hasAuto {
					return GridTemplate{SubAutoAt: -1}, false
				}
				hasAuto = true
			}
			nTracks += len(rp.Tracks) * maxInt(rp.Count, 1)
			t.Parts = append(t.Parts, rp)
		default:
			ts, ok := parseGridTrackSize(tk)
			if !ok {
				return GridTemplate{SubAutoAt: -1}, false
			}
			if part == nil {
				part = &GridTrackPart{}
			}
			part.Names = append(part.Names, pending)
			pending = nil
			part.Tracks = append(part.Tracks, ts)
			nTracks++
		}
	}
	flush()
	if len(pending) > 0 {
		// Trailing names after a repeat belong to its last line.
		t.Parts = append(t.Parts, GridTrackPart{Names: [][]string{pending}})
	}
	if hasAuto {
		// An auto repeat needs every other track to be fixed-size.
		for _, p := range t.Parts {
			if p.Repeat == GridRepeatAutoFill || p.Repeat == GridRepeatAutoFit {
				continue
			}
			for _, tr := range p.Tracks {
				if !tr.fixedSize() {
					return GridTemplate{SubAutoAt: -1}, false
				}
			}
		}
	}
	_ = nTracks
	return t, true
}

func parseRepeat(args string, lead []string, lanes bool) (GridTrackPart, bool) {
	parts := splitTopCommas(args)
	if len(parts) != 2 {
		return GridTrackPart{}, false
	}
	var p GridTrackPart
	switch c := asciiLower(strings.TrimSpace(parts[0])); c {
	case "auto-fill":
		p.Repeat = GridRepeatAutoFill
	case "auto-fit":
		p.Repeat = GridRepeatAutoFit
	default:
		n, err := strconv.Atoi(c)
		if err != nil || n < 1 {
			return GridTrackPart{}, false
		}
		if n > maxGridTracks {
			n = maxGridTracks
		}
		p.Repeat, p.Count = GridRepeatCount, n
	}
	var pending = append([]string(nil), lead...)
	for _, tk := range gridTokens(parts[1]) {
		if isNameList(tk) {
			names := parseNameList(tk)
			if names == nil && strings.TrimSpace(tk[1:len(tk)-1]) != "" {
				return GridTrackPart{}, false
			}
			pending = append(pending, names...)
			continue
		}
		ts, ok := parseGridTrackSize(tk)
		if !ok {
			return GridTrackPart{}, false
		}
		if p.Repeat != GridRepeatCount && !ts.fixedSize() && !lanes {
			return GridTrackPart{}, false
		}
		p.Names = append(p.Names, pending)
		pending = nil
		p.Tracks = append(p.Tracks, ts)
	}
	if len(p.Tracks) == 0 {
		return GridTrackPart{}, false
	}
	p.Names = append(p.Names, pending)
	// The lead names were moved into the repeat's first line above; the
	// caller clears them.
	return p, true
}

func parseSubgridList(toks []string) (GridTemplate, bool) {
	t := GridTemplate{Subgrid: true, SubAutoAt: -1}
	for _, tk := range toks {
		switch {
		case isNameList(tk):
			names := parseNameList(tk)
			if names == nil && strings.TrimSpace(tk[1:len(tk)-1]) != "" {
				return GridTemplate{SubAutoAt: -1}, false
			}
			t.SubNames = append(t.SubNames, names)
		case strings.HasPrefix(asciiLower(tk), "repeat(") && strings.HasSuffix(tk, ")"):
			parts := splitTopCommas(tk[7 : len(tk)-1])
			if len(parts) != 2 {
				return GridTemplate{SubAutoAt: -1}, false
			}
			var lines [][]string
			for _, nt := range gridTokens(parts[1]) {
				if !isNameList(nt) {
					return GridTemplate{SubAutoAt: -1}, false
				}
				lines = append(lines, parseNameList(nt))
			}
			if len(lines) == 0 {
				return GridTemplate{SubAutoAt: -1}, false
			}
			switch c := asciiLower(strings.TrimSpace(parts[0])); c {
			case "auto-fill":
				if t.hasSubAuto {
					return GridTemplate{SubAutoAt: -1}, false
				}
				t.hasSubAuto, t.SubAutoAt, t.SubAuto = true, len(t.SubNames), lines
			default:
				n, err := strconv.Atoi(c)
				if err != nil || n < 1 {
					return GridTemplate{SubAutoAt: -1}, false
				}
				for i := 0; i < n && len(t.SubNames) < maxGridTracks; i++ {
					t.SubNames = append(t.SubNames, lines...)
				}
			}
		default:
			return GridTemplate{SubAutoAt: -1}, false
		}
	}
	return t, true
}

// parseAutoTracks reads grid-auto-columns or -rows.
func parseAutoTracks(s string) []GridTrackSize {
	var out []GridTrackSize
	for _, tk := range gridTokens(s) {
		ts, ok := parseGridTrackSize(tk)
		if !ok {
			return nil
		}
		out = append(out, ts)
	}
	return out
}

// parseGridAreas reads grid-template-areas (CSS Grid 2 section 7.3): every
// row needs the same number of cells and each named area must be a
// rectangle, or the whole value is dropped.
func parseGridAreas(s string) (GridAreas, bool) {
	s = strings.TrimSpace(s)
	if s == "" || asciiLower(s) == "none" {
		return GridAreas{}, true
	}
	var rows [][]string
	for _, tk := range gridTokens(s) {
		if len(tk) < 2 || tk[0] != '"' && tk[0] != '\'' {
			return GridAreas{}, false
		}
		cells := strings.Fields(tk[1 : len(tk)-1])
		if len(cells) == 0 || len(rows) >= maxGridTracks || len(cells) > maxGridTracks {
			return GridAreas{}, false
		}
		if len(rows) > 0 && len(cells) != len(rows[0]) {
			return GridAreas{}, false
		}
		rows = append(rows, cells)
	}
	if len(rows) == 0 {
		return GridAreas{}, false
	}
	out := GridAreas{Rows: len(rows), Cols: len(rows[0])}
	idx := map[string]int{}
	count := map[string]int{}
	for r, cells := range rows {
		for c, name := range cells {
			if strings.Trim(name, ".") == "" {
				continue
			}
			count[name]++
			i, ok := idx[name]
			if !ok {
				idx[name] = len(out.Areas)
				out.Areas = append(out.Areas, GridArea{Name: name, Row0: r, Row1: r + 1, Col0: c, Col1: c + 1})
				continue
			}
			a := &out.Areas[i]
			a.Row1 = r + 1
			if c < a.Col0 {
				a.Col0 = c
			}
			if c+1 > a.Col1 {
				a.Col1 = c + 1
			}
		}
	}
	for _, a := range out.Areas {
		if (a.Row1-a.Row0)*(a.Col1-a.Col0) != count[a.Name] {
			return GridAreas{}, false
		}
		for r := a.Row0; r < a.Row1; r++ {
			for c := a.Col0; c < a.Col1; c++ {
				if rows[r][c] != a.Name {
					return GridAreas{}, false
				}
			}
		}
	}
	return out, true
}

// parseGridLine reads one grid line value (CSS Grid 2 section 8.3).
func parseGridLine(s string) GridLine {
	toks := strings.Fields(s)
	if len(toks) == 0 || len(toks) > 3 {
		return GridLine{}
	}
	var span bool
	var num int
	var hasNum bool
	var name string
	for _, tk := range toks {
		lt := asciiLower(tk)
		switch {
		case lt == "span":
			if span {
				return GridLine{}
			}
			span = true
		case lt == "auto":
			if len(toks) != 1 {
				return GridLine{}
			}
			return GridLine{}
		default:
			if n, err := strconv.Atoi(tk); err == nil {
				if hasNum || n == 0 {
					return GridLine{}
				}
				hasNum, num = true, n
			} else if isGridIdent(tk) {
				if name != "" {
					return GridLine{}
				}
				switch lt {
				case "inherit", "initial", "unset", "default":
					return GridLine{}
				}
				name = tk
			} else {
				return GridLine{}
			}
		}
	}
	switch {
	case span:
		if hasNum && num < 0 || !hasNum && name == "" {
			return GridLine{}
		}
		if !hasNum {
			num = 1
		}
		if num > maxGridTracks {
			num = maxGridTracks
		}
		return GridLine{Kind: GridLineSpan, Num: num, Name: name}
	case hasNum:
		if num > maxGridTracks {
			num = maxGridTracks
		} else if num < -maxGridTracks {
			num = -maxGridTracks
		}
		return GridLine{Kind: GridLineNumber, Num: num, Name: name}
	case name != "":
		return GridLine{Kind: GridLineName, Name: name}
	}
	return GridLine{}
}

// parseGridAlign reads an alignment value. kind selects the property group:
// 'i' for align-items and the block-axis self property, 'j' for the
// inline-axis ones (which also take left and right), 'c' for the content
// properties, 's' for self properties (which also take auto).
func parseGridAlign(s string, inline bool, content bool, self bool) (Alignment, bool) {
	f := strings.Fields(asciiLower(s))
	if len(f) == 0 {
		return Alignment{}, false
	}
	var a Alignment
	switch {
	case len(f) == 2 && (f[0] == "safe" || f[0] == "unsafe"):
		a.Safe, a.Unsafe = f[0] == "safe", f[0] == "unsafe"
		f = f[1:]
		// "safe normal" and "unsafe normal" are accepted on self properties:
		// with position-area, normal resolves to a position that the overflow
		// keyword then governs (CSS Anchor Positioning 1 section 4.1).
		if f[0] == "normal" && self {
			return Alignment{Kind: AlignNormal, Safe: a.Safe, Unsafe: a.Unsafe}, true
		}
		if f[0] == "normal" || f[0] == "stretch" || f[0] == "baseline" || f[0] == "auto" || strings.HasPrefix(f[0], "space-") {
			return Alignment{}, false
		}
	case len(f) == 2 && (f[0] == "first" || f[0] == "last") && f[1] == "baseline":
		if f[0] == "last" {
			return Alignment{Kind: AlignLastBaseline}, true
		}
		return Alignment{Kind: AlignBaseline}, true
	case len(f) != 1:
		return Alignment{}, false
	}
	switch f[0] {
	case "normal":
		a.Kind = AlignNormal
	case "auto":
		if !self {
			return Alignment{}, false
		}
		a.Kind = AlignAuto
	case "stretch":
		a.Kind = AlignStretch
	case "start", "flex-start":
		a.Kind = AlignStart
		a.FlexKw = f[0] == "flex-start"
	case "end", "flex-end":
		a.Kind = AlignEnd
		a.FlexKw = f[0] == "flex-end"
	case "flow-start":
		a.Kind = AlignFlowStart
	case "flow-end":
		a.Kind = AlignFlowEnd
	case "self-start":
		a.Kind = AlignSelfStart
	case "self-end":
		a.Kind = AlignSelfEnd
	case "center":
		a.Kind = AlignCenter
	case "anchor-center":
		// Self-alignment only. Outside absolute positioning, and without a
		// default anchor, it behaves as center (CSS Anchor Positioning 1
		// section 4.2); the style demotes it where that applies.
		if !self {
			return Alignment{}, false
		}
		a.Kind = AlignAnchorCenter
	case "left", "right":
		if !inline {
			return Alignment{}, false
		}
		a.Kind = AlignLeft
		if f[0] == "right" {
			a.Kind = AlignRight
		}
	case "baseline":
		a.Kind = AlignBaseline
	case "last-baseline":
		a.Kind = AlignLastBaseline
	case "space-between", "space-around", "space-evenly":
		if !content {
			return Alignment{}, false
		}
		a.Kind = map[string]AlignKind{"space-between": AlignSpaceBetween, "space-around": AlignSpaceAround, "space-evenly": AlignSpaceEvenly}[f[0]]
	default:
		return Alignment{}, false
	}
	return a, true
}

func parseGridGap(s string, u unitCtx) Length {
	s = strings.TrimSpace(s)
	if s == "" || asciiLower(s) == "normal" {
		return Length{}
	}
	l, ok := ParseLength(pxify(s, u, true))
	if !ok || !l.IsLengthPercentage() || l.Kind == LengthPx && l.Px < 0 || l.Kind == LengthPercent && l.Pct < 0 {
		return Length{}
	}
	return l
}

// gridRaw is the grid properties as text, before parsing; shorthands are
// applied to it in cascade order.
type gridRaw struct {
	rows, cols, areas, autoRows, autoCols, autoFlow string
	rowGap, colGap                                  string
}

func (g *gridRaw) apply(name, value string) {
	value = strings.TrimSpace(value)
	switch name {
	case "grid-template-rows":
		g.rows = value
	case "grid-template-columns":
		g.cols = value
	case "grid-template-areas":
		g.areas = value
	case "grid-auto-rows":
		g.autoRows = value
	case "grid-auto-columns":
		g.autoCols = value
	case "grid-auto-flow":
		g.autoFlow = value
	case "row-gap":
		g.rowGap = value
	case "column-gap":
		g.colGap = value
	case "gap":
		f := splitTokens(value)
		switch len(f) {
		case 1:
			g.rowGap, g.colGap = f[0], f[0]
		case 2:
			g.rowGap, g.colGap = f[0], f[1]
		}
	case "grid-template":
		g.applyTemplate(value)
	case "grid":
		g.applyGrid(value)
	}
}

// applyTemplate expands the grid-template shorthand (CSS Grid 2 section
// 7.4). An unparsable value leaves everything as it was.
func (g *gridRaw) applyTemplate(v string) {
	if asciiLower(v) == "none" {
		g.rows, g.cols, g.areas = "none", "none", "none"
		return
	}
	toks := gridTokens(v)
	hasString := false
	for _, t := range toks {
		if len(t) > 0 && (t[0] == '"' || t[0] == '\'') {
			hasString = true
		}
	}
	slash := -1
	for i, t := range toks {
		if t == "/" {
			slash = i
			break
		}
	}
	if !hasString {
		if slash < 0 {
			return
		}
		rows := strings.Join(toks[:slash], " ")
		cols := strings.Join(toks[slash+1:], " ")
		if _, ok := parseTrackList(rows); !ok {
			return
		}
		if _, ok := parseTrackList(cols); !ok {
			return
		}
		g.rows, g.cols, g.areas = rows, cols, "none"
		return
	}
	head := toks
	cols := "none"
	if slash >= 0 {
		head = toks[:slash]
		cols = strings.Join(toks[slash+1:], " ")
		if _, ok := parseTrackList(cols); !ok {
			return
		}
	}
	var rowToks, areas []string
	needSize := false
	for _, t := range head {
		switch {
		case t[0] == '"' || t[0] == '\'':
			if needSize {
				rowToks = append(rowToks, "auto")
			}
			areas = append(areas, t)
			needSize = true
		case isNameList(t):
			if needSize {
				rowToks = append(rowToks, "auto")
				needSize = false
			}
			rowToks = append(rowToks, t)
		default:
			if !needSize {
				return // a size with no string to belong to
			}
			rowToks = append(rowToks, t)
			needSize = false
		}
	}
	if needSize {
		rowToks = append(rowToks, "auto")
	}
	rows := strings.Join(rowToks, " ")
	if _, ok := parseTrackList(rows); !ok {
		return
	}
	if _, ok := parseGridAreas(strings.Join(areas, " ")); !ok {
		return
	}
	g.rows, g.cols, g.areas = rows, cols, strings.Join(areas, " ")
}

// applyGrid expands the grid shorthand (CSS Grid 2 section 7.8): it resets
// every explicit and implicit grid property.
func (g *gridRaw) applyGrid(v string) {
	toks := gridTokens(v)
	slash := -1
	for i, t := range toks {
		if t == "/" {
			slash = i
			break
		}
	}
	leadAuto := parseAutoFlowPrefix
	reset := gridRaw{rows: "none", cols: "none", areas: "none", autoRows: "auto", autoCols: "auto", autoFlow: "row", rowGap: g.rowGap, colGap: g.colGap}
	if slash >= 0 {
		left, right := toks[:slashIndex(toks)], toks[slash+1:]
		if ok, dense, rest := leadAuto(left); ok {
			// auto-flow [dense] <auto-rows>? / <template-columns>
			next := reset
			next.autoFlow = "row"
			if dense {
				next.autoFlow = "row dense"
			}
			if len(rest) > 0 {
				next.autoRows = strings.Join(rest, " ")
			}
			next.cols = strings.Join(right, " ")
			if validGridParts(next) {
				*g = next
			}
			return
		}
		if ok, dense, rest := leadAuto(right); ok {
			// <template-rows> / auto-flow [dense] <auto-columns>?
			next := reset
			next.autoFlow = "column"
			if dense {
				next.autoFlow = "column dense"
			}
			if len(rest) > 0 {
				next.autoCols = strings.Join(rest, " ")
			}
			next.rows = strings.Join(left, " ")
			if validGridParts(next) {
				*g = next
			}
			return
		}
	}
	t := *g
	t.applyTemplate(v)
	if t != *g || asciiLower(strings.TrimSpace(v)) == "none" {
		next := reset
		next.rows, next.cols, next.areas = t.rows, t.cols, t.areas
		*g = next
	}
}

func slashIndex(toks []string) int {
	for i, t := range toks {
		if t == "/" {
			return i
		}
	}
	return len(toks)
}

func validGridParts(g gridRaw) bool {
	if _, ok := parseTrackList(g.rows); !ok {
		return false
	}
	if _, ok := parseTrackList(g.cols); !ok {
		return false
	}
	return len(parseAutoTracks(g.autoRows)) > 0 && len(parseAutoTracks(g.autoCols)) > 0
}

// gridDeclared lists the grid declarations that apply to an element in
// order: the matched rules in the order the cascade gives them, then the
// style attribute. The cascade keeps the grid shorthands as text without
// setting their longhands, so the order is the only way to know which of a
// shorthand and a longhand declared later wins.
func gridDeclared(styles *onehtml.Styles, n onehtml.Node) []declaration {
	return declaredWhere(styles, n, func(name string) bool {
		return name == "gap" || name == "row-gap" || name == "column-gap" || name == "grid" || name == "grid-template" || strings.HasPrefix(name, "grid-template-") || strings.HasPrefix(name, "grid-auto-")
	})
}

// declaredWhere lists the declarations of an element, in order, whose name
// keep accepts.
func declaredWhere(styles *onehtml.Styles, n onehtml.Node, keep func(string) bool) []declaration {
	var out []declaration
	for _, r := range styles.MatchedRules(n) {
		for _, d := range r.Declarations {
			if name := asciiLower(d.Name); keep(name) {
				out = append(out, declaration{name, stripImportant(d.Value)})
			}
		}
	}
	if a, has := n.Attribute("style"); has {
		for _, d := range splitDeclarations(a.Value()) {
			if keep(d.name) {
				out = append(out, declaration{d.name, stripImportant(d.value)})
			}
		}
	}
	return out
}

// parseGridStyle fills the grid properties of st from the cascade.
func parseGridStyle(st *Style, cs *onehtml.ComputedStyle, styles *onehtml.Styles, n onehtml.Node, u unitCtx) {
	get := cs.Get
	raw := gridRaw{rows: get("grid-template-rows"), cols: get("grid-template-columns"), areas: get("grid-template-areas"),
		autoRows: get("grid-auto-rows"), autoCols: get("grid-auto-columns"), autoFlow: get("grid-auto-flow")}
	raw.rowGap, raw.colGap = get("row-gap"), get("column-gap")
	if st.IsGridContainer() {
		// The cascade keeps the grid and grid-template shorthands as text
		// without setting their longhands, so their declaration order
		// decides which of a shorthand and a longhand declared later wins.
		hasShort := get("grid") != "" || get("grid-template") != ""
		if hasShort {
			raw = gridRaw{rows: "none", cols: "none", areas: "none", autoRows: "auto", autoCols: "auto", autoFlow: "row", rowGap: raw.rowGap, colGap: raw.colGap}
		}
		var decls []declaration
		if styles != nil {
			decls = gridDeclared(styles, n)
		}
		for _, d := range decls {
			if hasShort {
				// Font-relative lengths are resolved before the shorthand is
				// validated, as the longhands are.
				raw.apply(d.name, pxify(d.value, u, true))
			}
		}
	}
	g := &st.Grid
	if st.IsGridContainer() {
		lanes := isLanesDisplay(asciiLower(trimSpace(get("display"))))
		if t, ok := parseTrackListIn(pxify(raw.cols, u, true), lanes); ok {
			g.Columns = t
		}
		if t, ok := parseTrackListIn(pxify(raw.rows, u, true), lanes); ok {
			g.Rows = t
		}
		if a, ok := parseGridAreas(raw.areas); ok {
			g.Areas = a
		}
		g.AutoColumns = parseAutoTracks(pxify(raw.autoCols, u, true))
		g.AutoRows = parseAutoTracks(pxify(raw.autoRows, u, true))
		for _, w := range strings.Fields(asciiLower(raw.autoFlow)) {
			switch w {
			case "column":
				g.FlowColumn = true
			case "dense":
				g.Dense = true
			}
		}
		parseLanes(g, get, u)
		g.RowGap = parseGridGap(raw.rowGap, u)
		g.ColumnGap = parseGridGap(raw.colGap, u)
		if a, ok := parseGridAlign(get("justify-content"), true, true, false); ok {
			g.JustifyContent = a
		}
		if a, ok := parseGridAlign(get("align-content"), false, true, false); ok {
			g.AlignContent = a
		}
		if a, ok := parseGridAlign(get("justify-items"), true, false, false); ok {
			g.JustifyItems = a
		}
		if a, ok := parseGridAlign(get("align-items"), false, false, false); ok {
			g.AlignItems = a
		}
	}
	for _, f := range [...]struct {
		name string
		dst  *GridLine
	}{{"grid-row-start", &g.RowStart}, {"grid-row-end", &g.RowEnd}, {"grid-column-start", &g.ColStart}, {"grid-column-end", &g.ColEnd}} {
		*f.dst = parseGridLine(get(f.name))
	}
	if !st.IsGridContainer() {
		// A block container keeps justify-items for the boxes it places
		// statically (CSS Position 3 section 4.1).
		if a, ok := parseGridAlign(get("justify-items"), true, false, false); ok {
			g.JustifyItems = a
		}
	}
	g.JustifySelf = Alignment{Kind: AlignAuto}
	g.AlignSelf = Alignment{Kind: AlignAuto}
	if a, ok := parseGridAlign(get("justify-self"), true, false, true); ok {
		g.JustifySelf = a
	}
	if a, ok := parseGridAlign(get("align-self"), false, false, true); ok {
		g.AlignSelf = a
	}
	if st.Position != PositionAbsolute && st.Position != PositionFixed {
		g.JustifySelf, g.AlignSelf = demoteAnchorCenter(g.JustifySelf), demoteAnchorCenter(g.AlignSelf)
	}
	if v, err := strconv.Atoi(strings.TrimSpace(get("order"))); err == nil {
		g.Order = v
	}
}

// parseAutoFlowPrefix reads a leading auto-flow keyword with an optional
// dense, in either order, and returns what follows.
func parseAutoFlowPrefix(ts []string) (ok, dense bool, rest []string) {
	i := 0
	for ; i < len(ts) && i < 2; i++ {
		switch asciiLower(ts[i]) {
		case "auto-flow":
			if ok {
				return false, false, nil
			}
			ok = true
		case "dense":
			if dense {
				return false, false, nil
			}
			dense = true
		default:
			return ok, dense, ts[i:]
		}
	}
	return ok, dense, ts[i:]
}

// isLanesDisplay reports whether a computed display value makes a grid lanes
// container.
func isLanesDisplay(s string) bool {
	switch s {
	case "grid-lanes", "block grid-lanes", "inline-grid-lanes", "inline grid-lanes", "grid-lanes inline", "grid-lanes block":
		return true
	}
	return false
}

// parseLanes reads the grid lanes properties of a container: the display
// value, grid-lanes-direction, grid-lanes-pack and the placement tolerance
// (CSS Grid 3 sections 2.3 and 4.2). Invalid values keep the initial one.
func parseLanes(g *GridStyle, get func(string) string, u unitCtx) {
	if !isLanesDisplay(asciiLower(trimSpace(get("display")))) {
		return
	}
	g.Lanes = true
	var axis uint8
	var trev, frev, ok bool = false, false, true
	for _, w := range strings.Fields(asciiLower(get("grid-lanes-direction"))) {
		switch w {
		case "row":
			axis = 1
		case "column":
			axis = 2
		case "track-reverse":
			trev = true
		case "fill-reverse":
			frev = true
		case "normal":
		default:
			ok = false
		}
	}
	if ok {
		g.LanesAxis, g.TrackReverse, g.FillReverse = axis, trev, frev
	}
	g.LanesDense = asciiLower(trimSpace(get("grid-lanes-pack"))) == "dense"
	t := trimSpace(get("flow-tolerance"))
	if t == "" || asciiLower(t) == "normal" {
		t = trimSpace(get("fit-tolerance"))
	}
	switch asciiLower(t) {
	case "", "normal":
		return
	case "infinite":
		g.FlowInfinite = true
		return
	}
	if l, ok := ParseLength(pxify(t, u, true)); ok && l.IsLengthPercentage() && !(l.Kind == LengthPx && l.Px < 0) {
		g.FlowTolerance = l
	}
}
