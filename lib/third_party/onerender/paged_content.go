package onerender

import (
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml"
)

// Content of margin boxes and string-set (CSS Paged Media 3 section 5.4,
// CSS Generated Content for Paged Media 3 sections 2 and 4).

type pcKind uint8

const (
	pcText    pcKind = iota // a string
	pcCounter               // counter(name, style)
	pcCounters
	pcString // string(name, keyword)
	pcOpenQuote
	pcCloseQuote
	pcNoQuote
	pcContentText // content(text) in string-set
	pcContentBefore
	pcContentAfter
	pcContentFirstLetter
	pcAttr
)

type pcItem struct {
	kind pcKind
	s    string
	sep  string
	arg  string // counter style or string keyword
}

// parsePageContent reads a content value of a margin box or a string-set
// value (the latter also takes content() and attr()). ok is false for none,
// normal and anything it cannot read.
func parsePageContent(s string) (items []pcItem, ok bool) {
	s = trimSpace(s)
	if s == "" {
		return nil, false
	}
	switch asciiLower(s) {
	case "none", "normal":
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
		if c == '"' || c == '\'' {
			str, n, good := readCSSString(s[i:])
			if !good {
				return nil, false
			}
			items = append(items, pcItem{kind: pcText, s: str})
			i += n
			continue
		}
		if c == '/' {
			break
		}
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
			arg := func(k int) string {
				if k < len(args) {
					return trimSpace(args[k])
				}
				return ""
			}
			switch name {
			case "counter":
				if len(args) < 1 {
					return nil, false
				}
				it := pcItem{kind: pcCounter, s: arg(0), arg: "decimal"}
				if len(args) > 1 {
					it.arg = arg(1)
				}
				items = append(items, it)
			case "counters":
				if len(args) < 2 {
					return nil, false
				}
				sep, _, good := readCSSString(arg(1))
				if !good {
					return nil, false
				}
				it := pcItem{kind: pcCounters, s: arg(0), sep: sep, arg: "decimal"}
				if len(args) > 2 {
					it.arg = arg(2)
				}
				items = append(items, it)
			case "string":
				if len(args) < 1 {
					return nil, false
				}
				kw := "first"
				if len(args) > 1 {
					kw = asciiLower(arg(1))
				}
				switch kw {
				case "first", "start", "last", "first-except":
				default:
					return nil, false
				}
				items = append(items, pcItem{kind: pcString, s: arg(0), arg: kw})
			case "content":
				switch asciiLower(arg(0)) {
				case "", "text":
					items = append(items, pcItem{kind: pcContentText})
				case "before":
					items = append(items, pcItem{kind: pcContentBefore})
				case "after":
					items = append(items, pcItem{kind: pcContentAfter})
				case "first-letter":
					items = append(items, pcItem{kind: pcContentFirstLetter})
				default:
					return nil, false
				}
			case "attr":
				a := arg(0)
				if k := strings.IndexByte(a, ' '); k >= 0 {
					a = a[:k]
				}
				items = append(items, pcItem{kind: pcAttr, s: a})
			default:
				return nil, false
			}
			continue
		}
		i = j
		switch name {
		case "open-quote":
			items = append(items, pcItem{kind: pcOpenQuote})
		case "close-quote":
			items = append(items, pcItem{kind: pcCloseQuote})
		case "no-open-quote":
			items = append(items, pcItem{kind: pcNoQuote, s: "open"})
		case "no-close-quote":
			items = append(items, pcItem{kind: pcNoQuote, s: "close"})
		default:
			return nil, false
		}
	}
	return items, true
}

// stringSetEntry is one name and value list of a string-set declaration.
type stringSetEntry struct {
	name  string
	items []pcItem
}

