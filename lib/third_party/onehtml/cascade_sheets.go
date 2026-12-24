package onehtml

import (
	"net/url"
	"strings"
	"sync"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/atom"
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/cond"
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/selector"
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/style"
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/ua"
)

// DiagKind says what a [StyleDiagnostic] reports.
type DiagKind uint8

// Diagnostic kinds.
const (
	// DiagMissingStylesheet: a linked or imported sheet the caller did not supply.
	DiagMissingStylesheet DiagKind = iota + 1
	// DiagImportCycle: an @import that leads back to a sheet being imported.
	DiagImportCycle
	// DiagImportDepth: an @import chain deeper than [MaxImportDepth].
	DiagImportDepth
	// DiagLimit: a count or size limit stopped some input from being read.
	DiagLimit
	// DiagUnsupportedRule: a rule the cascade does not apply (@container, an @scope inside @scope).
	DiagUnsupportedRule
	// DiagBadStylesheet: a sheet that could not be read at all.
	DiagBadStylesheet
)

var diagNames = [...]string{"", "missing-stylesheet", "import-cycle", "import-depth", "limit", "unsupported-rule", "bad-stylesheet"}

// String returns the diagnostic's kebab-case name.
func (k DiagKind) String() string {
	if int(k) < len(diagNames) {
		return diagNames[k]
	}
	return ""
}

// StyleDiagnostic reports something the cascade could not do with the page's
// style sources. Diagnostics never stop the cascade.
type StyleDiagnostic struct {
	Kind    DiagKind
	URL     string
	Message string
}

// SheetInfo describes a style sheet that took part in the cascade.
type SheetInfo struct {
	// Origin is the sheet's origin.
	Origin Origin
	// URL is the sheet's absolute URL; empty for a <style> element and for the
	// user agent and user sheets.
	URL string
	// Owner is the <style> or <link> element that brought the sheet in; the
	// zero Node for the user agent sheet, user sheets and imports.
	Owner Node
	// ImportedBy is the index in [Styles.Sheets] of the sheet that imported
	// this one, or -1.
	ImportedBy int
}

// Limits of the style sources.
const (
	// MaxImportDepth is how deep a chain of @import rules is followed.
	MaxImportDepth = 16
	maxSheets      = 4096
	maxSheetBytes  = 128 << 20
	maxDiagnostics = 256
)

// StyleLimits lowers the limits on what the cascade gathers. A zero field
// keeps the default; a limit cannot be raised above the default.
type StyleLimits struct {
	// MaxSheets is the most style sheets read: <style> and <link> elements,
	// user sheets and imports together (default 4096).
	MaxSheets int
	// MaxRules is the most style rules read, in every sheet together (default 1,048,576).
	MaxRules int
	// MaxLayers is the most cascade layers made in one origin (default 4096).
	MaxLayers int
	// MaxImportDepth is how deep a chain of @import rules is followed
	// (default [MaxImportDepth]).
	MaxImportDepth int
}

// limits are the effective gathering limits.
type limits struct{ sheets, rules, layers, importDepth int }

func (l StyleLimits) effective() limits {
	pick := func(v, def int) int {
		if v > 0 && v < def {
			return v
		}
		return def
	}
	return limits{pick(l.MaxSheets, maxSheets), pick(l.MaxRules, maxRules), pick(l.MaxLayers, maxLayers), pick(l.MaxImportDepth, MaxImportDepth)}
}

type styleConfig struct {
	limits    StyleLimits
	filter    func(property, value string) bool
	ctx       StyleContext
	baseURL   string
	resolver  StylesheetResolver
	userSheet []string
	noUA      bool
	metrics   FontMetricsFunc
}

// StylesheetResolver gives the bytes of the style sheet at an absolute URL, or
// false when the caller does not have it. The library never fetches: every
// linked or imported sheet comes through here.
type StylesheetResolver func(url string) (css []byte, ok bool)

// StyleOption configures [Document.Style].
type StyleOption func(*styleConfig)

