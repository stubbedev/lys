package onehtml

import (
	"bytes"
	"sort"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/atom"
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/encoding"
)

// EditOutcome is what happened to one edit of a transaction.
type EditOutcome string

// The outcomes of an edit. A transaction applies all of its edits or none: unless
// every outcome is EditApplied, nothing was written.
const (
	// EditApplied: the edit was made.
	EditApplied EditOutcome = "applied"
	// EditStale: a saved target is gone or no longer looks like it did.
	EditStale EditOutcome = "stale"
	// EditAmbiguous: a saved target matches several places.
	EditAmbiguous EditOutcome = "ambiguous"
	// EditInvalid: the operation does not fit the target, the operation is
	// unknown, or a member it needs is missing.
	EditInvalid EditOutcome = "invalid"
	// EditFailed: the result cannot be written losslessly.
	EditFailed EditOutcome = "failed"
	// EditNotAttempted: this edit was fine, but another edit was not, so
	// nothing was applied.
	EditNotAttempted EditOutcome = "notAttempted"
)

// Limits of one rewrite, checked before the work they guard.
const (
	maxRewriteEdits    = 100000
	maxInsertedLength  = 16 << 20
	maxRewriteVerifies = 64
	maxWidenLevels     = 16
)

// EditedRange records one rewritten region of the document: replace Old of
// the original bytes with New and the output follows. It is the audit diff.
type EditedRange struct {
	Old Span
	New []byte
	// Edits are the indexes of the edits that produced the range.
	Edits []int
	// Level is 0 for a splice of exactly what changed, and n > 0 when the
	// range was widened to the n-th enclosing element and rewritten from the
	// expected tree (bytes inside it are not preserved).
	Level int
}

// RewriteOption configures [Rewrite]; [WithRewriteOptions] passes the same
// options to [Replay].
type RewriteOption func(*rewriteConfig)

type rewriteConfig struct{ maxEdits, maxInserted, maxVerifies int }

func (c *rewriteConfig) defaults() {
	c.maxEdits, c.maxInserted, c.maxVerifies = maxRewriteEdits, maxInsertedLength, maxRewriteVerifies
}

// WithMaxEdits sets the most edits one transaction may hold. The default is
// 100,000; n must be positive (anything else keeps the default). A longer
// list is refused before any work: the first edit is [EditFailed] and the
// rest [EditNotAttempted].
func WithMaxEdits(n int) RewriteOption {
	return func(c *rewriteConfig) {
		if n > 0 {
			c.maxEdits = n
		}
	}
}

// WithMaxInsertedLength sets the most bytes of inserted markup, text, values
// and rule text one transaction may carry. The default is 16 MiB; n must be
// positive (anything else keeps the default). A larger transaction is
// refused like one over [WithMaxEdits].
func WithMaxInsertedLength(n int) RewriteOption {
	return func(c *rewriteConfig) {
		if n > 0 {
			c.maxInserted = n
		}
	}
}

// WithMaxVerifications sets how many times the output may be parsed again
// while the rewrite checks itself and widens regions that do not verify. The
// default is 64; n must be positive (anything else keeps the default). When
// the count runs out the edit being widened is [EditFailed] and nothing is
// written. Every edited stylesheet is always checked whole, so there is no
// narrower check to opt out of.
func WithMaxVerifications(n int) RewriteOption {
	return func(c *rewriteConfig) {
		if n > 0 {
			c.maxVerifies = n
		}
	}
}

// RewriteResult is what [Rewrite] did.
type RewriteResult struct {
	// Outcomes and Reasons have one entry per edit. Reason is empty for an
	// applied edit.
	Outcomes []EditOutcome
	Reasons  []string
	// Document holds the document's bytes after the edits: the input bytes
	// when no edit changed it. It is nil when a document was not given or
	// some edit was not applied.
	Document []byte
	// Sheets maps each edited linked stylesheet to its bytes after the edits.
	Sheets map[*Stylesheet][]byte
	// Ranges lists the rewritten regions of the document, sorted.
	Ranges []EditedRange
	// Verifications counts how many times the output was parsed again to
	// check it: 0 for an empty transaction or one that touches no document
	// bytes, 1 when no region had to be widened.
	Verifications int
	// Changes is the net change the edits make to the document's tree, as
	// an [Editor] would report it: Old is d and New the tree the output
	// parses to. It is nil when there is no document or some edit was not
	// applied.
	Changes *ChangeSet
	// SheetReports describes each edited stylesheet, in the order the
	// stylesheets first appear in the edits; the <style> elements of the
	// document are included. It is empty when some edit was not applied.
	SheetReports []SheetReport
}