// parseStringSet reads a string-set value: a comma list of a custom
// identifier and content items. none gives no entries.
func parseStringSet(s string) []stringSetEntry {
	s = trimSpace(s)
	if s == "" || asciiLower(s) == "none" {
		return nil
	}
	var out []stringSetEntry
	for _, part := range splitTopLevelCommas(s) {
		part = trimSpace(part)
		k := 0
		for k < len(part) && !isCSSSpace(part[k]) && part[k] != '"' && part[k] != '\'' && part[k] != '(' {
			k++
		}
		if k == 0 || k >= len(part) {
			continue
		}
		items, ok := parsePageContent(part[k:])
		if !ok {
			continue
		}
		out = append(out, stringSetEntry{part[:k], items})
	}
	return out
}

// splitTopLevelCommas splits at commas outside parentheses and strings.
func splitTopLevelCommas(s string) []string {
	var out []string
	depth := 0
	var quote byte
	last := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '(':
			depth++
		case c == ')':
			depth--
		case c == ',' && depth == 0:
			out = append(out, s[last:i])
			last = i + 1
		}
	}
	return append(out, s[last:])
}

// collapseSpace collapses runs of white space to one space and trims.
func collapseSpace(s string) string {
	var b strings.Builder
	space := false
	for i := 0; i < len(s); i++ {
		if isCSSSpace(s[i]) {
			space = true
			continue
		}
		if space && b.Len() > 0 {
			b.WriteByte(' ')
		}
		space = false
		b.WriteByte(s[i])
	}
	return b.String()
}

// pageEval is what a margin box's content reads for one page.
type pageEval struct {
	number, pages int
	strs          map[string]string // string(name) per keyword: key name+"\x00"+keyword
	counters      map[string]int
	cs            *counterStyleSet
}

func (e *pageEval) counterValue(name string) int {
	switch name {
	case "page":
		return e.number
	case "pages":
		return e.pages
	}
	return e.counters[name]
}

// evalPageContent produces the text of a margin box.
//
// quotes is the computed quotes value of the box; quotation marks nest, each
// open-quote going one level deeper and each close-quote one level out (CSS
// Generated Content 3 section 3.2).
func evalPageContent(items []pcItem, e *pageEval, quotes string) string {
	var b strings.Builder
	q, none, auto := parseQuotes(quotes)
	if auto {
		q = defaultQuotes("")
	}
	depth := 0
	pair := func() (quotePair, bool) {
		if none || len(q) == 0 {
			return quotePair{}, false
		}
		return q[min(depth, len(q)-1)], true
	}
	for _, it := range items {
		switch it.kind {
		case pcText:
			b.WriteString(it.s)
		case pcCounter, pcCounters:
			v := e.counterValue(it.s)
			t, ok := e.cs.text(v, it.arg)
			if !ok {
				t = strconv.Itoa(v)
			}
			b.WriteString(t)
		case pcString:
			b.WriteString(e.strs[it.s+"\x00"+it.arg])
		case pcOpenQuote:
			if p, ok := pair(); ok {
				b.WriteString(p.open)
			}
			depth++
		case pcCloseQuote:
			if depth > 0 {
				depth--
				if p, ok := pair(); ok {
					b.WriteString(p.close)
				}
			}
		case pcNoQuote:
			if it.s == "open" {
				depth++
			} else if depth > 0 {
				depth--
			}
		}
	}
	return b.String()
}

// authorColor reads a colour written by an author (any CSS Color form).
func authorColor(s string) (Color, bool) {
	c, err := parseCSSColor(trimSpace(s))
	if err != nil || c.IsCurrentColor() {
		return Color{}, false
	}
	n := c.NRGBA()
	return Color{float32(n.R) / 255, float32(n.G) / 255, float32(n.B) / 255, float32(n.A) / 255}, true
}

// elementStringText evaluates a string-set value for an element.
func elementStringText(items []pcItem, n onehtml.Node) string {
	var b strings.Builder
	for _, it := range items {
		switch it.kind {
		case pcText:
			b.WriteString(it.s)
		case pcContentText:
			b.WriteString(collapseSpace(n.TextContent()))
		case pcContentFirstLetter:
			t := collapseSpace(n.TextContent())
			for _, r := range t {
				b.WriteRune(r)
				break
			}
		case pcAttr:
			if a, ok := n.Attribute(it.s); ok {
				b.WriteString(a.Value())
			}
		}
	}
	return b.String()
}
