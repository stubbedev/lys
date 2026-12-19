package onehtml

import (
	"encoding/json"
	"fmt"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/selector"
)

// ReplayResult is what [Replay] did with a saved transaction.
type ReplayResult struct {
	// Outcomes and Reasons have one entry per saved edit. A transaction with
	// any outcome other than [EditApplied] applied nothing.
	Outcomes []EditOutcome
	Reasons  []string
	// Document holds the document's bytes after the edits, when a document was
	// given and every edit applied; the input bytes if no edit changed them.
	Document []byte
	// Sheets holds, when every edit applied, the bytes of every stylesheet
	// that was given, by name, edited or not.
	Sheets map[string][]byte
	// Ranges lists the rewritten regions of the document.
	Ranges []EditedRange
	// Details has one entry per saved edit, saying how its target was found.
	// An edit whose target was not resolved has the zero detail.
	Details []ReplayDetail
	// Rewrite is the result of the [Rewrite] that made the edits: the
	// verification count, the tree changes and the stylesheet reports. It is
	// nil when some edit did not resolve, so that nothing was rewritten.
	Rewrite *RewriteResult
}

// ReplayDetail says how [Replay] found the target of one saved edit.
type ReplayDetail struct {
	// UsedAnchor reports that the target's anchor still held and named the
	// element, rather than the locator and fingerprint.
	UsedAnchor bool
	// PathMatched reports that the target's saved path hash equals the
	// resolved element's. It is advisory: a locator that stands alone
	// ([Replay] documents which) is accepted when the path differs.
	PathMatched bool
	// Node is the element the target resolved to; it is the zero Node for a
	// target that is not an element (text, comment or rule).
	Node Node
	// Meta is the edit's meta value as compact JSON, or nil.
	Meta json.RawMessage
}

// Applied reports whether every edit applied.
func (r *ReplayResult) Applied() bool {
	if r == nil {
		return false
	}
	for _, o := range r.Outcomes {
		if o != EditApplied {
			return false
		}
	}
	return true
}

type resolver struct {
	d      *Document
	sheets map[string]*Stylesheet
	spans  map[[2]int][]Node
	sel    map[string]*Selector
	det    ReplayDetail // how the element target being resolved was found
}

// ReplayOption configures [Replay].
type ReplayOption func(*replayConfig)

type replayConfig struct {
	sheets  []*Stylesheet
	rewrite []RewriteOption
}

// WithRewriteOptions passes options to the [Rewrite] that [Replay] makes the
// edits with, such as [WithMaxEdits].
func WithRewriteOptions(opts ...RewriteOption) ReplayOption {
	return func(c *replayConfig) { c.rewrite = append(c.rewrite, opts...) }
}

// WithSheets gives Replay the stylesheets saved edits may target besides the
// <style> elements of the document, each found by its [WithSheetName].
func WithSheets(sheets ...*Stylesheet) ReplayOption {
	return func(c *replayConfig) { c.sheets = append(c.sheets, sheets...) }
}

