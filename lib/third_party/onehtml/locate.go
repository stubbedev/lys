package onehtml

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
)

// Locators, fingerprints and anchors: the durable names the edit format gives
// to the things an edit acts on.

func sha256Tag(b []byte) string {
	h := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(h[:])
}

func isASCIIWS(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\f' || c == '\r' }

// normalizeSpace collapses every run of ASCII white space to one space and
// trims both ends; nothing else changes.
func normalizeSpace(s string) string {
	var b []byte
	pending := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if isASCIIWS(c) {
			pending = len(b) > 0
			continue
		}
		if pending {
			b = append(b, ' ')
			pending = false
		}
		b = append(b, c)
	}
	return string(b)
}

// isHashLike reports whether a class name or id looks minted by a build tool
// (Button_primary__3xK9z, css-1x2y3z): some segment of five or more ASCII
// letters and digits is all digits, mixes letters and digits with at least two
// digit/non-digit changes, or is letters of both cases that are not a run of
// camel-case words.
func isHashLike(name string) bool {
	seg := func(s string) bool {
		if len(s) < 5 {
			return false
		}
		digits, letters, upper, lower := 0, 0, 0, 0
		changes := 0
		for i := 0; i < len(s); i++ {
			c := s[i]
			isD := c >= '0' && c <= '9'
			if isD {
				digits++
			} else {
				letters++
				if c >= 'A' && c <= 'Z' {
					upper++
				} else {
					lower++
				}
			}
			if i > 0 {
				p := s[i-1]
				if (p >= '0' && p <= '9') != isD {
					changes++
				}
			}
		}
		switch {
		case letters == 0:
			return true
		case digits > 0:
			return changes >= 2
		}
		if upper == 0 || lower == 0 {
			return false
		}
		return !isCamelRun(s)
	}
	start := -1
	for i := 0; i <= len(name); i++ {
		alnum := i < len(name) && (name[i] >= '0' && name[i] <= '9' || name[i] >= 'a' && name[i] <= 'z' || name[i] >= 'A' && name[i] <= 'Z')
		if alnum {
			if start < 0 {
				start = i
			}
			continue
		}
		if start >= 0 && seg(name[start:i]) {
			return true
		}
		start = -1
	}
	return false
}

// isCamelRun reports whether s is an optional capital, lower-case letters,
// then words of one capital and lower-case letters.
func isCamelRun(s string) bool {
	i := 0
	if i < len(s) && s[i] >= 'A' && s[i] <= 'Z' {
		i++
	}
	n := 0
	for i < len(s) && s[i] >= 'a' && s[i] <= 'z' {
		i++
		n++
	}
	if n == 0 {
		return false
	}
	for i < len(s) {
		if s[i] < 'A' || s[i] > 'Z' {
			return false
		}
		i++
		n = 0
		for i < len(s) && s[i] >= 'a' && s[i] <= 'z' {
			i++
			n++
		}
		if n == 0 {
			return false
		}
	}
	return true
}

// keyAttrs returns the attributes of an element a fingerprint records.
func keyAttrs(n Node) map[string]string {
	m := map[string]string{}
	for _, name := range [...]string{"class", "href", "id", "name", "role", "src", "type"} {
		a, ok := n.Attribute(name)
		if !ok {
			continue
		}
		v := a.Value()
		switch name {
		case "class":
			var keep []string
			for _, tok := range strings.FieldsFunc(v, func(r rune) bool { return r < 0x80 && isASCIIWS(byte(r)) }) {
				if !isHashLike(tok) {
					keep = append(keep, tok)
				}
			}
			if len(keep) == 0 {
				continue
			}
			v = strings.Join(keep, " ")
		case "id":
			if isHashLike(v) {
				continue
			}
		}
		m[name] = v
	}
	return m
}

func textHash(s string) string { return sha256Tag([]byte(normalizeSpace(s))) }

// pathHash hashes "tag[k]/…" from the document element to n, k being the
// 1-based position among element siblings.
func pathHash(n Node) string { return sha256Tag([]byte(pathText(n))) }

// pathText is the text pathHash hashes.
func pathText(n Node) string {
	var parts []string
	for x := n; x.Valid() && x.Kind() == ElementNode; x = x.Parent() {
		k := 1
		for p := x.PrevSibling(); p.Valid(); p = p.PrevSibling() {
			if p.Kind() == ElementNode {
				k++
			}
		}
		parts = append(parts, x.Name()+"["+strconv.Itoa(k)+"]")
	}
	for i, j := 0, len(parts)-1; i < j; i, j = i+1, j-1 {
		parts[i], parts[j] = parts[j], parts[i]
	}
	return strings.Join(parts, "/")
}

