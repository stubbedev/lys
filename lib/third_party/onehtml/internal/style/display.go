package style

import "strings"

// display (CSS Display 3 §2): a keyword, or an outside/inside pair with an
// optional list-item flag, in any order. The computed value is reported in the
// short form browsers use: "block flow" is block, "inline flow-root" is
// inline-block, and so on (Display 3 §2.8, "legacy" keywords).

var displaySingles = map[string]bool{
	"none": true, "contents": true, "table-row-group": true, "table-header-group": true, "table-footer-group": true,
	"table-row": true, "table-cell": true, "table-column-group": true, "table-column": true, "table-caption": true,
	"ruby-base": true, "ruby-text": true, "ruby-base-container": true, "ruby-text-container": true,
	"-webkit-box": true, "-webkit-inline-box": true,
	// Grid 3: block-level and inline-level grid lanes containers.
	"grid-lanes": true, "inline-grid-lanes": true,
}

var displayLegacy = map[string][2]string{
	"inline-block": {"inline", "flow-root"}, "inline-table": {"inline", "table"},
	"inline-flex": {"inline", "flex"}, "inline-grid": {"inline", "grid"},
}

// displayValue computes display including blockification.
func (s *Style) displayValue(v value) (string, bool) {
	d, ok := s.displaySpecified(v)
	if !ok {
		return "", false
	}
	return s.blockify(d), true
}

// SpecifiedDisplay is the element's display as declared, in the short form
// the computed value uses, before blockification (Display 3 section 2.7): an
// inline-flex float reads "inline-flex" where the computed value is "flex".
func (s *Style) SpecifiedDisplay() string {
	r := s.resolve(pDisplay)
	switch r.kind {
	case resValue:
		if v, ok := s.effective(pDisplay, r.e); ok {
			if d, ok := s.displaySpecified(v); ok {
				return d
			}
		}
	case resInherit:
		if s.parent != nil {
			return s.parent.GetProp(pDisplay)
		}
	}
	return s.initialString(pDisplay)
}

// displaySpecified parses a display value into its short form, without
// blockifying it.
func (s *Style) displaySpecified(v value) (string, bool) {
	c := v.cursor()
	var words []string
	for !c.done() {
		id, ok := c.ident()
		if !ok {
			return "", false
		}
		words = append(words, id)
		if len(words) > 3 {
			return "", false
		}
	}
	if len(words) == 0 {
		return "", false
	}
	if len(words) == 1 {
		w := words[0]
		if displaySingles[w] {
			return w, true
		}
		if l, ok := displayLegacy[w]; ok {
			return shortDisplay(l[0], l[1], false), true
		}
		if w == "list-item" {
			return "list-item", true
		}
	}
	outside, inside, list := "", "", false
	for _, w := range words {
		switch w {
		case "block", "inline", "run-in":
			if outside != "" {
				return "", false
			}
			outside = w
		case "flow", "flow-root", "table", "flex", "grid", "grid-lanes", "ruby", "math":
			if inside != "" {
				return "", false
			}
			inside = w
		case "list-item":
			if list {
				return "", false
			}
			list = true
		default:
			return "", false
		}
	}
	if list && (inside != "" && inside != "flow" && inside != "flow-root" || outside == "run-in" && false) {
		return "", false
	}
	if outside == "" {
		outside = "block"
		if inside == "ruby" {
			outside = "inline"
		}
	}
	if inside == "" {
		inside = "flow"
	}
	return shortDisplay(outside, inside, list), true
}

func shortDisplay(outside, inside string, list bool) string {
	if list {
		out := ""
		if outside == "inline" || outside == "run-in" {
			out = outside + " "
		}
		if inside == "flow-root" {
			out += "flow-root "
		}
		return out + "list-item"
	}
	switch outside + " " + inside {
	case "block flow":
		return "block"
	case "inline flow":
		return "inline"
	case "block flow-root":
		return "flow-root"
	case "inline flow-root":
		return "inline-block"
	case "block table":
		return "table"
	case "inline table":
		return "inline-table"
	case "block flex":
		return "flex"
	case "inline flex":
		return "inline-flex"
	case "block grid":
		return "grid"
	case "block grid-lanes":
		return "grid-lanes"
	case "inline grid-lanes":
		return "inline-grid-lanes"
	case "inline grid":
		return "inline-grid"
	case "inline ruby":
		return "ruby"
	case "inline math":
		return "math"
	case "run-in flow":
		return "run-in"
	}
	return strings.TrimSpace(outside + " " + inside)
}

// blockify applies the computed-value rules of Display 3 §2.7: a floated or
// absolutely positioned element, the root element and the child of a flex or
// grid container have a block-level display; a table-internal box under a
// floated or positioned element does too.
func (s *Style) blockify(d string) string {
	if d == "none" || d == "contents" {
		return d
	}
	if !s.mustBlockify() {
		return d
	}
	switch d {
	case "inline", "inline-block", "run-in":
		return "block"
	case "inline-table":
		return "table"
	case "inline-flex":
		return "flex"
	case "inline-grid":
		return "grid"
	case "inline-grid-lanes":
		return "grid-lanes"
	case "inline list-item":
		return "list-item"
	case "table-row-group", "table-header-group", "table-footer-group", "table-row", "table-cell",
		"table-column-group", "table-column", "table-caption":
		return "block"
	case "ruby", "ruby-base", "ruby-text", "ruby-base-container", "ruby-text-container":
		return "block"
	}
	return d
}

func (s *Style) mustBlockify() bool {
	if s.parent == nil && s.root == s {
		return true
	}
	if pos := s.GetProp(pPosition); pos == "absolute" || pos == "fixed" {
		return true
	}
	if f := s.GetProp(pFloat); f != "" && f != "none" {
		return true
	}
	if s.parent != nil {
		switch s.parent.GetProp(pDisplay) {
		case "flex", "inline-flex", "grid", "inline-grid", "grid-lanes", "inline-grid-lanes":
			return true
		}
	}
	return false
}