// Replay resolves each saved edit against d and the stylesheets, which are
// named by [WithSheetName] or, for the <style> elements of d, "inline:<n>",
// and, when every edit resolved and fits its target, makes them with [Rewrite].
// Resolution follows the edit format: an anchor that still holds identifies
// the target (unless the locator selects exactly one different element,
// which is stale), otherwise the locator must select exactly one element
// (none is stale, several are ambiguous) whose fingerprint must agree. Nothing
// is guessed. d may be nil for an envelope that edits only stylesheets, and a
// nil f is an envelope with no edits.
func Replay(d *Document, f *EditFile, opts ...ReplayOption) *ReplayResult {
	var cfg replayConfig
	for _, o := range opts {
		if o != nil {
			o(&cfg)
		}
	}
	sheets := cfg.sheets
	if f == nil {
		f = &EditFile{}
	}
	n := len(f.Edits)
	res := &ReplayResult{Outcomes: make([]EditOutcome, n), Reasons: make([]string, n)}
	rs := &resolver{d: d, sheets: map[string]*Stylesheet{}, sel: map[string]*Selector{}}
	if d != nil {
		for _, s := range d.Stylesheets() {
			rs.sheets[s.name] = s
		}
	}
	for _, s := range sheets {
		if s.name != "" {
			rs.sheets[s.name] = s
		}
	}
	edits := make([]Edit, n)
	res.Details = make([]ReplayDetail, n)
	bad := false
	for i := range f.Edits {
		rs.det = ReplayDetail{}
		e, o, why := rs.edit(&f.Edits[i])
		if o == EditApplied {
			rs.det.Meta = f.Edits[i].Meta
			res.Details[i] = rs.det
		}
		edits[i] = e
		res.Outcomes[i], res.Reasons[i] = o, why
		if o != EditApplied {
			bad = true
		}
	}
	if bad {
		for i, o := range res.Outcomes {
			if o == EditApplied {
				res.Outcomes[i] = EditNotAttempted
			}
		}
		return res
	}
	rw := Rewrite(d, edits, cfg.rewrite...)
	res.Rewrite = rw
	copy(res.Outcomes, rw.Outcomes)
	copy(res.Reasons, rw.Reasons)
	if !rw.Applied() {
		return res
	}
	res.Document, res.Ranges = rw.Document, rw.Ranges
	res.Sheets = map[string][]byte{}
	for _, s := range sheets {
		if b, ok := rw.Sheets[s]; ok {
			res.Sheets[s.name] = b
		} else {
			res.Sheets[s.name] = append([]byte(nil), s.src...)
		}
	}
	return res
}

func (rs *resolver) edit(e *SavedEdit) (Edit, EditOutcome, string) {
	missing := func(m SavedMember, what string) (Edit, EditOutcome, string, bool) {
		if !e.Has(m) {
			return Edit{}, EditInvalid, e.Op + " needs " + what, true
		}
		return Edit{}, "", "", false
	}
	if e.Op == "" {
		return Edit{}, EditInvalid, "the edit has no op"
	}
	var need SavedMember
	var what string
	switch e.Op {
	case "setAttribute":
		need, what = MemberName|MemberValue, "name and value"
	case "removeAttribute":
		need, what = MemberName, "name"
	case "replaceText":
		need, what = MemberText, "text"
	case "insertBefore", "insertAfter", "prepend", "append", "wrap", "replace":
		need, what = MemberHTML, "html"
	case "unwrap", "remove", "removeRule":
	case "setStyle", "setDeclaration":
		need, what = MemberProperty|MemberValue, "property and value"
	case "removeStyle", "removeDeclaration":
		need, what = MemberProperty, "property"
	case "insertRule", "replaceRule":
		need, what = MemberCSS, "css"
	default:
		return Edit{}, EditInvalid, "unknown op " + fmt.Sprintf("%q", e.Op)
	}
	if r, o, w, bad := missing(need, what); bad {
		return r, o, w
	}
	var x Edit
	switch e.Op {
	case "setDeclaration", "removeDeclaration", "removeRule", "replaceRule":
		r, o, why := rs.rule(e.Target)
		if o != EditApplied {
			return Edit{}, o, why
		}
		switch e.Op {
		case "setDeclaration":
			x = SetDeclaration(r, e.Property, e.Value, e.Important)
		case "removeDeclaration":
			x = RemoveDeclaration(r, e.Property)
		case "removeRule":
			x = RemoveRule(r)
		default:
			x = ReplaceRule(r, e.CSS)
		}
		return x, EditApplied, ""
	case "insertRule":
		n := 0
		for _, t := range []*Target{e.Before, e.After, e.End} {
			if t != nil {
				n++
			}
		}
		if e.EndOfSheet {
			n++
		}
		if n != 1 {
			return Edit{}, EditInvalid, "insertRule needs exactly one of before, after and end"
		}
		if e.EndOfSheet {
			if !e.Has(MemberSheet) {
				return Edit{}, EditInvalid, "insertRule at the end of a sheet needs sheet"
			}
			s := rs.sheets[e.Sheet]
			if s == nil {
				return Edit{}, EditStale, "the stylesheet " + e.Sheet + " is not known"
			}
			return AppendRule(s, e.CSS), EditApplied, ""
		}
		t := e.Before
		if t == nil {
			t = e.After
		}
		if t == nil {
			t = e.End
		}
		r, o, why := rs.rule(t)
		if o != EditApplied {
			return Edit{}, o, why
		}
		switch {
		case e.Before != nil:
			return InsertRuleBefore(r, e.CSS), EditApplied, ""
		case e.After != nil:
			return InsertRuleAfter(r, e.CSS), EditApplied, ""
		}
		return InsertRuleAtEndOf(r, e.CSS), EditApplied, ""
	}
	if e.Target == nil {
		return Edit{}, EditInvalid, "the edit has no target"
	}
	n, o, why := rs.node(e.Target)
	if o != EditApplied {
		return Edit{}, o, why
	}
	switch e.Op {
	case "setAttribute":
		x = SetAttribute(n, e.Name, e.Value)
	case "removeAttribute":
		x = RemoveAttribute(n, e.Name)
	case "replaceText":
		x = ReplaceText(n, e.Text)
	case "insertBefore":
		x = InsertHTMLBefore(n, e.HTML)
	case "insertAfter":
		x = InsertHTMLAfter(n, e.HTML)
	case "prepend":
		x = PrependHTML(n, e.HTML)
	case "append":
		x = AppendHTML(n, e.HTML)
	case "wrap":
		c := 1
		if e.Has(MemberCount) {
			c = e.Count
		}
		x = WrapHTML(n, c, e.HTML)
	case "unwrap":
		x = Unwrap(n)
	case "replace":
		x = ReplaceWithHTML(n, e.HTML)
	case "remove":
		x = RemoveNode(n)
	case "setStyle":
		if e.Has(MemberImportant) {
			x = SetStyle(n, e.Property, e.Value, e.Important)
		} else {
			x = SetStyleKeepImportant(n, e.Property, e.Value)
		}
	case "removeStyle":
		x = RemoveStyle(n, e.Property)
	}
	return x, EditApplied, ""
}

