package onehtml

import (
	"slices"
	"strings"
	"sync"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/atom"
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/cond"
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/selector"
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/style"
)

// Contrast is the value of the prefers-contrast media feature.
type Contrast string

// The values of prefers-contrast. The zero value is no preference.
const (
	ContrastNoPreference Contrast = ""
	ContrastMore         Contrast = "more"
	ContrastLess         Contrast = "less"
	ContrastCustom       Contrast = "custom"
)

// FocusSource says how the focused element got focus, which decides
// :focus-visible.
type FocusSource uint8

// Focus sources.
const (
	// FocusKeyboard is focus by keyboard (or any non-pointer means): the
	// element matches :focus-visible.
	FocusKeyboard FocusSource = iota
	// FocusPointer is focus by mouse, touch or pen: the element matches
	// :focus-visible only when it takes text input (a text field, a textarea
	// or an editing host), as browsers document it.
	FocusPointer
)

// PointerKind is the value of the pointer and any-pointer media features.
type PointerKind string

// The values of pointer and any-pointer. The zero value is a fine pointer, as
// on a desktop.
const (
	PointerFine   PointerKind = ""
	PointerCoarse PointerKind = "coarse"
	PointerNone   PointerKind = "none"
)

// StyleContext is what the cascade needs to know about the output and the
// user: the media features that @media rules read, and the interaction state
// that :hover, :focus and the like read. The zero value is a 1280 x 720
// light-scheme screen with no preferences and nothing hovered, focused or
// active.
type StyleContext struct {
	// Print evaluates media queries for the print media type instead of screen.
	Print bool
	// ViewportWidth and ViewportHeight are the viewport in CSS px (default
	// 1280 x 720). They decide the width and height media features and the
	// viewport units.
	ViewportWidth, ViewportHeight float64
	// MediaWidth and MediaHeight, when positive, are the size the width and
	// height media features (and lengths inside a media query) see instead of
	// the viewport. A paged output sets them to the default page area, the
	// page size less the default margins, while ViewportWidth and
	// ViewportHeight stay the actual page area that vw, vh and the other
	// viewport units resolve against (Paged Media 3 section 6). Zero, the
	// default, uses the viewport for both.
	MediaWidth, MediaHeight float64
	// DarkScheme is prefers-color-scheme: dark; it also selects the dark side
	// of light-dark().
	DarkScheme bool
	// ReducedMotion is prefers-reduced-motion: reduce.
	ReducedMotion bool
	// Contrast is prefers-contrast.
	Contrast Contrast
	// ForcedColors is forced-colors: active.
	ForcedColors bool
	// DevicePixelRatio is the resolution in device pixels per CSS px, which
	// the resolution media feature reads (default 1).
	DevicePixelRatio float64
	// ReducedTransparency and ReducedData are prefers-reduced-transparency:
	// reduce and prefers-reduced-data: reduce.
	ReducedTransparency, ReducedData bool
	// NoHover and NoAnyHover make the hover and any-hover media features
	// "none" instead of "hover".
	NoHover, NoAnyHover bool
	// Pointer and AnyPointer are the pointer and any-pointer media features
	// (default fine).
	Pointer, AnyPointer PointerKind
	// ColorBits is the display's bits per colour component, which the color
	// media feature reads (default 8). Monochrome makes the display
	// monochrome: color is 0 and monochrome is 8.
	ColorBits  int
	Monochrome bool

	// Focus is the focused element, and FocusSource how it got focus. The
	// element matches :focus, and it and its ancestors match :focus-within.
	Focus       Node
	FocusSource FocusSource
	// Hover is the hovered element. It and its ancestors match :hover, and so
	// does the control a hovered <label> labels.
	Hover Node
	// Active is the element being activated, matched by :active like :hover.
	Active Node
	// TargetFragment is the fragment of the document's URL, without "#", which
	// :target and :target-within read.
	TargetFragment string
	// Forms overrides what the markup says about checked, disabled and
	// indeterminate controls, as the user's changes to a form would.
	Forms FormStates
	// Containers measures query containers for @container rules and the
	// container query units (cqw, cqh, cqi, cqb, cqmin, cqmax). The default,
	// nil, knows no sizes: size conditions never match and the units measure
	// the small viewport; style() container queries need no sizes and work
	// either way. See [ContainerSizer] and [Styles.WithContainerSizes].
	Containers ContainerSizer
}

