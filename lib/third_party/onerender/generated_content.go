package onerender

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// contentKind is the kind of one item of a content value.
type contentKind uint8

const (
	contentString contentKind = iota
	contentCounter
	contentCounters
	contentAttr
	contentOpenQuote
	contentCloseQuote
	contentNoOpenQuote
	contentNoCloseQuote
	contentURL
	contentTargetCounter
	contentTargetCounters
	contentTargetText
	contentLeader
)

// contentItem is one component of a content value (CSS Generated Content 3
// section 2).
type contentItem struct {
	kind  contentKind
	s     string // string value, counter name, attribute name or url
	sep   string // counters() separator
	style string // counter style name
	fb    string // attr(): the text of a string fallback, empty for any other fallback
	ref   string // target-counter, target-counters and target-text: the link, as written
	name  string // target-counter(s): the counter name
	// set holds the options of an image-set(): url is s of the first and the
	// one drawn is chosen for the display.
	set []BgImage
}

// contentNamesReservedCounter reports whether a content value calls counter()
// or counters() with a name that is not a valid <counter-name>: the CSS-wide
// keywords and none (CSS Lists 3 section 4). Such a value is invalid, so the
// declaration is ignored and content stays normal.
func contentNamesReservedCounter(s string) bool {
	l := asciiLower(s)
	for _, fn := range [2]string{"counter(", "counters("} {
		for from := 0; ; {
			k := strings.Index(l[from:], fn)
			if k < 0 {
				break
			}
			k += from + len(fn)
			from = k
			if k-len(fn) > 0 && isCSSIdentChar(l[k-len(fn)-1]) {
				continue // the tail of a longer name such as target-counter(
			}
			end := k
			for end < len(l) && l[end] != ',' && l[end] != ')' {
				end++
			}
			switch trimSpace(l[k:end]) {
			case "none", "inherit", "initial", "unset", "revert", "revert-layer", "default":
				return true
			}
		}
	}
	return false
}