// NormalizeText returns s as a fingerprint reads text: every run of ASCII
// white space (space, tab, line feed, form feed, carriage return) becomes one
// space and the ends are trimmed. Other characters, no-break space included,
// are left alone.
func NormalizeText(s string) string { return normalizeSpace(s) }

// IsGeneratedName reports whether a class name or id looks minted by a build
// tool, such as "Button_primary__3xK9z" or "css-1x2y3z". Locators never use
// such an id and fingerprints leave such names out. The name is cut into
// segments at every character that is not an ASCII letter or digit; it is
// generated when some segment of five or more characters is all digits,
// letters and digits with at least two changes between a digit and a
// non-digit, or ASCII letters of both cases that are not a run of camel-case
// words ("navLink" is not generated, "bdfBwQ" is).
func IsGeneratedName(name string) bool { return isHashLike(name) }

// ElementFingerprint returns the fingerprint of an element: its tag, key
// attributes, the hash of its normalized text, and the hash of its position
// path (PathText holds the text that is hashed). It returns nil for a node
// that is not an element.
func ElementFingerprint(n Node) *Fingerprint {
	if n.Kind() != ElementNode {
		return nil
	}
	pt := pathText(n)
	return &Fingerprint{Tag: n.Name(), Attrs: keyAttrs(n), Text: textHash(n.TextContent()), Path: sha256Tag([]byte(pt)), PathText: pt,
		has: fpTag | fpAttrs | fpText | fpPath}
}

// FingerprintMatch is the three-way comparison of two fingerprints.
type FingerprintMatch struct {
	// TagAndAttributes reports that the tags are equal and the key
	// attributes are the same set with equal values.
	TagAndAttributes bool
	// Text reports equal text hashes, and Path equal path hashes.
	Text, Path bool
}

// Compare compares two element fingerprints field by field, as [Replay] does
// when a locator selects an element: tag and attributes together, text, and
// path. A nil fingerprint matches nothing.
func (f *Fingerprint) Compare(o *Fingerprint) FingerprintMatch {
	if f == nil || o == nil {
		return FingerprintMatch{}
	}
	m := FingerprintMatch{Text: f.Text == o.Text, Path: f.Path == o.Path}
	m.TagAndAttributes = f.Tag == o.Tag && len(f.Attrs) == len(o.Attrs)
	if m.TagAndAttributes {
		for k, v := range f.Attrs {
			if w, ok := o.Attrs[k]; !ok || w != v {
				m.TagAndAttributes = false
				break
			}
		}
	}
	return m
}

// --- locators ---

var testHooks = [...]string{"data-testid", "data-test", "data-test-id", "data-cy", "data-qa", "data-automation-id", "data-id"}

func cssStr(s string) string { return css.SerializeString(s) }

func (d *Document) quirksFold(s string) string {
	if d.quirks == Quirks {
		return asciiLower(s)
	}
	return s
}

func asciiLower(s string) string {
	for i := 0; i < len(s); i++ {
		if c := s[i]; c >= 'A' && c <= 'Z' {
			b := []byte(s)
			for j := i; j < len(b); j++ {
				if b[j] >= 'A' && b[j] <= 'Z' {
					b[j] += 32
				}
			}
			return string(b)
		}
	}
	return s
}

// candidates lists the selectors that could name an element by itself, best
// first.
func (d *Document) candidates(n Node) []string {
	var out []string
	tag := css.SerializeIdent(n.Name())
	if id, ok := n.Get("id"); ok && id != "" && !isHashLike(id) {
		out = append(out, "#"+css.SerializeIdent(d.quirksFold(id)))
	}
	for _, h := range testHooks {
		if v, ok := n.Get(h); ok && v != "" {
			out = append(out, "["+h+"="+cssStr(v)+"]")
		}
	}
	if v, ok := n.Get("name"); ok && v != "" {
		out = append(out, tag+"[name="+cssStr(v)+"]")
	}
	role, _ := n.Get("role")
	label, _ := n.Get("aria-label")
	if role != "" && label != "" {
		out = append(out, "[role="+cssStr(role)+"][aria-label="+cssStr(label)+"]")
	}
	if label != "" {
		out = append(out, "[aria-label="+cssStr(label)+"]")
	}
	if role != "" {
		out = append(out, "[role="+cssStr(role)+"]")
	}
	return append(out, tag)
}

// A LocatorIndex generates locators for the elements of one document. Build
// it once with [NewLocatorIndex]; each call to [LocatorIndex.Locator] is then
// cheap. The index reads the document it was made for and keeps no state that
// changes, so it is safe for concurrent use once built. A nil *LocatorIndex
// finds no locators.
type LocatorIndex struct {
	doc    *Document
	counts map[string]int
}