// SheetReport describes what a transaction did to one stylesheet. Rules are
// numbered by their [Rule.Index] in the stylesheet before the edit
// (Removed, Changed) or after it (Added).
type SheetReport struct {
	// Sheet is the stylesheet as it was given.
	Sheet *Stylesheet
	// Bytes holds the stylesheet's bytes after the edits, in its encoding;
	// for a <style> element it is nil (the text is in the document's bytes).
	Bytes []byte
	// Text is the stylesheet's text after the edits.
	Text string
	// Added, Removed and Changed list rule indexes in ascending order. A
	// change to a declaration counts as a change of its rule.
	Added, Removed, Changed []int
	// Ranges are the changed ranges of the stylesheet's text: Old in the
	// text before, New the text that replaced it.
	Ranges []EditedRange
}

// Applied reports whether every edit was applied.
func (r *RewriteResult) Applied() bool {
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

type rewriter struct {
	cfg     rewriteConfig
	d       *Document
	edits   []Edit
	p       *planner
	plans   []plan
	fails   []*editFail
	inline  map[*Stylesheet][]int // inline sheets and the edits that touch them
	linked  map[*Stylesheet][]int
	sheetSp map[int][]splice // splices of stylesheet edits, by edit index
	verifs  int
	changes *ChangeSet
	newSh   map[*Stylesheet]*Stylesheet // edited sheets as the output parses them
}

// Rewrite makes the edits and writes the result as bytes, changing only the
// bytes the edits touch: an unedited document comes back byte for byte, an
// edited one has splices at the edited ranges and nothing else different,
// written in the document's encoding. d may be nil when every edit is a
// stylesheet edit of a linked sheet. All edits apply or none does.
//
// Each splice is checked: the output is parsed again and must give the tree
// the edits should have made; a splice that does not is widened to the nearest
// enclosing element that has bytes of its own and rewritten from the expected
// tree ([EditedRange.Level]), as the edit format describes, and an edit that
// no enclosing element can express is [EditFailed]. The input of Rewrite is
// never modified. For edits saved as JSON see [Replay].
func Rewrite(d *Document, edits []Edit, opts ...RewriteOption) *RewriteResult {
	var cfg rewriteConfig
	cfg.defaults()
	for _, f := range opts {
		if f != nil {
			f(&cfg)
		}
	}
	res := &RewriteResult{Outcomes: make([]EditOutcome, len(edits)), Reasons: make([]string, len(edits))}
	for i := range res.Outcomes {
		res.Outcomes[i] = EditApplied
	}
	if len(edits) == 0 {
		if d != nil {
			res.Document = append([]byte(nil), d.source...)
		}
		return res
	}
	if len(edits) > cfg.maxEdits {
		res.fail(0, EditFailed, "too many edits")
		return res
	}
	rw := &rewriter{cfg: cfg, d: d, edits: edits, plans: make([]plan, len(edits)), fails: make([]*editFail, len(edits)),
		inline: map[*Stylesheet][]int{}, linked: map[*Stylesheet][]int{}, sheetSp: map[int][]splice{}, newSh: map[*Stylesheet]*Stylesheet{}}
	if d != nil {
		rw.p = &planner{d: d, enc: d.enc}
	}
	inserted := 0
	for i := range edits {
		inserted += len(edits[i].text)
	}
	if inserted > cfg.maxInserted {
		res.fail(0, EditFailed, "too much inserted text")
		return res
	}
	rw.run(res)
	if res.Applied() {
		res.Verifications = rw.verifs
		res.Changes = rw.changes
		rw.sheetReports(res, rw.newSh)
	}
	return res
}

func (r *RewriteResult) fail(i int, o EditOutcome, reason string) {
	for j := range r.Outcomes {
		if j != i {
			r.Outcomes[j] = EditNotAttempted
		}
	}
	r.Outcomes[i], r.Reasons[i] = o, reason
	r.Document, r.Sheets, r.Ranges = nil, nil, nil
}

func isSheetOp(op editOp) bool { return op >= opSetDeclaration }

// finishFailures reports the per-edit failures and marks the rest.
func (rw *rewriter) finishFailures(res *RewriteResult) bool {
	any := false
	for i, f := range rw.fails {
		if f != nil {
			any = true
			res.Outcomes[i], res.Reasons[i] = f.outcome, f.reason
		}
	}
	if !any {
		return false
	}
	for i, f := range rw.fails {
		if f == nil {
			res.Outcomes[i] = EditNotAttempted
		}
	}
	res.Document, res.Sheets, res.Ranges = nil, nil, nil
	return true
}

func (rw *rewriter) run(res *RewriteResult) {
	d := rw.d
	var inlines []*Stylesheet
	if d != nil {
		inlines = d.Stylesheets()
	}
	// Classify and plan every edit independently, so each gets its own outcome.
	var ed *Editor
	if d != nil {
		ed = d.Edit()
	}
	for i := range rw.edits {
		e := &rw.edits[i]
		if isSheetOp(e.op) {
			s := e.rule.s
			if e.op == opAppendRule {
				s = e.sheet
			}
			if s == nil {
				rw.fails[i] = invalidf("the edit has no stylesheet")
				continue
			}
			if s.owner != nil {
				if s.owner != d {
					rw.fails[i] = invalidf("the stylesheet belongs to another document")
					continue
				}
				rw.inline[s] = append(rw.inline[s], i)
			} else {
				rw.linked[s] = append(rw.linked[s], i)
			}
			if e.op != opAppendRule && (e.rule.i < 0 || e.rule.i >= len(s.rules)) {
				rw.fails[i] = invalidf("the rule is not in the stylesheet")
				continue
			}
			sp, f := s.planSheetEdit(e)
			if f != nil {
				rw.fails[i] = f
				continue
			}
			rw.sheetSp[i] = sp
			continue
		}
		if d == nil || e.target.doc != d {
			rw.fails[i] = invalidf("the target is not a node of the document")
			continue
		}
		pl := rw.p.planNode(e)
		rw.plans[i] = pl
		if pl.fail != nil {
			rw.fails[i] = pl.fail
			continue
		}
		if f := rw.applyW(ed, i); f != nil {
			rw.fails[i] = f
		}
	}
	_ = inlines
	if rw.finishFailures(res) {
		return
	}
	// Linked sheets.
	for s, idx := range rw.linked {
		out, f, fi := rw.rewriteLinked(s, idx)
		if f != nil {
			rw.fails[fi] = f
			continue
		}
		if res.Sheets == nil {
			res.Sheets = map[*Stylesheet][]byte{}
		}
		res.Sheets[s] = out
	}
	if rw.finishFailures(res) {
		return
	}
	if d == nil {
		return
	}
	out, ranges, f, fi := rw.rewriteDocument()
	if f != nil {
		rw.fails[fi] = f
		rw.finishFailures(res)
		return
	}
	res.Document, res.Ranges = out, ranges
}

// applyW makes edit i on the editor, which builds the expected tree.
func (rw *rewriter) applyW(ed *Editor, i int) *editFail {
	e := &rw.edits[i]
	we := rw.plans[i].wedits
	if we == nil {
		we = []Edit{*e}
	}
	for _, x := range we {
		if err := x.Apply(ed); err != nil {
			return errToFail(err)
		}
	}
	return nil
}

func errToFail(err error) *editFail {
	if ee, ok := err.(*EditError); ok {
		if ee.Err != nil {
			return &editFail{EditFailed, ee.Error()}
		}
		return invalidf(ee.Reason)
	}
	return &editFail{EditFailed, err.Error()}
}

// --- linked sheets ---

func (rw *rewriter) rewriteLinked(s *Stylesheet, idx []int) ([]byte, *editFail, int) {
	var sp []splice
	var es []*Edit
	for _, i := range idx {
		for _, x := range rw.sheetSp[i] {
			x.edit = i
			sp = append(sp, x)
		}
		es = append(es, &rw.edits[i])
	}
	m, err := mergeSplices(sp)
	if err != nil {
		return nil, invalidf("two edits of the stylesheet change the same text"), idx[len(idx)-1]
	}
	out, f, at := s.applyBytes(m)
	if f != nil {
		if at < 0 {
			at = idx[0]
		}
		return nil, f, at
	}
	want, ok := s.expectedSigs(es)
	if !ok {
		return nil, &editFail{EditFailed, "the new rules cannot be checked"}, idx[0]
	}
	ns, err := reparseSheet(out, s)
	if err != nil {
		return nil, &editFail{EditFailed, err.Error()}, idx[0]
	}
	rw.newSh[s] = ns
	got := ns.ruleSigs()
	if !equalStrings(got, want) {
		return nil, &editFail{EditFailed, "the edited stylesheet does not parse to the expected rules"}, idx[0]
	}
	return out, nil, 0
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func reparseSheet(b []byte, like *Stylesheet) (*Stylesheet, error) {
	text, omap := encoding.Decode(like.enc, b)
	n := &Stylesheet{name: like.name, src: b, omap: omap, enc: like.enc, text: string(text)}
	return n, n.parse()
}

// applyBytes applies merged splices (in the sheet's text offsets) to the
// sheet's bytes, encoding inserted text in the sheet's encoding.
func (s *Stylesheet) applyBytes(m []splice) ([]byte, *editFail, int) {
	out := make([]byte, 0, len(s.src)+64)
	pos := 0
	for _, x := range m {
		a, b := s.omap.Source(x.start), s.omap.Source(x.end)
		if a < pos || b > len(s.src) {
			return nil, &editFail{EditFailed, "a splice lies outside the stylesheet"}, x.edit
		}
		out = append(out, s.src[pos:a]...)
		enc, ok := encodeText(s.enc, []byte(x.text))
		if !ok {
			return nil, &editFail{EditFailed, "the text cannot be written in the stylesheet's encoding"}, x.edit
		}
		out = append(out, enc...)
		pos = b
	}
	out = append(out, s.src[pos:]...)
	return out, nil, 0
}

// --- the document ---

// workingTree builds the tree the included edits should make.
func (rw *rewriter) workingTree(include []bool) (*Document, *editFail, int) {
	ed := rw.d.Edit()
	for i := range rw.edits {
		if !include[i] || isSheetOp(rw.edits[i].op) {
			continue
		}
		if f := rw.applyW(ed, i); f != nil {
			return nil, f, i
		}
	}
	// Edits of <style> elements change their text.
	for s, idx := range rw.inline {
		var sp []splice
		any := false
		for _, i := range idx {
			if include[i] {
				any = true
				for _, x := range rw.sheetSp[i] {
					x.start -= s.base
					x.end -= s.base
					sp = append(sp, x)
				}
			}
		}
		if !any {
			continue
		}
		nt, err := applySplices(s.text, sp)
		if err != nil {
			return nil, invalidf("two edits of the stylesheet change the same text"), idx[0]
		}
		nt = strings.ReplaceAll(strings.ReplaceAll(nt, "\r\n", "\n"), "\r", "\n")
		nt = strings.ReplaceAll(nt, "\x00", "\uFFFD")
		el := Node{rw.d, s.elem}
		if err := ed.ReplaceText(el, nt); err != nil {
			return nil, errToFail(err), idx[0]
		}
	}
	rw.changes = ed.Commit()
	return ed.Document(), nil, 0
}

// splicesFor gathers the fine splices of the included edits.
func (rw *rewriter) splicesFor(include []bool, w *Document) (map[int][]splice, map[int]bool, *editFail, int) {
	out := map[int][]splice{}
	widen := map[int]bool{}
	// attributes: one splice set per element, charged to the first edit that touched it
	touched := map[int32]int{}
	var order []int32
	for i := range rw.edits {
		if !include[i] {
			continue
		}
		e := &rw.edits[i]
		if isSheetOp(e.op) {
			out[i] = append(out[i], rw.sheetSp[i]...)
			continue
		}
		pl := &rw.plans[i]
		if pl.widen {
			widen[i] = true
		}
		out[i] = append(out[i], pl.splices...)
		switch e.op {
		case opSetAttribute, opRemoveAttribute, opSetStyle, opRemoveStyle:
			if _, ok := touched[e.target.id]; !ok {
				touched[e.target.id] = i
				order = append(order, e.target.id)
			}
		}
	}
	for _, id := range order {
		i := touched[id]
		sp, ok, f := rw.p.attrSplices(w, id)
		if f != nil {
			return nil, nil, f, i
		}
		if !ok {
			widen[i] = true
			continue
		}
		out[i] = append(out[i], sp...)
	}
	return out, widen, nil, 0
}

// ancestorAt returns the level-th element at or above home that has bytes of
// its own, or -1.
func (rw *rewriter) ancestorAt(home int32, level int) int32 {
	d := rw.d
	for id := home; id >= 0 && level > 0; id = d.nodes[id].parent {
		if rw.p.hasTag(&d.nodes[id]) && childrenEnd(&d.nodes[id]) >= 0 {
			level--
			if level == 0 {
				return id
			}
		}
	}
	return -1
}

// build writes the output for the included edits at the given widening levels.
func (rw *rewriter) build(include []bool, levels []int) (out []byte, ranges []EditedRange, w *Document, f *editFail, at int) {
	w, f, at = rw.workingTree(include)
	if f != nil {
		return
	}
	fine, widen, f, at := rw.splicesFor(include, w)
	if f != nil {
		return
	}
	type region struct {
		a     int32
		edits []int
		level int
	}
	regs := map[int32]*region{}
	var all []splice
	for i := range rw.edits {
		if !include[i] {
			continue
		}
		lv := levels[i]
		if widen[i] && lv == 0 {
			lv = 1
		}
		if lv == 0 {
			for _, x := range fine[i] {
				x.edit = i
				all = append(all, x)
			}
			continue
		}
		home := int32(-1)
		if !isSheetOp(rw.edits[i].op) {
			home = rw.plans[i].home
		}
		a := rw.ancestorAt(home, lv)
		if a < 0 {
			return nil, nil, nil, &editFail{EditFailed, "no enclosing element has source text to rewrite"}, i
		}
		r := regs[a]
		if r == nil {
			r = &region{a: a}
			regs[a] = r
		}
		r.edits = append(r.edits, i)
		if lv > r.level {
			r.level = lv
		}
	}
	// A region inside another is part of the larger one.
	d := rw.d
	inside := func(a, b int32) bool { // a is inside b
		for x := d.nodes[a].parent; x >= 0; x = d.nodes[x].parent {
			if x == b {
				return true
			}
		}
		return false
	}
	var rids []int32
	for a := range regs {
		rids = append(rids, a)
	}
	sort.Slice(rids, func(i, j int) bool { return rids[i] < rids[j] })
	var keep []*region
	for _, a := range rids {
		covered := false
		for _, b := range rids {
			if a != b && inside(a, b) {
				regs[b].edits = append(regs[b].edits, regs[a].edits...)
				covered = true
				break
			}
		}
		if !covered {
			keep = append(keep, regs[a])
		}
	}
	type span struct{ s, e int }
	var cover []span
	for _, r := range keep {
		an := &d.nodes[r.a]
		cover = append(cover, span{int(an.openEnd), int(childrenEnd(an))})
	}
	var final []splice
	for _, x := range all {
		skip := false
		for _, c := range cover {
			if x.start >= c.s && x.end <= c.e {
				skip = true
				break
			}
		}
		if !skip {
			final = append(final, x)
		}
	}
	for _, r := range keep {
		an := &d.nodes[r.a]
		wr := &markupWriter{src: w, st: *rw.p.style(), enc: rw.p.enc}
		for c := w.nodes[content(w, r.a)].first; c >= 0; c = w.nodes[c].next {
			wr.node(c)
		}
		if wr.err != nil {
			return nil, nil, nil, wr.err, r.edits[0]
		}
		if !rw.p.encodable(string(wr.out)) {
			return nil, nil, nil, &editFail{EditFailed, "the rewritten text cannot be written in the document's encoding"}, r.edits[0]
		}
		final = append(final, splice{start: int(an.openEnd), end: int(childrenEnd(an)), text: string(wr.out), edit: r.edits[0]})
	}
	m, err := mergeSplices(final)
	if err != nil {
		first := 0
		if len(final) > 0 {
			first = final[0].edit
		}
		return nil, nil, nil, &editFail{EditFailed, "two edits change the same text"}, first
	}
	out = make([]byte, 0, len(d.source)+256)
	pos := 0
	for _, x := range m {
		a, b := d.omap.Source(x.start), d.omap.Source(x.end)
		if a < pos || b > len(d.source) {
			return nil, nil, nil, &editFail{EditFailed, "a splice lies outside the document"}, x.edit
		}
		out = append(out, d.source[pos:a]...)
		enc, ok := encodeText(d.enc, []byte(x.text))
		if !ok {
			return nil, nil, nil, invalidf("the text cannot be written in the document's encoding"), x.edit
		}
		out = append(out, enc...)
		ranges = append(ranges, EditedRange{Old: Span{a, b}, New: enc, Edits: []int{x.edit}})
		pos = b
	}
	out = append(out, d.source[pos:]...)
	for i, r := range keep {
		_ = i
		an := &d.nodes[r.a]
		a := d.omap.Source(int(an.openEnd))
		for k := range ranges {
			if ranges[k].Old.Start == a {
				ranges[k].Level = r.level
				ranges[k].Edits = append([]int(nil), r.edits...)
			}
		}
	}
	return out, ranges, w, nil, 0
}

// verify parses the output again and compares it with the expected tree.
func (rw *rewriter) verify(out []byte, w *Document) bool {
	rw.verifs++
	lim := Limits{MaxInputBytes: -1, MaxDepth: -1, MaxAttributes: 65535, MaxNodes: -1, MaxErrors: 1}
	nd, err := ParseBytes(out, WithEncoding(rw.d.enc.Name()), WithScripting(rw.d.scripting), WithDeclarativeShadowRoots(!rw.d.declShadowOff), WithLimits(lim))
	if err != nil {
		return false
	}
	return treeSig(nd) == treeSig(w)
}

func (rw *rewriter) rewriteDocument() ([]byte, []EditedRange, *editFail, int) {
	n := len(rw.edits)
	// Edits of linked stylesheets are not edits of the document.
	docEdit := make([]bool, n)
	touchedDoc := false
	for i := range rw.edits {
		e := &rw.edits[i]
		docEdit[i] = !isSheetOp(e.op) || e.rule.s != nil && e.rule.s.owner != nil || e.op == opAppendRule && e.sheet != nil && e.sheet.owner != nil
		touchedDoc = touchedDoc || docEdit[i]
	}
	include := append([]bool(nil), docEdit...)
	levels := make([]int, n)
	if !touchedDoc {
		return append([]byte(nil), rw.d.source...), nil, nil, 0
	}
	out, ranges, w, f, at := rw.build(include, levels)
	if f != nil && f.outcome != EditFailed {
		return nil, nil, f, at
	}
	if f == nil && rw.verify(out, w) && rw.checkInline(out) {
		return out, ranges, nil, 0
	}
	// One edit at a time, widening any that does not verify alone.
	for i := range include {
		include[i] = false
	}
	for k := 0; k < n; k++ {
		if !docEdit[k] {
			continue
		}
		include[k] = true
		for {
			out, _, w, f, at = rw.build(include, levels)
			ok := f == nil && rw.verify(out, w)
			if ok {
				break
			}
			if rw.verifs >= rw.cfg.maxVerifies {
				return nil, nil, &editFail{EditFailed, "the output was re-parsed " + strconv.Itoa(rw.verifs) + " times without matching"}, k
			}
			if levels[k] >= maxWidenLevels {
				return nil, nil, &editFail{EditFailed, "no enclosing element can be rewritten to give the expected tree"}, k
			}
			if f != nil && f.outcome == EditInvalid {
				return nil, nil, f, at
			}
			levels[k]++
		}
	}
	copy(include, docEdit)
	out, ranges, w, f, at = rw.build(include, levels)
	if f != nil {
		return nil, nil, f, at
	}
	if !rw.verify(out, w) || !rw.checkInline(out) {
		return nil, nil, &editFail{EditFailed, "the edits together do not give the expected tree"}, 0
	}
	return out, ranges, nil, 0
}

// checkInline compares the <style> sheets of the output with what the edits
// of them should have made.
func (rw *rewriter) checkInline(out []byte) bool {
	if len(rw.inline) == 0 {
		return true
	}
	lim := Limits{MaxInputBytes: -1, MaxDepth: -1, MaxAttributes: 65535, MaxNodes: -1, MaxErrors: 1}
	nd, err := ParseBytes(out, WithEncoding(rw.d.enc.Name()), WithScripting(rw.d.scripting), WithDeclarativeShadowRoots(!rw.d.declShadowOff), WithLimits(lim))
	if err != nil {
		return false
	}
	sheets := nd.Stylesheets()
	for s, idx := range rw.inline {
		k, _ := strconv.Atoi(strings.TrimPrefix(s.name, "inline:"))
		if k >= len(sheets) {
			return false
		}
		var es []*Edit
		for _, i := range idx {
			es = append(es, &rw.edits[i])
		}
		want, ok := s.expectedSigs(es)
		if !ok || !equalStrings(sheets[k].ruleSigs(), want) {
			return false
		}
		rw.newSh[s] = sheets[k]
	}
	return true
}

// treeSig renders the tree in a form two trees share exactly when they are the
// same tree: kinds, names, namespaces, attributes and text in order, adjacent
// text merged and empty text dropped, the clones of selectedcontent left out.
func treeSig(d *Document) string {
	var b bytes.Buffer
	var text []byte
	flush := func() {
		if len(text) > 0 {
			b.WriteString("T")
			b.WriteString(strconv.Itoa(len(text)))
			b.WriteByte(':')
			b.Write(text)
			text = text[:0]
		}
	}
	type frame struct{ next int32 }
	var stack []frame
	stack = append(stack, frame{d.nodes[0].first})
	for len(stack) > 0 {
		top := &stack[len(stack)-1]
		if top.next < 0 {
			flush()
			b.WriteString(")")
			stack = stack[:len(stack)-1]
			continue
		}
		id := top.next
		top.next = d.nodes[id].next
		r := &d.nodes[id]
		switch r.kind {
		case TextNode:
			text = append(text, d.strBytes(r.data)...)
		case CommentNode:
			flush()
			b.WriteString("C" + strconv.Itoa(int(r.data.n)) + ":")
			b.Write(d.strBytes(r.data))
		case ProcessingInstructionNode:
			flush()
			b.WriteString("P" + d.atomString(r.name) + ":")
			b.Write(d.strBytes(r.data))
		case DoctypeNode:
			flush()
			dt := d.doctypes[r.aux]
			b.WriteString("D" + d.str(dt.name) + "|" + d.str(dt.public) + "|" + d.str(dt.system))
		case ElementNode:
			flush()
			b.WriteString("E" + strconv.Itoa(int(r.ns)) + d.atomString(r.name))
			for i := int32(0); i < int32(r.nattr); i++ {
				a := &d.attrs[r.attr+i]
				b.WriteString(" " + strconv.Itoa(int(a.ns)) + d.atomString(a.name) + "=" + strconv.Itoa(int(a.value.n)) + ":")
				b.Write(d.strBytes(a.value))
			}
			b.WriteString("(")
			if r.ns == HTML && r.name == atom.Selectedcontent {
				b.WriteString(")")
				continue
			}
			c := content(d, id)
			stack = append(stack, frame{d.nodes[c].first})
		}
	}
	flush()
	return b.String()
}