func isCSSIdentChar(c byte) bool {
	return c == '-' || c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// parseContent reads a computed content value into its items. ok is false
// for none, normal and values it cannot read. The alternative text after a
// slash is dropped.
func parseContent(s string) (items []contentItem, ok bool) {
	s = trimSpace(s)
	if s == "" || s == "none" || s == "normal" {
		return nil, false
	}
	i := 0
	for i < len(s) {
		for i < len(s) && isCSSSpace(s[i]) {
			i++
		}
		if i >= len(s) {
			break
		}
		c := s[i]
		switch {
		case c == '"' || c == '\'':
			str, n, good := readCSSString(s[i:])
			if !good {
				return nil, false
			}
			items = append(items, contentItem{kind: contentString, s: str})
			i += n
		case c == '/':
			// Alternative text: everything after the slash.
			return items, true
		default:
			j := i
			for j < len(s) && s[j] != '(' && !isCSSSpace(s[j]) && s[j] != '"' && s[j] != '\'' {
				j++
			}
			name := asciiLower(s[i:j])
			if j < len(s) && s[j] == '(' {
				end := matchParen(s, j)
				if end < 0 {
					return nil, false
				}
				args := contentSplitArgs(s[j+1 : end])
				i = end + 1
				switch name {
				case "counter":
					if len(args) < 1 {
						return nil, false
					}
					it := contentItem{kind: contentCounter, s: trimSpace(args[0]), style: "decimal"}
					if len(args) > 1 {
						it.style = trimSpace(args[1])
					}
					items = append(items, it)
				case "counters":
					if len(args) < 2 {
						return nil, false
					}
					sep, _, good := readCSSString(trimSpace(args[1]))
					if !good {
						return nil, false
					}
					it := contentItem{kind: contentCounters, s: trimSpace(args[0]), sep: sep, style: "decimal"}
					if len(args) > 2 {
						it.style = trimSpace(args[2])
					}
					items = append(items, it)
				case "attr":
					if len(args) < 1 {
						return nil, false
					}
					a := trimSpace(args[0])
					if k := strings.IndexByte(a, ' '); k >= 0 {
						a = a[:k]
					}
					it := contentItem{kind: contentAttr, s: a}
					if len(args) > 1 {
						// CSS Values 5 section 7.1: a missing attribute takes the
						// fallback; one that is not a string stands for the empty
						// string here.
						if str, _, good := readCSSString(trimSpace(args[1])); good {
							it.fb = str
						}
					}
					items = append(items, it)
				case "target-counter", "target-counters", "target-text":
					// CSS Generated Content for Paged Media 3 section 4.
					need := map[string]int{"target-counter": 2, "target-counters": 3, "target-text": 1}[name]
					if len(args) < need {
						return nil, false
					}
					it := contentItem{ref: trimSpace(args[0]), style: "decimal"}
					switch name {
					case "target-counter":
						it.kind, it.name = contentTargetCounter, trimSpace(args[1])
						if len(args) > 2 {
							it.style = trimSpace(args[2])
						}
					case "target-counters":
						it.kind, it.name = contentTargetCounters, trimSpace(args[1])
						sep, _, good := readCSSString(trimSpace(args[2]))
						if !good {
							return nil, false
						}
						it.sep = sep
						if len(args) > 3 {
							it.style = trimSpace(args[3])
						}
					default:
						it.kind = contentTargetText
						if len(args) > 1 {
							it.name = asciiLower(trimSpace(args[1]))
						}
					}
					items = append(items, it)
				case "leader":
					// CSS Generated Content for Paged Media 3 section 3.
					pat := " "
					if len(args) >= 1 {
						a := trimSpace(args[0])
						if str, _, good := readCSSString(a); good {
							pat = str
						} else {
							switch asciiLower(a) {
							case "dotted":
								pat = "."
							case "solid":
								pat = "_"
							case "space":
								pat = " "
							default:
								return nil, false
							}
						}
					}
					items = append(items, contentItem{kind: contentLeader, s: pat})
				case "url":
					u := trimSpace(s[j+1 : end])
					if len(u) > 0 && (u[0] == '"' || u[0] == '\'') {
						if str, _, good := readCSSString(u); good {
							u = str
						}
					}
					items = append(items, contentItem{kind: contentURL, s: u})
				case "image-set", "-webkit-image-set":
					// CSS Images 4 section 2.4; an option that is not a url or
					// has no readable type is left out.
					var set []BgImage
					for _, alt := range paintSplit(s[j+1:end], ',') {
						im, good := parseImageSetOption(alt, Color{})
						if !good {
							return nil, false
						}
						if im.URL != "" {
							set = append(set, im)
						}
					}
					if len(set) == 0 {
						return nil, false
					}
					items = append(items, contentItem{kind: contentURL, s: set[0].URL, set: set})
				default:
					return nil, false
				}
				continue
			}
			i = j
			switch name {
			case "open-quote":
				items = append(items, contentItem{kind: contentOpenQuote})
			case "close-quote":
				items = append(items, contentItem{kind: contentCloseQuote})
			case "no-open-quote":
				items = append(items, contentItem{kind: contentNoOpenQuote})
			case "no-close-quote":
				items = append(items, contentItem{kind: contentNoCloseQuote})
			default:
				return nil, false
			}
		}
	}
	return items, true
}

func isCSSSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' }

// matchParen returns the index of the parenthesis closing the one at i, or
// -1; strings inside are skipped.
func matchParen(s string, i int) int {
	depth := 0
	for k := i; k < len(s); k++ {
		switch s[k] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return k
			}
		case '"', '\'':
			_, n, ok := readCSSString(s[k:])
			if !ok {
				return -1
			}
			k += n - 1
		}
	}
	return -1
}

// splitArgs splits function arguments at top-level commas.
func contentSplitArgs(s string) []string {
	var out []string
	depth, start := 0, 0
	for k := 0; k < len(s); k++ {
		switch s[k] {
		case '(':
			depth++
		case ')':
			depth--
		case '"', '\'':
			if _, n, ok := readCSSString(s[k:]); ok {
				k += n - 1
			}
		case ',':
			if depth == 0 {
				out = append(out, s[start:k])
				start = k + 1
			}
		}
	}
	return append(out, s[start:])
}