// NewLocatorIndex counts the selector candidates of every element of the
// document, so that unique ones can be chosen.
func NewLocatorIndex(d *Document) *LocatorIndex {
	ix := &LocatorIndex{doc: d, counts: map[string]int{}}
	if d.empty() {
		return ix
	}
	for n := range d.Nodes() {
		if n.Kind() != ElementNode {
			continue
		}
		for _, c := range d.candidates(n) {
			ix.counts[c]++
		}
	}
	return ix
}

// Locator returns a selector that matches exactly n in its document: the first
// unique candidate of n or its nearest ancestor that has one, then the
// structural steps down from there. It reports false for nodes that are not
// elements of the document tree (template contents included) and for elements
// more than 120 steps below any anchor.
func (ix *LocatorIndex) Locator(n Node) (string, bool) {
	if ix == nil || ix.doc == nil || n.doc != ix.doc || n.Kind() != ElementNode || !n.Parent().Valid() {
		return "", false
	}
	var steps []string
	for x := n; x.Valid() && x.Kind() == ElementNode; x = x.Parent() {
		for _, c := range ix.doc.candidates(x) {
			if ix.counts[c] == 1 {
				// the steps were collected innermost first
				out := c
				for i := len(steps) - 1; i >= 0; i-- {
					out += " > " + steps[i]
				}
				return out, true
			}
		}
		if len(steps) >= 120 {
			return "", false
		}
		steps = append(steps, ix.step(x))
	}
	return "", false
}

func (ix *LocatorIndex) step(x Node) string {
	tag := css.SerializeIdent(x.Name())
	p := x.Parent()
	if x.Namespace() != HTML || !p.Valid() || p.Kind() != ElementNode || p.Namespace() != HTML {
		k := 1
		for s := x.PrevSibling(); s.Valid(); s = s.PrevSibling() {
			if s.Kind() == ElementNode {
				k++
			}
		}
		return tag + ":nth-child(" + strconv.Itoa(k) + ")"
	}
	k, same := 1, 1
	for s := x.PrevSibling(); s.Valid(); s = s.PrevSibling() {
		if s.Kind() == ElementNode && s.Name() == x.Name() && s.Namespace() == x.Namespace() {
			k++
			same++
		}
	}
	for s := x.NextSibling(); s.Valid(); s = s.NextSibling() {
		if s.Kind() == ElementNode && s.Name() == x.Name() && s.Namespace() == x.Namespace() {
			same++
		}
	}
	if same == 1 {
		return tag
	}
	return tag + ":nth-of-type(" + strconv.Itoa(k) + ")"
}

// Verify reports whether locator is a selector that matches exactly n among
// the elements of the document: one that does not parse, matches nothing,
// matches another element or matches several is false. It queries the whole
// document, so it costs a full pass; it is meant for tests and audits.
func (ix *LocatorIndex) Verify(n Node, locator string) bool {
	if ix == nil || ix.doc == nil || n.doc != ix.doc || n.Kind() != ElementNode {
		return false
	}
	s, err := CompileSelector(locator)
	if err != nil {
		return false
	}
	found := 0
	for m := range s.All(ix.doc.Root()) {
		if m != n {
			return false
		}
		found++
	}
	return found == 1
}

// Target returns the durable target of a node: for an element its locator,
// fingerprint and, when it has source, its anchor; for a text or comment
// node its parent's target, index and text hash. It reports false when no
// locator exists.
func (ix *LocatorIndex) Target(n Node) (*Target, bool) {
	if ix == nil || ix.doc == nil {
		return nil, false
	}
	switch n.Kind() {
	case ElementNode:
		loc, ok := ix.Locator(n)
		if !ok {
			return nil, false
		}
		t := &Target{Locator: loc, Fingerprint: ElementFingerprint(n)}
		if sp := n.Span(); sp.Valid() {
			t.Anchor = &Anchor{Start: sp.Start, End: sp.End, Bytes: sha256Tag(ix.doc.source[sp.Start:sp.End])}
		}
		return t, true
	case TextNode, CommentNode:
		p, ok := ix.Target(n.Parent())
		if !ok {
			return nil, false
		}
		idx := 0
		for s := n.PrevSibling(); s.Valid(); s = s.PrevSibling() {
			idx++
		}
		kind := "text"
		if n.Kind() == CommentNode {
			kind = "comment"
		}
		t := &Target{Kind: kind, Parent: p, Index: idx, HasIndex: true,
			Fingerprint: &Fingerprint{Text: textHash(n.Data()), has: fpText}}
		if sp := n.Span(); sp.Valid() {
			t.Anchor = &Anchor{Start: sp.Start, End: sp.End, Bytes: sha256Tag(ix.doc.source[sp.Start:sp.End])}
		}
		return t, true
	}
	return nil, false
}