func (c *StyleContext) env(scripting bool) cond.Env {
	w, h := c.ViewportWidth, c.ViewportHeight
	if c.MediaWidth > 0 {
		w = c.MediaWidth
	}
	if c.MediaHeight > 0 {
		h = c.MediaHeight
	}
	return cond.Env{
		Print: c.Print, Width: w, Height: h, Dark: c.DarkScheme,
		ReducedMotion: c.ReducedMotion, Contrast: string(c.Contrast), ForcedColors: c.ForcedColors,
		Scripting: scripting, DevicePixelRatio: c.DevicePixelRatio,
		ReducedTransparency: c.ReducedTransparency, ReducedData: c.ReducedData,
		HoverNone: c.NoHover, AnyHoverNone: c.NoAnyHover,
		Pointer: string(c.Pointer), AnyPointer: string(c.AnyPointer),
		ColorBits: c.ColorBits, Monochrome: c.Monochrome,
	}
}

// engine is everything about a document's styles that does not depend on the
// interaction state: the rules, and the shared table of computed styles.
type engine struct {
	env cond.Env
	// vw and vh are the viewport the table measures vw and vh units against;
	// they differ from the media size when that is set.
	vw, vh float64
	cfg    *styleConfig // how the sources were gathered, for gathering them again after an edit
	sheets []SheetInfo
	diags  []StyleDiagnostic
	sets   []*ruleSet
	author *ruleSet
	table  *style.Table
	cq     bool // some rule is inside an @container rule

	// shadow is true for a document with shadow roots. ntree counts the trees
	// (the document and every root), and rootRank gives each root its rank in
	// shadow-including tree order.
	shadow   bool
	ntree    int32
	rootRank map[int32]int32

	mu     sync.Mutex
	inline map[string][]*style.Declaration
	hints  map[string]*style.Declaration

	kfOnce sync.Once
	kf     map[string]*kfRule           // winning @keyframes rule of each name in the document tree, built on first use
	kfTree map[int32]map[string]*kfRule // the same for each shadow root, by root id

	ptOnce sync.Once
	pt     map[string]*ptRule // winning @position-try rule of each name, built on first use

	sensOnce sync.Once
	buttons  sync.Once
	buttoned bool
	sens     *sensitivity // what the rules read; built by the first restyle
}

// Styles is the cascade of one document under one [StyleContext]: it gives
// every element its computed style, and the rules that matched it. Elements
// are computed on first use, with their ancestors, and kept. A Styles is safe
// for concurrent use.
type Styles struct {
	doc *Document
	ctx StyleContext
	eng *engine

	mu      sync.Mutex
	styles  []*style.Style
	matcher *Matcher
	stamps  [][]int32
	gen     int32
	cand    [][]entry
	matched []matchedRule
	entries []sentry
	out     []*style.Declaration

	cqInfos   map[int32]*cqInfo
	cqResults map[cqKey]bool

	focusWithin, hover, active map[int32]bool
	hl                         map[int32]*style.Style // ::selection styles by element, nil for none
}

type matchedRule struct {
	r    *rule
	spec selector.Specificity
	prox int32 // hops from the scoping root of an @scope rule; noScope otherwise
}

// noScope is the proximity of a declaration outside any @scope rule: infinite,
// so any scoped declaration of equal specificity wins over it.
const noScope = 1<<31 - 1

// maxScopeHops bounds how far up from an element the scoping roots of an
// @scope rule are looked for.
const maxScopeHops = 1024

// skey orders declarations in the cascade (CSS Cascade 5, section 6.1): the
// origin and importance group, then element-attached styles, then the layer,
// the specificity and the order of appearance.
type skey struct {
	group, layer int32
	inline       bool
	spec         selector.Specificity
	prox         int32
	order        int32
	// ctx is the context rank (Cascade 5, section 6.1): after the origin and
	// importance, a declaration from an earlier tree beats one from a later
	// tree, and for !important declarations the later tree wins. It is 0
	// everywhere in a document without shadow trees.
	ctx int32
}

