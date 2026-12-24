package onehtml

import (
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/selector"
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/style"
)

// The rules of the cascade. A style sheet is flattened into a list of rules in
// order of appearance: every style rule (nested ones included, with their
// selectors resolved against the parent's) with its valid declarations, and
// the cascade layer it belongs to. Conditional group rules whose condition is
// false contribute nothing.

// Origin is the origin of a style sheet in the cascade (CSS Cascade 5, section 6.4).
type Origin uint8

// Origins, from the weakest normal declarations to the strongest.
const (
	// OriginUserAgent is the HTML standard's default style sheet.
	OriginUserAgent Origin = iota
	// OriginUser is a style sheet the caller supplied as the user's.
	OriginUser
	// OriginAuthor is every style sheet of the page, its style attributes and
	// its presentational hints.
	OriginAuthor
)

// String returns "user-agent", "user" or "author".
func (o Origin) String() string {
	switch o {
	case OriginUserAgent:
		return "user-agent"
	case OriginUser:
		return "user"
	}
	return "author"
}

// Cascade groups: origin and importance levels in ascending precedence
// (CSS Cascade 5, section 6.1). They are what style.Declaration.Group carries.
const (
	groupUANormal int32 = iota
	groupUserNormal
	groupAuthorNormal
	groupAuthorImportant
	groupUserImportant
	groupUAImportant
)

func groupOf(o Origin, important bool) int32 {
	switch {
	case o == OriginUserAgent && important:
		return groupUAImportant
	case o == OriginUserAgent:
		return groupUANormal
	case o == OriginUser && important:
		return groupUserImportant
	case o == OriginUser:
		return groupUserNormal
	case important:
		return groupAuthorImportant
	}
	return groupAuthorNormal
}

// layerNode is a cascade layer, or the implicit unlayered level at a node's
// own rules. Layers rank in the order of a post-order walk of the tree, so a
// layer's sublayers come before the layer's own unlayered rules, and the root
// (the unlayered level) comes last.
type layerNode struct {
	name   string
	parent *layerNode
	kids   []*layerNode
	rank   int32
}

const maxLayers = 4096

func (n *layerNode) path() string {
	var parts []string
	for x := n; x != nil && x.parent != nil; x = x.parent {
		parts = append(parts, x.name)
	}
	for i, j := 0, len(parts)-1; i < j; i, j = i+1, j-1 {
		parts[i], parts[j] = parts[j], parts[i]
	}
	return strings.Join(parts, ".")
}

// child finds or creates the named sublayer. An empty name makes an anonymous
// layer, which is never found again.
func (n *layerNode) child(name string, rs *ruleSet) *layerNode {
	if name != "" {
		for _, k := range n.kids {
			if k.name == name {
				return k
			}
		}
	}
	if rs.nlayer >= rs.maxLayers {
		rs.layerOver = true
		return n
	}
	rs.nlayer++
	k := &layerNode{name: name, parent: n}
	n.kids = append(n.kids, k)
	return k
}

// rank numbers the tree in post-order and returns the number of nodes.
func (n *layerNode) rankAll() int32 {
	type frame struct {
		n *layerNode
		i int
	}
	next := int32(0)
	stack := []frame{{n, 0}}
	for len(stack) > 0 {
		f := &stack[len(stack)-1]
		if f.i < len(f.n.kids) {
			k := f.n.kids[f.i]
			f.i++
			stack = append(stack, frame{k, 0})
			continue
		}
		f.n.rank = next
		next++
		stack = stack[:len(stack)-1]
	}
	return next
}

// rule is one style rule with its resolved selector list and valid declarations.
type rule struct {
	sel    *Selector
	text   string // the selector as written
	decls  []*style.Declaration
	order  int32
	layer  *layerNode
	set    *ruleSet
	idx    int32
	sheet  int32
	url    string // the sheet's URL, for Source
	span   css.Span
	nested bool
	scope  *scopeSpec
	cq     []*cqCond // the enclosing @container conditions, all of which must hold
}

// entry files one complex selector of a rule under the key every element it
// can match has.
type entry struct {
	r    *rule
	item int32
	spec selector.Specificity
}

