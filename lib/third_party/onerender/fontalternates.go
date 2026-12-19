package onerender

import (
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml"
	"github.com/stubbedev/lys/lib/third_party/onehtml/css"
)

// featureValue is one named value of an @font-feature-values block.
type featureValue struct {
	vals []int
	rank int // cascade layer order; unlayered rules rank highest
	seq  int
}

// ffvKey names a feature value: the family (ASCII-folded), the block kind
// (stylistic, styleset, ...) and the author's name for it.
func ffvKey(family, kind, name string) string {
	return asciiLower(family) + "\x00" + kind + "\x00" + name
}

// ffvKinds are the feature-value blocks CSS Fonts 4 section 6.8.1 defines.
var ffvKinds = map[string]bool{"stylistic": true, "styleset": true, "character-variant": true, "swash": true, "ornaments": true, "annotation": true}

// layerOrder numbers the cascade layers of the document's sheets by first
// mention, which is the order they stack in (CSS Cascade 5 section 6.4).
type layerOrder map[string]int

func (lo layerOrder) note(path string) {
	for i := 0; i <= len(path); i++ {
		if i == len(path) || path[i] == '.' {
			if _, ok := lo[path[:i]]; !ok && i > 0 {
				lo[path[:i]] = len(lo)
			}
		}
	}
}

// layerNames lists the layer names a "@layer a, b" prelude names.
func layerNames(sel string) []string {
	var out []string
	for _, n := range strings.Split(strings.TrimPrefix(sel, "@layer"), ",") {
		if n = trimSpace(n); n != "" {
			out = append(out, n)
		}
	}
	return out
}

// rankOf is the stacking rank of the rules inside the given at-rule chain:
// the innermost layer's position, or the top when no layer encloses them.
func (lo layerOrder) rankOf(chain []string) int {
	rank := 1 << 30
	for _, a := range chain {
		if strings.HasPrefix(a, "@layer ") {
			if names := layerNames(a); len(names) == 1 {
				lo.note(names[0])
				rank = lo[names[0]]
			}
		}
	}
	return rank
}

// addFeatureValues reads one rule of a sheet that belongs to
// @font-feature-values: the block rule itself is skipped, and each kind block
// inside it adds its names for every family the prelude lists. It reports
// whether the rule was one.
func (fs *fontSet) addFeatureValues(r onehtml.Rule, env css.Environment, lo layerOrder) bool {
	sel := r.Selector()
	if strings.HasPrefix(sel, "@font-feature-values ") || sel == "@font-feature-values" {
		return true
	}
	if !strings.HasPrefix(sel, "@") || !ffvKinds[sel[1:]] {
		return false
	}
	chain := r.AtRules()
	if len(chain) == 0 || !strings.HasPrefix(chain[len(chain)-1], "@font-feature-values ") {
		return false
	}
	if !atRulesApply(chain[:len(chain)-1], env) {
		return true
	}
	var fams []string
	for _, part := range splitTop(trimSpace(chain[len(chain)-1][len("@font-feature-values "):])) {
		if fam, ok := parseFaceFamily(trimSpace(part)); ok {
			fams = append(fams, fam)
		}
	}
	rank := lo.rankOf(chain[:len(chain)-1])
	kind := sel[1:]
	for d := range r.Declarations() {
		var vals []int
		ok := true
		for _, w := range splitTokens(trimSpace(d.Value)) {
			n, err := strconv.Atoi(w)
			if err != nil || n < 0 {
				ok = false
				break
			}
			vals = append(vals, n)
		}
		if !ok || len(vals) == 0 || (kind != "styleset" && kind != "character-variant" && len(vals) != 1) {
			continue
		}
		for _, f := range fams {
			if len(fs.ffv) >= 4096 {
				return true
			}
			k := ffvKey(f, kind, cssUnescape(d.Name))
			if old, have := fs.ffv[k]; have && old.rank > rank {
				continue
			}
			if fs.ffv == nil {
				fs.ffv = map[string]featureValue{}
			}
			fs.ffvSeq++
			fs.ffv[k] = featureValue{vals: vals, rank: rank, seq: fs.ffvSeq}
		}
	}
	return true
}

// alternateFeatures turns a font-variant-alternates value into OpenType
// features (CSS Fonts 4 section 6.8): names the font's feature-value blocks
// do not define are ignored.
func (fs *fontSet) alternateFeatures(value, family string) []FontFeature {
	var out []FontFeature
	add := func(tag string, v int) { out = append(out, FontFeature{tag, uint32(v)}) }
	for _, term := range splitAlternates(value) {
		name, args, isFn := term, "", false
		if i := strings.IndexByte(term, '('); i > 0 && term[len(term)-1] == ')' {
			name, args, isFn = asciiLower(term[:i]), term[i+1:len(term)-1], true
		}
		if !isFn {
			if asciiLower(name) == "historical-forms" {
				add("hist", 1)
			}
			continue
		}
		var names []string
		for _, a := range strings.Split(args, ",") {
			names = append(names, cssUnescape(trimSpace(a)))
		}
		lookup := func(kind, n string) []int {
			if fs == nil {
				return nil
			}
			return fs.ffv[ffvKey(family, kind, n)].vals
		}
		switch name {
		case "stylistic":
			if v := lookup("stylistic", names[0]); len(v) > 0 {
				add("salt", v[0])
			}
		case "swash":
			if v := lookup("swash", names[0]); len(v) > 0 {
				add("swsh", v[0])
				add("cswh", v[0])
			}
		case "ornaments":
			if v := lookup("ornaments", names[0]); len(v) > 0 {
				add("ornm", v[0])
			}
		case "annotation":
			if v := lookup("annotation", names[0]); len(v) > 0 {
				add("nalt", v[0])
			}
		case "styleset":
			for _, n := range names {
				for _, v := range lookup("styleset", n) {
					if v >= 1 && v <= 20 {
						add("ss"+twoDigits(v), 1)
					}
				}
			}
		case "character-variant":
			for _, n := range names {
				if v := lookup("character-variant", n); len(v) > 0 && v[0] >= 1 && v[0] <= 99 {
					val := 1
					if len(v) > 1 {
						val = v[1]
					}
					add("cv"+twoDigits(v[0]), val)
				}
			}
		}
	}
	return out
}

func twoDigits(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

// splitAlternates splits a font-variant-alternates value into its terms,
// keeping each function call whole.
func splitAlternates(s string) []string {
	var out []string
	depth, start := 0, -1
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '(':
			depth++
		case c == ')':
			if depth > 0 {
				depth--
			}
		case (c == ' ' || c == '\t' || c == '\n') && depth == 0:
			if start >= 0 {
				out = append(out, s[start:i])
				start = -1
			}
			continue
		}
		if start < 0 {
			start = i
		}
	}
	if start >= 0 {
		out = append(out, s[start:])
	}
	return out
}

// alternatesValue reads font-variant-alternates, which may also arrive
// inside the font-variant shorthand; "" is normal.
func alternatesValue(get func(string) string) string {
	v := trimSpace(get("font-variant-alternates"))
	if v == "" || v == "normal" {
		var keep []string
		for _, t := range splitAlternates(get("font-variant")) {
			l := asciiLower(t)
			if l == "historical-forms" || strings.HasPrefix(l, "stylistic(") || strings.HasPrefix(l, "styleset(") ||
				strings.HasPrefix(l, "character-variant(") || strings.HasPrefix(l, "swash(") ||
				strings.HasPrefix(l, "ornaments(") || strings.HasPrefix(l, "annotation(") {
				keep = append(keep, t)
			}
		}
		return strings.Join(keep, " ")
	}
	return v
}