func cmpKey(a, b *skey) int {
	switch {
	case a.group != b.group:
		return cmp32(a.group, b.group)
	case a.ctx != b.ctx:
		return cmp32(a.ctx, b.ctx)
	case a.inline != b.inline:
		if b.inline {
			return -1
		}
		return 1
	case a.layer != b.layer:
		return cmp32(a.layer, b.layer)
	}
	if c := a.spec.Compare(b.spec); c != 0 {
		return c
	}
	if a.prox != b.prox {
		return cmp32(b.prox, a.prox) // fewer hops is stronger
	}
	return cmp32(a.order, b.order)
}

func cmp32(a, b int32) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

type sentry struct {
	d *style.Declaration
	k skey
}

// Style builds the cascade for the document: the HTML standard's default
// style sheet, the document's <style> elements, linked sheets the caller
// supplies, @import from them, and the style attributes, under the context
// [WithStyleContext] gives (by default a 1280 x 720 light-scheme screen with no
// interaction state). Nothing is computed until an element is asked for.
// Sheets the caller does not supply are reported by [Styles.Diagnostics] and
// otherwise ignored. On a nil or zero Document it returns the styles of an
// empty document.
func (d *Document) Style(opts ...StyleOption) *Styles {
	cfg := &styleConfig{}
	for _, f := range opts {
		if f != nil {
			f(cfg)
		}
	}
	if d == nil || len(d.nodes) == 0 {
		d = emptyDocument()
	}
	return d.styleWith(cfg.ctx, cfg)
}

var emptyDoc = sync.OnceValue(func() *Document {
	d, _ := ParseBytes(nil)
	return d
})

func emptyDocument() *Document { return emptyDoc() }

func (d *Document) styleWith(ctx StyleContext, cfg *styleConfig) *Styles {
	env := ctx.env(d.scripting)
	g := &gather{doc: d, cfg: cfg, env: env, lim: cfg.limits.effective()}
	g.run()
	e := &engine{
		env: env, vw: ctx.ViewportWidth, vh: ctx.ViewportHeight, cfg: cfg, sheets: g.sheets, diags: g.diags, author: g.author,
		inline: map[string][]*style.Declaration{},
		hints:  map[string]*style.Declaration{},
		cq:     g.hasContainerRules,
	}
	e.table = style.NewTable(&style.Context{ViewportWidth: ctx.ViewportWidth, ViewportHeight: ctx.ViewportHeight, DarkScheme: ctx.DarkScheme, Registered: g.registered, Metrics: styleMetrics(cfg.metrics)})
	for _, rs := range []*ruleSet{g.ua, g.quirks, g.user, g.author} {
		if rs != nil {
			e.sets = append(e.sets, rs)
		}
	}
	if g.shadowTree > 0 {
		e.shadow, e.ntree = true, g.shadowTree+1
		e.rootRank = map[int32]int32{}
		for _, rs := range g.shadowSets {
			e.sets = append(e.sets, rs)
			e.rootRank[rs.root] = rs.tree
		}
	}
	return newStyles(d, ctx, e)
}

func newStyles(d *Document, ctx StyleContext, e *engine) *Styles {
	s := &Styles{doc: d, ctx: ctx, eng: e}
	s.styles = make([]*style.Style, len(d.nodes))
	s.stamps = make([][]int32, len(e.sets))
	for i, rs := range e.sets {
		s.stamps[i] = make([]int32, len(rs.rules))
	}
	opts := []QueryOption{WithState(s.interaction)}
	if ctx.TargetFragment != "" {
		opts = append(opts, WithTargetFragment(ctx.TargetFragment))
	}
	if ctx.Forms.Len() > 0 {
		opts = append(opts, WithFormStates(ctx.Forms))
	}
	s.matcher = NewMatcher(opts...)
	s.focusWithin = s.ancestorsOf(ctx.Focus, false)
	s.hover = s.ancestorsOf(ctx.Hover, true)
	s.active = s.ancestorsOf(ctx.Active, true)
	return s
}