// WithStyleContext sets the media features and interaction state the cascade
// runs under; see [StyleContext] for the default. [Styles.Restyle] ignores it:
// the restyled cascade keeps the context of the styles it comes from.
func WithStyleContext(ctx StyleContext) StyleOption {
	return func(c *styleConfig) { c.ctx = ctx }
}

// WithBaseURL gives the document's URL, against which the href of <link> and
// <base> elements is resolved. Without it, relative hrefs are used as written.
// The first <base href> of the document changes the base for <link>.
func WithBaseURL(u string) StyleOption { return func(c *styleConfig) { c.baseURL = u } }

// WithStylesheetResolver supplies linked and imported style sheets.
func WithStylesheetResolver(r StylesheetResolver) StyleOption {
	return func(c *styleConfig) { c.resolver = r }
}

// WithStylesheets supplies linked and imported style sheets from a map of
// absolute URL to the sheet's text.
func WithStylesheets(sheets map[string]string) StyleOption {
	return WithStylesheetResolver(func(u string) ([]byte, bool) {
		s, ok := sheets[u]
		return []byte(s), ok
	})
}

// WithStyleLimits lowers the limits on style sources; see [StyleLimits]. A
// source that would go over a limit is skipped and reported by
// [Styles.Diagnostics] as [DiagLimit].
func WithStyleLimits(l StyleLimits) StyleOption {
	return func(c *styleConfig) { c.limits = l }
}

// WithDeclarationFilter lets the caller refuse declarations the library would
// accept: f is asked about each declaration of a style sheet or style
// attribute (not about presentational hints) with the property name as the
// library knows it (custom properties with their "--") and the value as
// written, trimmed. When f returns false the declaration is dropped as if it
// were invalid at parse time, so an earlier declaration of the property
// applies (CSS Cascade 5, section 4.2). f runs once per declaration while the
// sheets are read, and may be called from any goroutine that computes styles
// for a style attribute.
func WithDeclarationFilter(f func(property, value string) bool) StyleOption {
	return func(c *styleConfig) { c.filter = f }
}

// WithUserStylesheet adds a style sheet of the user origin. It sits between
// the user agent sheet and the page in the cascade, and its !important
// declarations beat the page's.
func WithUserStylesheet(css string) StyleOption {
	return func(c *styleConfig) { c.userSheet = append(c.userSheet, css) }
}

// WithUserAgentStylesheet says whether the HTML standard's default style sheet
// takes part. It does by default; WithUserAgentStylesheet(false) leaves it out,
// so only the page's own rules apply.
func WithUserAgentStylesheet(on bool) StyleOption {
	return func(c *styleConfig) { c.noUA = !on }
}

// gather collects the rules of every style source of a document.
type gather struct {
	doc    *Document
	cfg    *styleConfig
	env    cond.Env
	lim    limits
	nrules int

	ua, quirks, user, author *ruleSet
	// cur is the set the style element being read adds to: the author set of
	// the tree the element is in. shadowSets holds the sets of the shadow
	// trees in shadow-including tree order, and shadowTree counts them.
	cur               *ruleSet
	shadowSets        []*ruleSet
	shadowTree        int32
	sheets            []SheetInfo
	diags             []StyleDiagnostic
	bytes             int
	base              string
	limitNoted        bool
	hasContainerRules bool // some rule is inside an @container rule
	// registered holds the @property rules by name; a later valid rule of a
	// name replaces an earlier one.
	registered map[string]*style.Registration
}

func (g *gather) note(k DiagKind, u, msg string) {
	if len(g.diags) < maxDiagnostics {
		g.diags = append(g.diags, StyleDiagnostic{k, u, msg})
	}
}

// sheetOwner is the element a sheet came from, or the zero Node.
func (g *gather) sheetOwner(id int32) Node {
	if int(id) < len(g.sheets) {
		return g.sheets[id].Owner
	}
	return Node{}
}

func (g *gather) mediaMatches(t *css.Tokens, lo, hi int) bool {
	return cond.Matches(t, lo, hi, &g.env)
}