// ruleSet is the rules of one origin with an index by the rightmost compound.
type ruleSet struct {
	origin  Origin
	dialect style.Dialect // of the sheets the set is built from
	rules   []*rule
	layers  *layerNode
	nlayer  int
	order   int32
	kfs     []*kfRule // @keyframes rules in order of appearance
	pts     []*ptRule // @position-try rules in order of appearance
	// maxLayers bounds nlayer; layerOver records that a layer was refused.
	maxLayers int
	layerOver bool

	// root is the shadow root whose tree the sheets of the set belong to, -1
	// for the document and for the user agent and user sets; tree is the
	// set's rank in shadow-including tree order (the document is 0).
	root, tree int32
	// cross holds the items that select across a shadow boundary: those
	// whose pseudo-element is ::slotted() or ::part().
	cross []entry
	// crossPseudo is set when a selector styles a pseudo-element of the
	// elements ::slotted() or ::part() select.
	crossPseudo bool

	byID, byClass, byAttr, byType map[string][]entry
	pseudo                        map[string][]entry // selectors ending in a pseudo-element, by its name
	other                         []entry
	total                         int32 // number of layer ranks
}

func newRuleSet(o Origin) *ruleSet {
	return &ruleSet{origin: o, layers: &layerNode{}, maxLayers: maxLayers, root: -1}
}

// finish ranks the layers, gives every declaration its group and layer rank,
// and builds the index.
func (rs *ruleSet) finish() {
	rs.total = rs.layers.rankAll()
	for _, r := range rs.rules {
		for _, d := range r.decls {
			d.Group = groupOf(rs.origin, d.Important)
			d.Layer = rs.layerRank(r.layer, d.Important)
		}
	}
	rs.byID = map[string][]entry{}
	rs.byClass = map[string][]entry{}
	rs.byAttr = map[string][]entry{}
	rs.byType = map[string][]entry{}
	for _, r := range rs.rules {
		rs.indexPseudo(r)
		for i, c := range r.sel.items {
			if !c.never && (c.slotted != nil || c.part != nil) && c.pkey == "" {
				rs.cross = append(rs.cross, entry{r, int32(i), c.spec})
			}
			if c.never || c.pseudo != nil {
				continue
			}
			rs.add(entry{r, int32(i), c.spec}, c)
		}
	}
}

// layerRank is the rank of declarations in layer l. Important declarations
// reverse the order of layers (Cascade 5, section 6.4.2).
func (rs *ruleSet) layerRank(l *layerNode, important bool) int32 {
	if important {
		return rs.total - 1 - l.rank
	}
	return l.rank
}

func (rs *ruleSet) unlayered(important bool) int32 {
	if important {
		return 0
	}
	return rs.total - 1
}

func (rs *ruleSet) add(e entry, c *cComplex) {
	last := &c.comps[len(c.comps)-1]
	var id, class, attr, typ string
	for i := range last.simples {
		s := &last.simples[i]
		switch s.Kind {
		case selector.KindID:
			if id == "" {
				id = s.lname
			}
		case selector.KindClass:
			if class == "" {
				class = s.lname
			}
		case selector.KindAttribute:
			if attr == "" && s.NSKind != selector.NSNamed && s.NSKind != selector.NSAny {
				attr = s.lname
			}
		case selector.KindType:
			if typ == "" {
				typ = s.lname
			}
		}
	}
	switch {
	case id != "":
		rs.byID[id] = append(rs.byID[id], e)
	case class != "":
		rs.byClass[class] = append(rs.byClass[class], e)
	case attr != "":
		rs.byAttr[attr] = append(rs.byAttr[attr], e)
	case typ != "":
		rs.byType[typ] = append(rs.byType[typ], e)
	default:
		rs.other = append(rs.other, e)
	}
}

// sheetURL is the URL of sheet id, empty when it has none.
func (g *gather) sheetURL(id int32) string {
	if int(id) < len(g.sheets) {
		return g.sheets[id].URL
	}
	return ""
}

// rulesFull reports whether the rule limit is reached, noting it once.
func (g *gather) rulesFull() bool {
	if g.nrules < g.lim.rules {
		return false
	}
	if !g.limitNoted {
		g.limitNoted = true
		g.note(DiagLimit, "", "too many style rules")
	}
	return true
}

// declaration builds the declaration of a declaration node, or reports false
// for one that is invalid or that the caller's filter refuses.
func (g *gather) declaration(sh *css.Sheet, n int, dialect style.Dialect) (*style.Declaration, bool) {
	d, ok := style.FromNode(sh, n, dialect)
	if ok && g.cfg != nil && g.cfg.filter != nil && !g.cfg.filter(d.Name(), d.Text()) {
		return nil, false
	}
	return d, ok
}