// ancestorsOf is the set of an element and its ancestors. With labels it adds
// the control a label labels when the element is inside a label (HTML, the
// :hover and :active pseudo-classes).
func (s *Styles) ancestorsOf(n Node, labels bool) map[int32]bool {
	if n.doc != s.doc || n.Kind() != ElementNode {
		return nil
	}
	m := map[int32]bool{}
	d := s.doc
	add := func(id int32) {
		for ; id >= 0 && d.nodes[id].kind == ElementNode; id = d.nodes[id].parent {
			m[id] = true
		}
	}
	add(n.id)
	if labels {
		for p := n.id; p >= 0 && d.nodes[p].kind == ElementNode; p = d.nodes[p].parent {
			if d.nodes[p].ns == HTML && d.atomString(d.nodes[p].name) == "label" {
				if c := s.labelControl(p); c >= 0 {
					add(c)
				}
				break
			}
		}
	}
	return m
}

// labelControl finds the labeled control of a label: the element its for
// attribute names, else its first labelable descendant.
func (s *Styles) labelControl(label int32) int32 {
	d := s.doc
	labelable := func(id int32) bool {
		r := &d.nodes[id]
		if r.kind != ElementNode || r.ns != HTML {
			return false
		}
		switch d.atomString(r.name) {
		case "button", "meter", "output", "progress", "select", "textarea":
			return true
		case "input":
			v, _ := d.h(id).Get("type")
			return asciiLowerString(v) != "hidden"
		}
		return false
	}
	if f, ok := d.h(label).Get("for"); ok {
		for n := range d.Root().Descendants() {
			if v, ok := n.Get("id"); ok && v == f {
				if labelable(n.id) {
					return n.id
				}
				return -1
			}
		}
		return -1
	}
	for n := range d.h(label).Descendants() {
		if labelable(n.id) {
			return n.id
		}
	}
	return -1
}

// interaction answers the matcher's questions about hover, focus and activity.
func (s *Styles) interaction(n Node, st InteractionState) bool {
	switch st {
	case StateHover:
		return s.hover[n.id]
	case StateActive:
		return s.active[n.id]
	case StateFocus:
		return s.ctx.Focus.doc == s.doc && s.ctx.Focus.id == n.id
	case StateFocusWithin:
		return s.focusWithin[n.id]
	case StateFocusVisible:
		if s.ctx.Focus.doc != s.doc || s.ctx.Focus.id != n.id {
			return false
		}
		return s.ctx.FocusSource == FocusKeyboard || s.takesTextInput(n)
	}
	return false
}

func (s *Styles) takesTextInput(n Node) bool {
	switch {
	case n.Is("textarea"):
		return true
	case n.Is("input"):
		t, _ := n.Get("type")
		switch asciiLowerString(strings.TrimSpace(t)) {
		case "", "text", "search", "url", "tel", "email", "password", "number", "date", "month", "week", "time", "datetime-local":
			return true
		}
		return false
	}
	for p := n.id; p >= 0 && s.doc.nodes[p].kind == ElementNode; p = s.doc.nodes[p].parent {
		if v, ok := s.doc.h(p).Get("contenteditable"); ok {
			switch asciiLowerString(v) {
			case "", "true", "plaintext-only":
				return true
			case "false":
				return false
			}
		}
	}
	return false
}

// Context returns the context the styles were computed under.
func (s *Styles) Context() StyleContext {
	if s == nil {
		return StyleContext{}
	}
	return s.ctx
}

// ok reports whether s was made by [Document.Style]; a nil or zero Styles
// answers every question with nothing.
func (s *Styles) ok() bool { return s != nil && s.eng != nil && s.doc != nil }

// Sheets lists the style sheets that took part, in order of appearance. Index
// 0 stands for the user agent sheet.
func (s *Styles) Sheets() []SheetInfo {
	if !s.ok() {
		return nil
	}
	return slices.Clone(s.eng.sheets)
}

// Diagnostics lists what could not be read: sheets the caller did not supply,
// import cycles and limits.
func (s *Styles) Diagnostics() []StyleDiagnostic {
	if !s.ok() {
		return nil
	}
	return slices.Clone(s.eng.diags)
}

// WithContext returns the styles under another context. When only the
// interaction state differs (hover, focus, active, target) the rules and
// shared styles are reused and elements are computed again on demand; a change
// of media features or of the viewport size gathers the style sources again,
// using opts, because viewport units are measured in the shared styles.
func (s *Styles) WithContext(ctx StyleContext, opts ...StyleOption) *Styles {
	if !s.ok() {
		return nil
	}
	if ctx.env(s.doc.scripting) == s.eng.env && ctx.ViewportWidth == s.eng.vw && ctx.ViewportHeight == s.eng.vh {
		return newStyles(s.doc, ctx, s.eng)
	}
	return s.doc.Style(append(opts[:len(opts):len(opts)], WithStyleContext(ctx))...)
}