// readCSSString reads a quoted CSS string at the start of s and returns its
// value and the number of bytes it spans (CSS Syntax 3 section 4.3.5:
// escapes are a backslash followed by up to six hex digits and one optional
// white space, or any other character taken literally; an escaped newline
// continues the string).
func readCSSString(s string) (val string, n int, ok bool) {
	if len(s) == 0 || (s[0] != '"' && s[0] != '\'') {
		return "", 0, false
	}
	q := s[0]
	var b strings.Builder
	for i := 1; i < len(s); i++ {
		c := s[i]
		switch {
		case c == q:
			return b.String(), i + 1, true
		case c == '\\':
			i++
			if i >= len(s) {
				return b.String(), i, true
			}
			if s[i] == '\n' {
				continue
			}
			if hexVal(s[i]) >= 0 {
				v, k := 0, 0
				for k < 6 && i < len(s) && hexVal(s[i]) >= 0 {
					v = v*16 + hexVal(s[i])
					i++
					k++
				}
				if i < len(s) && isCSSSpace(s[i]) {
					i++
				}
				i--
				if v == 0 || v > 0x10FFFF || (v >= 0xD800 && v <= 0xDFFF) {
					v = 0xFFFD
				}
				b.WriteRune(rune(v))
				continue
			}
			r, sz := utf8.DecodeRuneInString(s[i:])
			b.WriteRune(r)
			i += sz - 1
		default:
			b.WriteByte(c)
		}
	}
	return b.String(), len(s), false
}

func hexVal(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return -1
}

// quotePair is one level of quotation marks.
type quotePair struct{ open, close string }

// parseQuotes reads a computed quotes value. none is true for the keyword
// none; auto is true for auto (the language's marks).
func parseQuotes(s string) (pairs []quotePair, none, auto bool) {
	s = trimSpace(s)
	switch s {
	case "none":
		return nil, true, false
	case "auto", "":
		return nil, false, true
	}
	var strs []string
	for i := 0; i < len(s); {
		for i < len(s) && isCSSSpace(s[i]) {
			i++
		}
		if i >= len(s) {
			break
		}
		v, n, ok := readCSSString(s[i:])
		if !ok {
			return nil, false, true
		}
		strs = append(strs, v)
		i += n
	}
	for i := 0; i+1 < len(strs); i += 2 {
		pairs = append(pairs, quotePair{strs[i], strs[i+1]})
	}
	if len(pairs) == 0 {
		return nil, false, true
	}
	return pairs, false, false
}

// defaultQuotes returns the quotation marks of quotes: auto for a language
// tag (CSS Generated Content 3 section 3.2, with the CLDR marks browsers use;
// the French marks carry no inner spaces, as observed). A language this table
// does not know, and the empty tag, get the root marks.
func defaultQuotes(lang string) []quotePair {
	lang = asciiLower(lang)
	primary, rest := lang, ""
	if k := strings.IndexAny(lang, "-_"); k >= 0 {
		primary, rest = lang[:k], lang[k+1:]
	}
	sub := func(s string) bool {
		for _, p := range strings.FieldsFunc(rest, func(r rune) bool { return r == '-' || r == '_' }) {
			if p == s {
				return true
			}
		}
		return false
	}
	switch primary {
	case "fr":
		if sub("ch") {
			return []quotePair{{"«", "»"}, {"‹", "›"}}
		}
		return []quotePair{{"«", "»"}, {"«", "»"}}
	case "am", "fa":
		return []quotePair{{"«", "»"}, {"‹", "›"}}
	case "ar":
		return []quotePair{{"”", "“"}, {"’", "‘"}}
	case "he":
		return []quotePair{{"”", "”"}, {"’", "’"}}
	case "de", "cs", "sk", "sl", "hr", "bg", "et", "lt", "lv", "is":
		return []quotePair{{"„", "“"}, {"‚", "‘"}}
	case "el":
		return []quotePair{{"«", "»"}, {"“", "”"}}
	case "es", "it", "pt", "ca", "ro", "tr", "sr", "mk":
		return []quotePair{{"«", "»"}, {"“", "”"}}
	case "ru", "uk", "be":
		return []quotePair{{"«", "»"}, {"„", "“"}}
	case "ja":
		return []quotePair{{"「", "」"}, {"『", "』"}}
	case "zh":
		if sub("hant") || sub("tw") || sub("hk") || sub("mo") {
			return []quotePair{{"「", "」"}, {"『", "』"}}
		}
	case "sv", "fi":
		return []quotePair{{"”", "”"}, {"’", "’"}}
	case "pl":
		return []quotePair{{"„", "”"}, {"«", "»"}}
	case "hu":
		return []quotePair{{"„", "”"}, {"»", "«"}}
	case "nl":
		return []quotePair{{"‘", "’"}, {"‘", "’"}}
	}
	return []quotePair{{"“", "”"}, {"‘", "’"}}
}