// --- targets ---

func (rs *resolver) rule(t *Target) (Rule, EditOutcome, string) {
	if t == nil || t.Kind != "rule" {
		return Rule{}, EditInvalid, "the edit needs a rule target"
	}
	s := rs.sheets[t.Sheet]
	if s == nil {
		return Rule{}, EditStale, "the stylesheet " + t.Sheet + " is not known"
	}
	if t.Fingerprint == nil || t.Fingerprint.has&fpDecl == 0 {
		return Rule{}, EditInvalid, "the rule target has no declarations fingerprint"
	}
	var cands []int
	for i := range s.rules {
		r := &s.rules[i]
		if r.selText == t.Selector && equalStrings(r.atRules, t.AtRules) {
			cands = append(cands, i)
		}
	}
	var pick int
	if t.HasIndex {
		pick = -1
		for _, i := range cands {
			if s.rules[i].index == t.Index {
				pick = i
			}
		}
		if pick < 0 {
			return Rule{}, EditStale, "no rule at that index"
		}
	} else {
		switch len(cands) {
		case 0:
			return Rule{}, EditStale, "no such rule"
		case 1:
			pick = cands[0]
		default:
			return Rule{}, EditAmbiguous, "several rules match"
		}
	}
	if s.declsHash(pick) != t.Fingerprint.Declarations {
		return Rule{}, EditStale, "the rule's declarations differ"
	}
	return Rule{s, pick}, EditApplied, ""
}

func (rs *resolver) node(t *Target) (Node, EditOutcome, string) {
	if rs.d == nil {
		return Node{}, EditInvalid, "there is no document"
	}
	switch t.Kind {
	case "text", "comment":
		return rs.textTarget(t)
	case "", "element":
		return rs.element(t)
	}
	return Node{}, EditInvalid, "unknown target kind " + t.Kind
}

func (rs *resolver) spanIndex() map[[2]int][]Node {
	if rs.spans == nil {
		rs.spans = map[[2]int][]Node{}
		for n := range rs.d.Nodes() {
			if n.Kind() != ElementNode {
				continue
			}
			if sp := n.Span(); sp.Valid() {
				k := [2]int{sp.Start, sp.End}
				rs.spans[k] = append(rs.spans[k], n)
			}
		}
	}
	return rs.spans
}