// --- building rules from a parsed sheet ---

// Limits of the cascade; see also the options.
const (
	maxRules        = 1 << 20
	maxRuleNesting  = 32
	maxSelectorSize = 1 << 16
)

type builder struct {
	g       *gather
	set     *ruleSet
	sh      *css.Sheet
	sheetID int32
	ns      map[string]string
	scope   *scopeSpec // the enclosing @scope rule, if any
	cq      []*cqCond  // the enclosing @container rules
	// scopeList is the :where(:scope) that stands for the nesting selector in
	// the rules directly inside the @scope rule.
	scopeList *selector.List
}

// scopeSpec is the scoping of an @scope rule (CSS Cascade 6, section 2): the
// scoping roots are the elements that match start, or the parent of the
// <style> element that holds the rule when there is no start; the scoping
// limit, if any, is what end matches.
type scopeSpec struct {
	start    *Selector
	end      *Selector
	implicit int32 // the root when start is nil, -1 for none
}

// buildSheet adds the rules of sheet sh to the set. layer is where unlayered
// rules of the sheet go (an @import with layer() puts them in a layer).
func (g *gather) buildSheet(set *ruleSet, sh *css.Sheet, sheetID int32, layer *layerNode, depth int, stack []string) {
	b := &builder{g: g, set: set, sh: sh, sheetID: sheetID, ns: map[string]string{}}
	importsOK := true
	for c := range sh.Children(css.Root) {
		n := &sh.Nodes[c]
		switch n.Kind {
		case css.NodeQualifiedRule:
			importsOK = false
			b.styleRule(c, nil, layer, 0)
		case css.NodeAtRule:
			name := css.ASCIILower(sh.NodeName(c))
			switch name {
			case "charset":
			case "import":
				if importsOK {
					g.importRule(b, c, layer, depth, stack)
				}
			case "layer":
				if n.Block == css.None { // statement form declares layers, and does not end the import prelude
					b.layerStatement(c, layer)
					continue
				}
				importsOK = false
				b.atRule(c, name, nil, layer, 0)
			case "namespace":
				importsOK = false
				b.namespaceRule(c)
			default:
				importsOK = false
				b.atRule(c, name, nil, layer, 0)
			}
		}
	}
}

func (b *builder) selOptions() *selector.Options {
	return &selector.Options{Namespaces: b.ns, Internal: b.set.origin == OriginUserAgent}
}

func (b *builder) namespaceRule(n int) {
	t := b.sh.Tokens
	lo, hi := b.sh.Prelude(n)
	lo, hi = t.TrimWS(lo, hi)
	prefix := ""
	if lo < hi && t.Kind(lo) == css.Ident {
		prefix = t.Value(lo)
		lo = t.SkipWS(lo+1, hi)
	}
	if lo >= hi {
		return
	}
	var uri string
	switch t.Kind(lo) {
	case css.String, css.URL:
		uri = t.Value(lo)
	case css.Function:
		if t.ValueEquals(lo, "url") {
			if a, bb := t.TrimWS(t.Inner(lo)); a < bb && t.Kind(a) == css.String {
				uri = t.Value(a)
			}
		}
	default:
		return
	}
	b.ns[prefix] = uri
}

// layerStatement handles "@layer a, b.c;".
func (b *builder) layerStatement(n int, layer *layerNode) {
	t := b.sh.Tokens
	lo, hi := b.sh.Prelude(n)
	t.SplitComma(lo, hi, func(a, z int) bool {
		if names, ok := layerName(t, a, z); ok {
			cur := layer
			for _, nm := range names {
				cur = cur.child(nm, b.set)
			}
		}
		return true
	})
}

// layerName parses <layer-name>: idents joined by dots.
func layerName(t *css.Tokens, lo, hi int) ([]string, bool) {
	lo, hi = t.TrimWS(lo, hi)
	var names []string
	i := lo
	for {
		if i >= hi || t.Kind(i) != css.Ident {
			return nil, false
		}
		names = append(names, t.Value(i))
		i++
		if i >= hi {
			return names, true
		}
		if !t.IsDelim(i, '.') {
			return nil, false
		}
		i++
	}
}