// probes answers @supports questions: a property accepts a value when the
// property table says so, a selector is supported when it parses.
func probes(ns map[string]string) *cond.Probes {
	return &cond.Probes{
		Declaration: func(name string, t *css.Tokens, lo, hi int) bool {
			_, ok := style.NewDeclaration(name, t, lo, hi, false)
			return ok
		},
		Selector: func(t *css.Tokens, lo, hi int) bool {
			l, err := selector.ParseTokens(t, lo, hi, &selector.Options{Namespaces: ns}, false)
			return err == nil && len(l.Items) == 1 && !l.Items[0].Invalid
		},
	}
}

func (g *gather) supportsMatches(t *css.Tokens, lo, hi int, ns map[string]string) bool {
	return cond.Supports(t, lo, hi, probes(ns))
}

var (
	uaOnce [2]sync.Once
	uaSets [2][2]*ruleSet // [scripting][0 standard, 1 quirks]
)

// userAgentSets returns the parsed default style sheet and its quirks-mode
// additions, whose rules come after it. They depend only on whether scripting is on, so they are built
// once and shared.
func userAgentSets(scripting bool) (std, quirks *ruleSet) {
	i := 0
	if scripting {
		i = 1
	}
	uaOnce[i].Do(func() {
		for k, text := range [2]string{ua.Standard + "\n" + ua.Prose, ua.Quirks} {
			g := &gather{env: cond.Env{Scripting: scripting}, lim: StyleLimits{}.effective()}
			set := newRuleSet(OriginUserAgent)
			if k == 1 {
				set.order = uaSets[i][0].order
			}
			if sh, err := css.ParseStylesheet(text, nil); err == nil {
				g.sheets = append(g.sheets, SheetInfo{Origin: OriginUserAgent, ImportedBy: -1})
				g.buildSheet(set, sh, 0, set.layers, 0, nil)
			}
			set.finish()
			uaSets[i][k] = set
		}
	})
	return uaSets[i][0], uaSets[i][1]
}

// dialect is the value syntax of the document's author sheets and style
// attributes.
func (d *Document) dialect() style.Dialect {
	if d.quirks == Quirks {
		return style.QuirkyDialect
	}
	return style.StandardDialect
}

func (g *gather) newAuthorSet() *ruleSet {
	set := newRuleSet(OriginAuthor)
	set.maxLayers, set.dialect = g.lim.layers, g.doc.dialect()
	return set
}

// run reads the document's style sources and builds the rule sets.
func (g *gather) run() {
	d := g.doc
	if !g.cfg.noUA {
		std, q := userAgentSets(d.scripting)
		g.ua = std
		if d.quirks == Quirks {
			g.quirks = q
		}
	}
	// Sheet 0 stands for the user agent sheet, so MatchedRule.Sheet is stable.
	g.sheets = append(g.sheets, SheetInfo{Origin: OriginUserAgent, ImportedBy: -1})

	g.base = g.cfg.baseURL
	for n := range d.Root().Descendants() {
		if r := n.rec(); r.kind == ElementNode && r.ns == HTML && r.name == atom.Base {
			if h, ok := n.Get("href"); ok {
				g.base = g.resolve(g.cfg.baseURL, strings.TrimSpace(h))
				break
			}
		}
	}

	g.user = newRuleSet(OriginUser)
	g.user.maxLayers = g.lim.layers
	for _, text := range g.cfg.userSheet {
		if len(g.sheets)-1 >= g.lim.sheets {
			g.note(DiagLimit, "", "too many style sheets")
			break
		}
		if sh, err := css.ParseStylesheet(text, nil); err == nil {
			g.sheets = append(g.sheets, SheetInfo{Origin: OriginUser, ImportedBy: -1})
			g.buildSheet(g.user, sh, int32(len(g.sheets)-1), g.user.layers, 0, nil)
		}
	}
	g.user.finish()

	g.author = g.newAuthorSet()
	g.cur = g.author
	for n := range d.shadowIncluding() {
		r := n.rec()
		if r.kind == ShadowRootNode {
			g.shadowTree++
			set := g.newAuthorSet()
			set.root, set.tree = n.id, g.shadowTree
			g.shadowSets = append(g.shadowSets, set)
			g.cur = set
			continue
		}
		if r.kind != ElementNode {
			continue
		}
		g.cur = g.author
		if g.shadowTree > 0 {
			if root := n.ContainingShadowRoot(); root.Valid() {
				g.cur = g.shadowSetOf(root.id)
			}
		}
		switch {
		case r.name == atom.Style && (r.ns == HTML || r.ns == SVG):
			g.styleElement(n)
		case r.ns == HTML && r.name == atom.Link:
			g.linkElement(n)
		}
	}
	g.author.finish()
	for _, set := range g.shadowSets {
		set.finish()
		g.author.layerOver = g.author.layerOver || set.layerOver
	}
	if g.user.layerOver || g.author.layerOver {
		g.note(DiagLimit, "", "too many cascade layers")
	}
}