func (rs *resolver) locate(loc string) ([]Node, string) {
	s := rs.sel[loc]
	if s == nil {
		var err error
		if s, err = CompileSelector(loc); err != nil {
			return nil, err.Error()
		}
		rs.sel[loc] = s
	}
	var out []Node
	for n := range s.All(rs.d.Root()) {
		out = append(out, n)
	}
	return out, ""
}

func standalone(loc string) bool {
	l, err := selector.Parse(loc, nil)
	return err == nil && len(l.Items) == 1 && len(l.Items[0].Compounds) == 1
}

func (rs *resolver) element(t *Target) (Node, EditOutcome, string) {
	d := rs.d
	var cand Node
	byAnchor := false
	if a := t.Anchor; a != nil && a.Start >= 0 && a.End >= a.Start && a.End <= len(d.source) {
		if ns := rs.spanIndex()[[2]int{a.Start, a.End}]; len(ns) == 1 && sha256Tag(d.source[a.Start:a.End]) == a.Bytes {
			if fp := t.Fingerprint; fp == nil || fp.has&fpTag == 0 || ns[0].Name() == fp.Tag {
				cand, byAnchor = ns[0], true
			}
		}
	}
	var matches []Node
	if t.Locator != "" {
		var why string
		if matches, why = rs.locate(t.Locator); why != "" && !byAnchor {
			return Node{}, EditInvalid, "the locator is not a selector: " + why
		}
	}
	if byAnchor {
		if len(matches) == 1 && matches[0] != cand {
			return Node{}, EditStale, "the locator selects another element than the anchor"
		}
		rs.found(cand, true, t)
		return cand, EditApplied, ""
	}
	if t.Locator == "" {
		return Node{}, EditInvalid, "the target has neither an anchor that holds nor a locator"
	}
	switch len(matches) {
	case 0:
		return Node{}, EditStale, "the locator selects nothing"
	case 1:
	default:
		return Node{}, EditAmbiguous, "the locator selects several elements"
	}
	n := matches[0]
	fp := t.Fingerprint
	if fp == nil {
		return Node{}, EditInvalid, "the target has neither an anchor that holds nor a fingerprint"
	}
	if fp.has&fpTag != 0 && n.Name() != fp.Tag {
		return Node{}, EditStale, "the tag differs"
	}
	got := keyAttrs(n)
	want := fp.Attrs
	if len(got) != len(want) {
		return Node{}, EditStale, "the attributes differ"
	}
	for k, v := range got {
		if w, ok := want[k]; !ok || w != v {
			return Node{}, EditStale, "the attributes differ"
		}
	}
	if fp.has&fpText != 0 && textHash(n.TextContent()) != fp.Text {
		return Node{}, EditStale, "the text differs"
	}
	if fp.has&fpPath != 0 && pathHash(n) != fp.Path && !standalone(t.Locator) {
		return Node{}, EditStale, "the position differs"
	}
	rs.found(n, false, t)
	return n, EditApplied, ""
}

// found records how an element target was resolved.
func (rs *resolver) found(n Node, anchor bool, t *Target) {
	rs.det.UsedAnchor, rs.det.Node = anchor, n
	rs.det.PathMatched = t.Fingerprint != nil && t.Fingerprint.has&fpPath != 0 && pathHash(n) == t.Fingerprint.Path
}

func (rs *resolver) textTarget(t *Target) (Node, EditOutcome, string) {
	if t.Parent == nil || !t.HasIndex {
		return Node{}, EditInvalid, "a text or comment target needs a parent and an index"
	}
	p, o, why := rs.element(t.Parent)
	if o != EditApplied {
		return Node{}, o, why
	}
	if t.Fingerprint == nil || t.Fingerprint.has&fpText == 0 {
		return Node{}, EditInvalid, "the target has no text fingerprint"
	}
	i := 0
	var n Node
	for c := range p.Children() {
		if i == t.Index {
			n = c
			break
		}
		i++
	}
	if !n.Valid() {
		return Node{}, EditStale, "the parent has no child at that index"
	}
	want := TextNode
	if t.Kind == "comment" {
		want = CommentNode
	}
	if n.Kind() != want {
		return Node{}, EditStale, "the child at that index is another kind of node"
	}
	if textHash(n.Data()) != t.Fingerprint.Text {
		return Node{}, EditStale, "the text differs"
	}
	rs.det.Node = Node{}
	return n, EditApplied, ""
}