// ComputedStyle is the computed style of one element: the values
// getComputedStyle gives, as the CSSOM serializes them.
type ComputedStyle struct {
	st *style.Style
}

// Get returns the computed value of a property by its lower-case name
// ("background-color"), or of a custom property by its name with "--". Values
// that depend on layout (a width as a percentage of its container) stay as
// specified. A custom property that is unset or invalid, and an unknown
// property, give "".
func (c *ComputedStyle) Get(name string) string {
	if c == nil || c.st == nil {
		return ""
	}
	return c.st.Get(name)
}

// IsCurrentColor reports whether the computed value of a colour property other
// than color is the keyword currentcolor, which [ComputedStyle.Get] resolves.
func (c *ComputedStyle) IsCurrentColor(name string) bool {
	return c != nil && c.st != nil && c.st.IsCurrentColor(name)
}

// SpecifiedDisplay returns the element's display as declared, in the short form
// [ComputedStyle.Get] uses ("inline-flex", "table-cell", "block"), before the
// blockification a float, an absolutely positioned element, the root element or
// a flex or grid item gets (CSS Display 3 section 2.7). Get("display") reports
// the blockified value, so a float declared inline-flex reads "flex" there and
// "inline-flex" here, which is what a consumer needs to know its inner display
// type (flex, grid, table, flow-root, ...). Without any of those conditions
// the two agree. An inherited display is the parent's computed value, as the
// CSS-wide keyword defines it. A nil or zero ComputedStyle gives "".
func (c *ComputedStyle) SpecifiedDisplay() string {
	if c == nil || c.st == nil {
		return ""
	}
	return c.st.SpecifiedDisplay()
}

// CustomNames returns the names of the custom properties that have a value,
// sorted.
func (c *ComputedStyle) CustomNames() []string {
	if c == nil || c.st == nil {
		return nil
	}
	return c.st.CustomNames()
}

// DeclaredProperties returns the names of the properties some declaration set
// for this element, in the property table's order. Inherited and initial
// values are not listed; [ComputedStyle.Get] reads them all.
func (c *ComputedStyle) DeclaredProperties() []string {
	if c == nil || c.st == nil {
		return nil
	}
	ps := c.st.DeclaredProps()
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = p.Name()
	}
	return out
}