// atRule handles a conditional group rule with a block: @media, @supports,
// @layer, and the ones that never apply. parent is the selector list of the
// enclosing style rule, nil at the top level of a sheet.
func (b *builder) atRule(n int, name string, parent *selector.List, layer *layerNode, depth int) {
	sh := b.sh
	t := sh.Tokens
	lo, hi := sh.Prelude(n)
	switch name {
	case "media":
		if !b.g.mediaMatches(t, lo, hi) {
			return
		}
	case "supports":
		if !b.g.supportsMatches(t, lo, hi, b.ns) {
			return
		}
	case "layer":
		a, z := t.TrimWS(lo, hi)
		if a >= z { // anonymous
			layer = layer.child("", b.set)
		} else {
			names, ok := layerName(t, a, z)
			if !ok {
				return
			}
			for _, nm := range names {
				layer = layer.child(nm, b.set)
			}
		}
	case "container":
		c, ok := parseContainerRule(t, lo, hi)
		if !ok || sh.Nodes[n].Block == css.None {
			return
		}
		inner := *b
		inner.cq = append(b.cq[:len(b.cq):len(b.cq)], c)
		inner.block(n, parent, layer, depth+1)
		return
	case "scope":
		if b.scope != nil {
			b.g.note(DiagUnsupportedRule, "", "@scope inside @scope is not applied")
			return
		}
		spec, ok := b.scopePrelude(lo, hi)
		if !ok || sh.Nodes[n].Block == css.None {
			return
		}
		inner := *b
		inner.scope = spec
		inner.scopeList = scopeParent()
		inner.block(n, inner.scopeList, layer, depth+1)
		return
	case "keyframes", "-webkit-keyframes":
		if parent == nil { // inside a style rule it is not a keyframes rule
			b.keyframes(n, name == "-webkit-keyframes", layer)
		}
		return
	case "position-try":
		if parent == nil {
			b.positionTry(n, layer)
		}
		return
	case "property":
		if parent == nil {
			b.g.registerProperty(sh, n)
		}
		return
	default:
		return // @font-face, @page and the like do not style elements
	}
	if sh.Nodes[n].Block == css.None {
		return
	}
	b.block(n, parent, layer, depth+1)
}

// scopeParent is the stand-in for the nesting selector inside @scope:
// :where(:scope), which has no specificity.
func scopeParent() *selector.List {
	sc := selector.Complex{Compounds: []selector.Compound{{Simples: []selector.Simple{{Kind: selector.KindPseudoClass, Class: selector.PseudoScope, Name: "scope"}}}}}
	sc.Specificity = selector.SpecificityOf(&sc)
	w := selector.Simple{Kind: selector.KindPseudoClass, Class: selector.PseudoWhere, Name: "where", Sub: &selector.List{Items: []selector.Complex{sc}}}
	cx := selector.Complex{Compounds: []selector.Compound{{Simples: []selector.Simple{w}}}}
	cx.Specificity = selector.SpecificityOf(&cx)
	return &selector.List{Items: []selector.Complex{cx}}
}

// scopePrelude parses "(<start>)? [to (<end>)]?". The end is relative to the
// scoping root.
func (b *builder) scopePrelude(lo, hi int) (*scopeSpec, bool) {
	t := b.sh.Tokens
	spec := &scopeSpec{implicit: -1}
	i := t.SkipWS(lo, hi)
	if i < hi && t.Kind(i) == css.LParen {
		a, z := t.Inner(i)
		l, err := selector.ParseTokens(t, a, z, b.selOptions(), false)
		if err != nil {
			return nil, false
		}
		if r := resolveNesting(l, nil, false); r != nil {
			spec.start = newSelectorFromList(r)
		} else {
			return nil, false
		}
		i = t.SkipWS(t.Next(i), hi)
	} else if owner := b.g.sheetOwner(b.sheetID); owner.Valid() {
		if p := owner.Parent(); p.Kind() == ElementNode {
			spec.implicit = p.id
		}
	}
	if i < hi {
		if t.Kind(i) != css.Ident || !t.ValueEquals(i, "to") {
			return nil, false
		}
		i = t.SkipWS(i+1, hi)
		if i >= hi || t.Kind(i) != css.LParen {
			return nil, false
		}
		a, z := t.Inner(i)
		l, err := selector.ParseTokens(t, a, z, b.selOptions(), true)
		if err != nil {
			return nil, false
		}
		r := resolveNesting(l, scopeParent(), true)
		if r == nil {
			return nil, false
		}
		spec.end = newSelectorFromList(r)
		if t.SkipWS(t.Next(i), hi) < hi {
			return nil, false
		}
	}
	return spec, true
}