func (g *gather) styleElement(n Node) {
	if n.Has("disabled") || !cssType(n) || !g.mediaAttr(n) {
		return
	}
	if len(g.sheets)-1 >= g.lim.sheets {
		g.note(DiagLimit, "", "too many style sheets")
		return
	}
	var sb strings.Builder
	for c := range n.Children() {
		if c.Kind() == TextNode {
			sb.WriteString(c.Data())
		}
	}
	text := sb.String()
	g.bytes += len(text)
	if g.bytes > maxSheetBytes {
		g.note(DiagLimit, "", "style sheet bytes over the limit")
		return
	}
	sh, err := css.ParseStylesheet(text, nil)
	if err != nil {
		g.note(DiagBadStylesheet, "", err.Error())
		return
	}
	g.sheets = append(g.sheets, SheetInfo{Origin: OriginAuthor, Owner: n, ImportedBy: -1})
	g.buildSheet(g.cur, sh, int32(len(g.sheets)-1), g.cur.layers, 0, nil)
}

func (g *gather) linkElement(n Node) {
	rel, _ := n.Get("rel")
	isSheet, alternate := false, false
	for _, w := range strings.FieldsFunc(rel, func(r rune) bool { return r == ' ' || r == '\t' || r == '\n' || r == '\f' || r == '\r' }) {
		switch asciiLowerString(w) {
		case "stylesheet":
			isSheet = true
		case "alternate":
			alternate = true
		}
	}
	if !isSheet || alternate || n.Has("disabled") || !cssType(n) || !g.mediaAttr(n) {
		return
	}
	href, ok := n.Get("href")
	href = strings.TrimSpace(href)
	if !ok || href == "" {
		return
	}
	u := g.resolve(g.base, href)
	if len(g.sheets)-1 >= g.lim.sheets {
		g.note(DiagLimit, u, "too many style sheets")
		return
	}
	text, ok := g.fetch(u)
	if !ok {
		g.note(DiagMissingStylesheet, u, "the caller did not supply this style sheet")
		return
	}
	sh, err := css.ParseStylesheet(text, nil)
	if err != nil {
		g.note(DiagBadStylesheet, u, err.Error())
		return
	}
	g.sheets = append(g.sheets, SheetInfo{Origin: OriginAuthor, URL: u, Owner: n, ImportedBy: -1})
	g.buildSheet(g.cur, sh, int32(len(g.sheets)-1), g.cur.layers, 0, []string{u})
}

// cssType accepts a missing, empty or text/css type attribute.
func cssType(n Node) bool {
	v, ok := n.Get("type")
	if !ok {
		return true
	}
	v = strings.TrimSpace(v)
	return v == "" || asciiLowerString(v) == "text/css"
}

func (g *gather) mediaAttr(n Node) bool {
	m, ok := n.Get("media")
	if !ok {
		return true
	}
	return cond.MatchesText(m, &g.env)
}