// ComputedStyle returns the computed style of an element, computing it and its
// ancestors on first use. It is nil for a node that is not an element of the
// document.
func (s *Styles) ComputedStyle(n Node) *ComputedStyle {
	if !s.ok() || n.doc != s.doc || n.Kind() != ElementNode {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return &ComputedStyle{s.get(n.id)}
}

// get computes the style of element id after its ancestors, without recursion.
func (s *Styles) get(id int32) *style.Style {
	d := s.doc
	if len(s.styles) < len(d.nodes) {
		s.styles = append(s.styles, make([]*style.Style, len(d.nodes)-len(s.styles))...)
	}
	if st := s.styles[id]; st != nil {
		return st
	}
	var chain []int32
	for x := id; x >= 0 && d.nodes[x].kind == ElementNode && s.styles[x] == nil; x = s.flatParent(x) {
		chain = append(chain, x)
	}
	for i := len(chain) - 1; i >= 0; i-- {
		x := chain[i]
		var parent *style.Style
		if p := s.flatParent(x); p >= 0 && d.nodes[p].kind == ElementNode {
			parent = s.styles[p]
		}
		s.styles[x] = s.computeFor(x, parent, s.winners(x), false)
	}
	return s.styles[id]
}

// winners returns the declarations that apply to element id in ascending
// order of precedence. The slice is reused by the next call.
func (s *Styles) winners(id int32) []*style.Declaration {
	n := s.doc.h(id)
	s.matchRules(n)
	e := s.entries[:0]
	for _, m := range s.matched {
		r := m.r
		for _, d := range r.decls {
			e = append(e, sentry{d, skey{d.Group, d.Layer, false, m.spec, m.prox, r.order, s.eng.ctxRank(r.set.tree, d.Important)}})
		}
	}
	e = s.eng.hintEntries(n, e)
	e = s.eng.inlineEntries(n, e, s.eng.ctxRankOf(s.treeRank(id), false), s.eng.ctxRankOf(s.treeRank(id), true))
	if len(e) > 1 {
		slices.SortStableFunc(e, func(a, b sentry) int { return cmpKey(&a.k, &b.k) })
	}
	s.entries = e
	out := s.out[:0]
	for i := range e {
		out = append(out, e[i].d)
	}
	s.out = out
	return out
}

// matchRules finds the style rules that match n and leaves them in s.matched,
// the rules of each origin in order of appearance.
func (s *Styles) matchRules(n Node) {
	s.matched = s.matched[:0]
	d := s.doc
	r := &d.nodes[n.id]
	nr, host := s.shadowPlace(n.id)
	for si, rs := range s.eng.sets {
		s.gen++
		gen := s.gen
		stamp := s.stamps[si]
		base := len(s.matched)
		cand := s.cand[:0]
		applies := s.setApplies(rs, nr, host)
		if applies && (len(rs.byID) > 0 || len(rs.byClass) > 0 || len(rs.byAttr) > 0) {
			for i := int32(0); i < int32(r.nattr); i++ {
				at := &d.attrs[r.attr+i]
				if at.ns == NoNamespace && at.name == atomID && len(rs.byID) > 0 {
					if es := rs.byID[asciiLowerString(d.str(at.value))]; len(es) > 0 {
						cand = append(cand, es)
					}
				}
				if at.ns == NoNamespace && at.name == atomClass && len(rs.byClass) > 0 {
					v := d.strBytes(at.value)
					for i := 0; i < len(v); {
						for i < len(v) && isASCIISpace(v[i]) {
							i++
						}
						j := i
						for j < len(v) && !isASCIISpace(v[j]) {
							j++
						}
						if j > i {
							if es := lookupFold(rs.byClass, v[i:j]); len(es) > 0 {
								cand = append(cand, es)
							}
						}
						i = j
					}
				}
				if len(rs.byAttr) > 0 {
					if es := rs.byAttr[asciiLowerString(d.atomString(at.name))]; len(es) > 0 {
						cand = append(cand, es)
					}
				}
			}
		}
		if es := rs.byType[asciiLowerString(d.atomString(r.name))]; len(es) > 0 && applies {
			cand = append(cand, es)
		}
		if len(rs.other) > 0 && applies {
			cand = append(cand, rs.other)
		}
		s.cand = cand
		for _, es := range cand {
			for k := range es {
				e := &es[k]
				if stamp[e.r.idx] == gen {
					// Another item of the same rule matched already; keep the strongest.
					j := s.findMatched(base, e.r)
					if e.spec.Compare(s.matched[j].spec) > 0 {
						if ok, prox := s.itemMatches(e, n); ok {
							s.matched[j].spec, s.matched[j].prox = e.spec, prox
						}
					}
					continue
				}
				if ok, prox := s.itemMatches(e, n); ok {
					stamp[e.r.idx] = gen
					s.matched = append(s.matched, matchedRule{e.r, e.spec, prox})
				}
			}
		}
		if len(rs.cross) > 0 {
			s.matchCross(rs, n, nr, base, gen, stamp)
		}
		slices.SortFunc(s.matched[base:], func(a, b matchedRule) int { return cmp32(a.r.order, b.r.order) })
	}
}

// itemMatches tests one complex selector of a rule against n. For a rule in
// @scope it looks for the nearest scoping root that n is in scope of, and
// matches :scope as that root; the second result is its distance.
func (s *Styles) itemMatches(e *entry, n Node) (bool, int32) {
	ok, prox := s.itemMatchesSelector(e, n)
	if ok && len(e.r.cq) > 0 && !s.containerQueriesMatch(e.r.cq, n, e.r.sel.items[e.item].pseudo != nil) {
		return false, noScope
	}
	return ok, prox
}

func (s *Styles) itemMatchesSelector(e *entry, n Node) (bool, int32) {
	sc := e.r.scope
	if sc == nil {
		return s.matcher.matchItemTree(e.r.sel, int(e.item), n, e.r.set.root), noScope
	}
	d := s.doc
	hops := int32(0)
	// A rule from a shadow root also scopes to the host above the root: the
	// host is the scoping root of @scope (:host).
	up := func(a int32) int32 {
		p := d.nodes[a].parent
		if p >= 0 && p == e.r.set.root && d.nodes[p].kind == ShadowRootNode {
			return d.nodes[p].aux
		}
		return p
	}
	for a := n.id; a >= 0 && d.nodes[a].kind == ElementNode && hops <= maxScopeHops; a, hops = up(a), hops+1 {
		if !s.isScopeRoot(sc, a, e.r.set.root) {
			continue
		}
		if sc.end != nil && s.beyondLimit(sc, a, n.id) {
			continue
		}
		if s.matcher.matchItemScopedTree(e.r.sel, int(e.item), n, a, e.r.set.root) {
			return true, hops
		}
	}
	return false, noScope
}

// isScopeRoot reports whether a is a scoping root of sc. The start selector is
// matched as part of the tree whose sheet holds the rule, so a rule inside a
// shadow root can name its host with :host (CSS Scoping, section 3.1).
func (s *Styles) isScopeRoot(sc *scopeSpec, a, treeRoot int32) bool {
	if sc.start == nil {
		return a == sc.implicit
	}
	for i := range sc.start.items {
		if s.matcher.matchItemTree(sc.start, i, s.doc.h(a), treeRoot) {
			return true
		}
	}
	return false
}

// beyondLimit reports whether the element n, in the subtree of scoping root
// a, is a scoping limit or below one.
func (s *Styles) beyondLimit(sc *scopeSpec, a, n int32) bool {
	d := s.doc
	for x := n; x >= 0 && x != a && d.nodes[x].kind == ElementNode; x = d.nodes[x].parent {
		if s.matcher.matchItemScoped(sc.end, 0, s.doc.h(x), a) {
			return true
		}
		for i := 1; i < len(sc.end.items); i++ {
			if s.matcher.matchItemScoped(sc.end, i, s.doc.h(x), a) {
				return true
			}
		}
	}
	return false
}

func (s *Styles) findMatched(base int, r *rule) int {
	for j := base; j < len(s.matched); j++ {
		if s.matched[j].r == r {
			return j
		}
	}
	return base
}

// lookupFold finds the bucket for a class name, which the index files in lower case.
func lookupFold(m map[string][]entry, tok []byte) []entry {
	for _, c := range tok {
		if 'A' <= c && c <= 'Z' {
			return m[asciiLowerString(string(tok))]
		}
	}
	return m[string(tok)]
}

// inlineEntries adds the declarations of the element's style attribute.
func (e *engine) inlineEntries(n Node, out []sentry, ctxNormal, ctxImportant int32) []sentry {
	r := n.rec()
	var text string
	found := false
	for i := int32(0); i < int32(r.nattr); i++ {
		at := &n.doc.attrs[r.attr+i]
		if at.ns == NoNamespace && at.name == atom.Style {
			text, found = n.doc.str(at.value), true
			break
		}
	}
	if !found || strings.TrimSpace(text) == "" {
		return out
	}
	e.mu.Lock()
	ds, ok := e.inline[text]
	if !ok {
		ds = style.ParseInline(text, n.doc.dialect())
		if f := e.cfg.filter; f != nil {
			ds = slices.DeleteFunc(ds, func(d *style.Declaration) bool { return !f(d.Name(), d.Text()) })
		}
		for _, d := range ds {
			d.Inline = true
			d.Group = groupOf(OriginAuthor, d.Important)
			d.Layer = e.author.unlayered(d.Important)
		}
		e.inline[text] = ds
	}
	e.mu.Unlock()
	for _, d := range ds {
		ctx := ctxNormal
		if d.Important {
			ctx = ctxImportant
		}
		out = append(out, sentry{d, skey{d.Group, d.Layer, true, selector.Specificity{}, noScope, 0, ctx}})
	}
	return out
}

// hintEntries adds the declarations that presentational attributes stand for
// (HTML, "Rendering": the presentational hints). They are author-level, below
// every author rule, and have no specificity. A table's stand for some on its
// cells too.
func (e *engine) hintEntries(n Node, out []sentry) []sentry {
	r := n.rec()
	if (r.ns != HTML && r.ns != SVG) || r.nattr == 0 && !n.Is("td") && !n.Is("th") {
		return out
	}
	hints(n, func(prop, val string) {
		key := prop + "\x00" + val
		e.mu.Lock()
		d, ok := e.hints[key]
		if !ok {
			if t, err := css.Tokenize(val, nil); err == nil {
				d, _ = style.NewDeclaration(prop, t, 0, len(t.Toks), false)
			}
			if d != nil {
				d.Hint = true
				d.Group, d.Layer = groupAuthorNormal, -1
			}
			e.hints[key] = d
		}
		e.mu.Unlock()
		if d != nil {
			out = append(out, sentry{d, skey{d.Group, d.Layer, false, selector.Specificity{}, noScope, -1, 0}})
		}
	})
	return out
}

// MatchedStyleDeclaration is one declaration of a [MatchedRule].
type MatchedStyleDeclaration struct {
	Name      string
	Value     string
	Important bool
}

// MatchedRule is a style rule that matched an element, with the part of the
// cascade it took part in.
type MatchedRule struct {
	// Origin of the sheet the rule is in.
	Origin Origin
	// Sheet is the index in [Styles.Sheets] of the sheet the rule is in.
	Sheet int
	// Selector is the rule's selector list as written (for a nested rule, as
	// written inside its parent).
	Selector string
	// Specificity is that of the selector of the list that matched.
	Specificity Specificity
	// Layer is the dotted name of the cascade layer the rule is in, empty when
	// unlayered; a layer without a name shows as an empty part.
	Layer string
	// Nested is true for a rule nested in another, and for the declarations
	// that follow a nested rule.
	Nested bool
	// Declarations are the rule's valid declarations in source order.
	Declarations []MatchedStyleDeclaration
	// Span is the byte range of the rule in its sheet's text.
	Span Span
}

// MatchedRules returns the style rules that match the element, from the weakest
// to the strongest by origin, layer, specificity and order of appearance
// (!important declarations reorder origins and layers, which this does not
// show). It leaves out the style attribute and presentational hints.
func (s *Styles) MatchedRules(n Node) []MatchedRule {
	if !s.ok() || n.doc != s.doc || n.Kind() != ElementNode {
		return nil
	}
	s.mu.Lock()
	s.matchRules(n)
	ms := slices.Clone(s.matched)
	s.mu.Unlock()
	slices.SortStableFunc(ms, func(a, b matchedRule) int {
		ka := skey{groupOf(a.r.set.origin, false), a.r.set.layerRank(a.r.layer, false), false, a.spec, a.prox, a.r.order, s.eng.ctxRank(a.r.set.tree, false)}
		kb := skey{groupOf(b.r.set.origin, false), b.r.set.layerRank(b.r.layer, false), false, b.spec, b.prox, b.r.order, s.eng.ctxRank(b.r.set.tree, false)}
		return cmpKey(&ka, &kb)
	})
	out := make([]MatchedRule, len(ms))
	for i, m := range ms {
		r := m.r
		mr := MatchedRule{
			Origin: r.set.origin, Sheet: int(r.sheet), Selector: r.text, Specificity: Specificity(m.spec),
			Layer: r.layer.path(), Nested: r.nested, Span: Span{r.span.Start, r.span.End},
		}
		for _, d := range r.decls {
			mr.Declarations = append(mr.Declarations, MatchedStyleDeclaration{d.Name(), d.Text(), d.Important})
		}
		out[i] = mr
	}
	return out
}

// computeFor builds the style of element id from its winning declarations
// under parent. A declaration that uses attr() reads the attributes of the
// element (of the originating element for a pseudo-element).
func (s *Styles) computeFor(id int32, parent *style.Style, decls []*style.Declaration, pseudo bool) *style.Style {
	attrs, cont := style.UsesAttr(decls), s.ctx.Containers != nil && style.UsesContainers(decls)
	if !attrs && !cont {
		return s.eng.table.Compute(parent, decls)
	}
	el := &style.Element{}
	if attrs {
		el.Attrs = s.doc.h(id).Get
	}
	if cont {
		el.Containers = s.containerFunc(id, pseudo)
	}
	return s.eng.table.ComputeElement(parent, decls, el)
}