// block processes the contents of a group rule or style rule block: nested
// rules, and declarations, which only a parent selector can give a home.
func (b *builder) block(n int, parent *selector.List, layer *layerNode, depth int) {
	if depth > maxRuleNesting {
		return
	}
	var run []*style.Declaration
	flush := func() {
		if len(run) > 0 && parent != nil {
			b.emit(nestedDeclSelector(parent), "&", run, layer, b.sh.NodeSpan(n), true)
		}
		run = nil
	}
	for c := range b.sh.Children(n) {
		switch b.sh.Nodes[c].Kind {
		case css.NodeDeclaration:
			if parent != nil {
				if d, ok := b.g.declaration(b.sh, c, b.set.dialect); ok {
					run = append(run, d)
				}
			}
		case css.NodeQualifiedRule:
			flush()
			b.styleRule(c, parent, layer, depth)
		case css.NodeAtRule:
			flush()
			name := css.ASCIILower(b.sh.NodeName(c))
			if name == "layer" && b.sh.Nodes[c].Block == css.None {
				if parent == nil {
					b.layerStatement(c, layer)
				}
				continue
			}
			b.atRule(c, name, parent, layer, depth)
		}
	}
	flush()
}

// styleRule builds the rule of a qualified rule node and its nested rules.
func (b *builder) styleRule(n int, parent *selector.List, layer *layerNode, depth int) {
	if depth > maxRuleNesting || b.g.rulesFull() {
		return
	}
	sh := b.sh
	t := sh.Tokens
	lo, hi := sh.Prelude(n)
	list, err := selector.ParseTokens(t, lo, hi, b.selOptions(), parent != nil)
	if err != nil {
		return // an invalid selector drops the rule and everything nested in it
	}
	if len(list.Items) == 0 {
		return
	}
	text := strings.TrimSpace(t.Text(lo, hi))
	resolved := resolveNesting(list, parent, parent != nil && parent == b.scopeList)
	if resolved == nil {
		return
	}
	var run []*style.Declaration
	first := true
	flush := func() {
		if len(run) > 0 {
			b.emit(resolved, text, run, layer, sh.NodeSpan(n), !first)
		}
		run = nil
		first = false
	}
	self := resolved
	for c := range sh.Children(n) {
		switch sh.Nodes[c].Kind {
		case css.NodeDeclaration:
			if d, ok := b.g.declaration(sh, c, b.set.dialect); ok {
				run = append(run, d)
			}
		case css.NodeQualifiedRule:
			flush()
			b.styleRule(c, self, layer, depth+1)
		case css.NodeAtRule:
			flush()
			name := css.ASCIILower(sh.NodeName(c))
			if name == "layer" && sh.Nodes[c].Block == css.None {
				continue
			}
			b.atRule(c, name, self, layer, depth+1)
		}
	}
	flush()
}

// emit adds a rule over the selector list with the given declarations.
func (b *builder) emit(l *selector.List, text string, decls []*style.Declaration, layer *layerNode, span css.Span, nested bool) {
	if b.g.rulesFull() {
		return
	}
	b.g.nrules++
	set := b.set
	r := &rule{
		sel:    newSelectorFromList(l),
		text:   text,
		decls:  decls,
		order:  set.order,
		layer:  layer,
		set:    set,
		idx:    int32(len(set.rules)),
		sheet:  b.sheetID,
		url:    b.g.sheetURL(b.sheetID),
		span:   span,
		nested: nested,
		scope:  b.scope,
		cq:     b.cq,
	}
	if len(b.cq) > 0 {
		b.g.hasContainerRules = true
	}
	set.order++
	set.rules = append(set.rules, r)
	for _, d := range decls {
		d.Owner = r
	}
}

// newSelectorFromList compiles a selector list that was built or rewritten
// after parsing.
func newSelectorFromList(l *selector.List) *Selector {
	c := compiler{}
	return &Selector{list: l, items: c.list(l).items}
}

// --- nesting (CSS Nesting 1) ---