// resolve resolves href against base. With no usable base the href is
// returned as written.
func (g *gather) resolve(base, href string) string {
	h, err := url.Parse(href)
	if err != nil {
		return href
	}
	if base != "" {
		if b, err := url.Parse(base); err == nil {
			return b.ResolveReference(h).String()
		}
	}
	return h.String()
}

// fetch asks the resolver for a sheet and decodes it.
func (g *gather) fetch(u string) (string, bool) {
	if g.cfg.resolver == nil {
		return "", false
	}
	b, ok := g.cfg.resolver(u)
	if !ok {
		if i := strings.IndexByte(u, '#'); i >= 0 {
			b, ok = g.cfg.resolver(u[:i])
		}
		if !ok {
			return "", false
		}
	}
	g.bytes += len(b)
	if g.bytes > maxSheetBytes {
		return "", false
	}
	text, _ := css.DecodeStylesheet(b, "", g.doc.Encoding(), css.StdEncodings)
	return text, true
}

// importRule follows an @import of the sheet being built.
func (g *gather) importRule(b *builder, n int, layer *layerNode, depth int, stack []string) {
	t := b.sh.Tokens
	lo, hi := b.sh.Prelude(n)
	i := t.SkipWS(lo, hi)
	if i >= hi {
		return
	}
	var href string
	switch t.Kind(i) {
	case css.String, css.URL:
		href = t.Value(i)
		i++
	case css.Function:
		if !t.ValueEquals(i, "url") {
			return
		}
		a, z := t.TrimWS(t.Inner(i))
		if a >= z || t.Kind(a) != css.String {
			return
		}
		href = t.Value(a)
		i = t.Next(i)
	default:
		return
	}
	// A layered import makes its layer even when the sheet is not loaded.
	importLayer := layer
	supportsOK := true
loop:
	for i = t.SkipWS(i, hi); i < hi; i = t.SkipWS(i, hi) {
		switch {
		case t.Kind(i) == css.Ident && t.ValueEquals(i, "layer"):
			importLayer = layer.child("", b.set)
			i++
		case t.Kind(i) == css.Function && t.ValueEquals(i, "layer"):
			a, z := t.Inner(i)
			names, ok := layerName(t, a, z)
			if !ok {
				return
			}
			importLayer = layer
			for _, nm := range names {
				importLayer = importLayer.child(nm, b.set)
			}
			i = t.Next(i)
		case t.Kind(i) == css.Function && t.ValueEquals(i, "supports"):
			a, z := t.Inner(i)
			supportsOK = cond.SupportsImport(t, a, z, probes(b.ns))
			i = t.Next(i)
		default:
			break loop
		}
	}
	if !supportsOK || !g.mediaMatches(t, i, hi) {
		return
	}
	base := g.base
	if int(b.sheetID) < len(g.sheets) && g.sheets[b.sheetID].URL != "" {
		base = g.sheets[b.sheetID].URL
	}
	u := g.resolve(base, strings.TrimSpace(href))
	if depth+1 > g.lim.importDepth {
		g.note(DiagImportDepth, u, "@import chain is deeper than the limit")
		return
	}
	for _, s := range stack {
		if s == u {
			g.note(DiagImportCycle, u, "@import leads back to a sheet being imported")
			return
		}
	}
	if len(g.sheets)-1 >= g.lim.sheets {
		g.note(DiagLimit, u, "too many style sheets")
		return
	}
	text, ok := g.fetch(u)
	if !ok {
		g.note(DiagMissingStylesheet, u, "the caller did not supply this style sheet")
		return
	}
	sh, err := css.ParseStylesheet(text, nil)
	if err != nil {
		g.note(DiagBadStylesheet, u, err.Error())
		return
	}
	g.sheets = append(g.sheets, SheetInfo{Origin: b.set.origin, URL: u, ImportedBy: int(b.sheetID)})
	g.buildSheet(b.set, sh, int32(len(g.sheets)-1), importLayer, depth+1, append(stack[:len(stack):len(stack)], u))
}