// counterOp is one entry of counter-reset, counter-increment or counter-set.
type counterOp struct {
	name     string
	val      int
	hasVal   bool
	reversed bool
}

// parseCounterOps reads a computed counter-reset, counter-increment or
// counter-set value. Names are case-sensitive; none and reserved words give
// no entries. At most 64 entries are read.
func parseCounterOps(s string) []counterOp {
	if s == "" || s == "none" {
		return nil
	}
	toks := splitTokens(s)
	var out []counterOp
	for i := 0; i < len(toks) && len(out) < 64; i++ {
		t := toks[i]
		op := counterOp{}
		if strings.HasPrefix(t, "reversed(") && strings.HasSuffix(t, ")") {
			// A reversed counter (CSS Lists 3 section 4.1) with no value
			// gets its start from the increments that follow it.
			t = strings.TrimSpace(t[len("reversed(") : len(t)-1])
			op.reversed = true
		}
		if t == "" || t == "none" || t == "inherit" || t == "initial" || t == "unset" || t == "revert" || t == "default" {
			continue
		}
		if _, err := strconv.Atoi(t); err == nil {
			continue
		}
		op.name = t
		if i+1 < len(toks) {
			if v, err := strconv.Atoi(toks[i+1]); err == nil {
				op.val, op.hasVal = clampInt(v), true
				i++
			}
		}
		out = append(out, op)
	}
	return out
}

func clampInt(v int) int {
	const lim = 1 << 56
	if v > lim {
		return lim
	}
	if v < -lim {
		return -lim
	}
	return v
}

// contentImage returns the image a url or image-set item draws for a display
// of dpr device pixels per CSS px, and its density.
func contentImage(it contentItem, dpr float64) (string, float64) {
	if len(it.set) == 0 {
		return it.s, 1
	}
	b := pickImageSet(it.set, dpr)
	if !(b.Density > 0) {
		return b.URL, 1
	}
	return b.URL, b.Density
}

// elementContentImage returns the image that replaces an element whose
// content is a single image (CSS Generated Content 3 section 2: an element
// with an image as its content value is a replaced element). Other values of
// content have no effect on an element.
func (p *Page) elementContentImage(id NodeID) (string, float64, bool) {
	n := &p.tree.nodes[id]
	if n.pseudo != PseudoNone || n.style == nil || n.style.Display == DisplayNone || n.style.Content == "" {
		return "", 1, false
	}
	items, ok := parseContent(n.style.Content)
	if !ok || len(items) != 1 || items[0].kind != contentURL {
		return "", 1, false
	}
	u, d := contentImage(items[0], p.opts.DevicePixelRatio)
	return u, d, true
}

// contentGradient returns the gradient a content value names, when the value
// is one image and that image is a gradient (CSS Generated Content 3 section
// 2: an image value as content makes the box a replaced element; a gradient
// has no natural size, so the box keeps the size its width and height give,
// else the default object size).
func contentGradient(content string, cur Color, dpr float64) (BgImage, bool) {
	c := trimSpace(content)
	if c == "" || hasPrefix(c, "url(") || hasPrefix(c, "attr(") || c[0] == '"' || c[0] == '\'' {
		return BgImage{}, false
	}
	im := parseImageValueDPR(c, cur, dpr)
	if im.Gradient == nil {
		return BgImage{}, false
	}
	return im, true
}

// applyContentGradient draws a gradient given as content over the content box
// of st, above the box's own backgrounds.
func applyContentGradient(st *Style, dpr float64) {
	im, ok := contentGradient(st.Content, st.Color, dpr)
	if !ok {
		return
	}
	l := BgLayer{Image: im, RepeatX: RepeatNone, RepeatY: RepeatNone,
		Clip: areaOf("content-box"), Origin: areaOf("content-box")}
	st.Paint.Layers = append([]BgLayer{l}, st.Paint.Layers...)
}

// elementContentGradient reports whether an element is replaced by a
// gradient given as its content.
func (p *Page) elementContentGradient(id NodeID) bool {
	n := &p.tree.nodes[id]
	if n.pseudo != PseudoNone || n.style == nil || n.style.Display == DisplayNone {
		return false
	}
	_, ok := contentGradient(n.style.Content, n.style.Color, p.opts.DevicePixelRatio)
	return ok
}