// resolveNesting rewrites the items of list so that every nesting selector is
// :is(parent), the parent's selector list, or :scope at the top level; an item
// of a nested rule that has no nesting selector is made relative to it.
func resolveNesting(list *selector.List, parent *selector.List, scoped bool) *selector.List {
	var amp selector.Simple
	if parent == nil {
		amp = selector.Simple{Kind: selector.KindPseudoClass, Class: selector.PseudoScope, Name: "scope"}
	} else {
		amp = selector.Simple{Kind: selector.KindPseudoClass, Class: selector.PseudoIs, Name: "is", Sub: isList(parent)}
	}
	out := &selector.List{Items: make([]selector.Complex, 0, len(list.Items))}
	size := 0
	for i := range list.Items {
		it := &list.Items[i]
		if it.Invalid {
			continue
		}
		nc := rewriteComplex(it, &amp)
		if parent != nil && it.Relative {
			firstComb := it.Compounds[0].Comb
			if firstComb != selector.CombDescendant || !(complexHasNesting(it) || scoped && complexHasScope(it)) {
				// Prepend "&" joined by the leading combinator.
				head := selector.Compound{Comb: selector.CombNone, Simples: []selector.Simple{amp}}
				nc.Compounds[0].Comb = firstComb
				nc.Compounds = append([]selector.Compound{head}, nc.Compounds...)
			} else {
				nc.Compounds[0].Comb = selector.CombNone
			}
		}
		nc.Relative = false
		nc.Specificity = selector.SpecificityOf(&nc)
		for _, cp := range nc.Compounds {
			size += len(cp.Simples)
		}
		if size > maxSelectorSize {
			return nil
		}
		out.Items = append(out.Items, nc)
	}
	if len(out.Items) == 0 {
		return nil
	}
	return out
}

// isList is the parent's list as :is() takes it: items that end in a
// pseudo-element are left out, since :is() cannot hold them.
func isList(parent *selector.List) *selector.List {
	ok := true
	for i := range parent.Items {
		if parent.Items[i].PseudoElement() != nil {
			ok = false
		}
	}
	if ok {
		return parent
	}
	l := &selector.List{}
	for i := range parent.Items {
		if parent.Items[i].PseudoElement() == nil {
			l.Items = append(l.Items, parent.Items[i])
		}
	}
	return l
}

func nestedDeclSelector(parent *selector.List) *selector.List {
	amp := selector.Simple{Kind: selector.KindPseudoClass, Class: selector.PseudoIs, Name: "is", Sub: isList(parent)}
	cx := selector.Complex{Compounds: []selector.Compound{{Simples: []selector.Simple{amp}}}}
	cx.Specificity = selector.SpecificityOf(&cx)
	return &selector.List{Items: []selector.Complex{cx}}
}

// complexHasScope reports whether the complex selector mentions :scope, which
// in @scope stands where "&" does and needs no implied prefix.
func complexHasScope(c *selector.Complex) bool {
	for i := range c.Compounds {
		for j := range c.Compounds[i].Simples {
			s := &c.Compounds[i].Simples[j]
			if s.Kind == selector.KindPseudoClass && s.Class == selector.PseudoScope {
				return true
			}
			if s.Sub != nil {
				for k := range s.Sub.Items {
					if complexHasScope(&s.Sub.Items[k]) {
						return true
					}
				}
			}
		}
	}
	return false
}

func complexHasNesting(c *selector.Complex) bool {
	for i := range c.Compounds {
		for j := range c.Compounds[i].Simples {
			if simpleHasNesting(&c.Compounds[i].Simples[j]) {
				return true
			}
		}
	}
	return false
}

func simpleHasNesting(s *selector.Simple) bool {
	if s.Kind == selector.KindNesting {
		return true
	}
	if s.Sub != nil {
		for i := range s.Sub.Items {
			if complexHasNesting(&s.Sub.Items[i]) {
				return true
			}
		}
	}
	return false
}

// rewriteComplex copies c with every nesting selector replaced by amp.
func rewriteComplex(c *selector.Complex, amp *selector.Simple) selector.Complex {
	out := *c
	out.Compounds = make([]selector.Compound, len(c.Compounds))
	for i := range c.Compounds {
		src := &c.Compounds[i]
		out.Compounds[i] = selector.Compound{Comb: src.Comb, Simples: make([]selector.Simple, len(src.Simples))}
		for j := range src.Simples {
			s := src.Simples[j]
			switch {
			case s.Kind == selector.KindNesting:
				s = *amp
			case s.Sub != nil && simpleHasNesting(&s):
				sub := &selector.List{Items: make([]selector.Complex, len(s.Sub.Items))}
				for k := range s.Sub.Items {
					sub.Items[k] = rewriteComplex(&s.Sub.Items[k], amp)
					sub.Items[k].Specificity = selector.SpecificityOf(&sub.Items[k])
				}
				s.Sub = sub
			}
			out.Compounds[i].Simples[j] = s
		}
	}
	return out
}
