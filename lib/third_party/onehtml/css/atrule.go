package css

import (
	icss "github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
)

// AtRuleKind names a kind of at-rule: the lower-cased name for the at-rules
// the package knows, [AtUnknown] for any other.
type AtRuleKind string

// The at-rule kinds. Those with typed accessors on [Node] are Charset, Import,
// Layer, Namespace and Container; the prelude of Media and Supports goes to
// [ParseMediaQueries] and [ParseSupports].
const (
	AtMedia             AtRuleKind = "media"
	AtSupports          AtRuleKind = "supports"
	AtLayer             AtRuleKind = "layer"
	AtImport            AtRuleKind = "import"
	AtContainer         AtRuleKind = "container"
	AtNamespace         AtRuleKind = "namespace"
	AtCharset           AtRuleKind = "charset"
	AtFontFace          AtRuleKind = "font-face"
	AtKeyframes         AtRuleKind = "keyframes"
	AtPage              AtRuleKind = "page"
	AtScope             AtRuleKind = "scope"
	AtProperty          AtRuleKind = "property"
	AtCounterStyle      AtRuleKind = "counter-style"
	AtFontFeatureValues AtRuleKind = "font-feature-values"
	AtFontPaletteValues AtRuleKind = "font-palette-values"
	AtStartingStyle     AtRuleKind = "starting-style"
	AtPositionTry       AtRuleKind = "position-try"
	AtViewTransition    AtRuleKind = "view-transition"
	AtViewport          AtRuleKind = "viewport"
	AtDocument          AtRuleKind = "document"
	AtCustomMedia       AtRuleKind = "custom-media"
	AtUnknown           AtRuleKind = "unknown"
)

var knownAtRules = map[string]bool{
	"media": true, "supports": true, "layer": true, "import": true, "container": true,
	"namespace": true, "charset": true, "font-face": true, "keyframes": true, "page": true,
	"scope": true, "property": true, "counter-style": true, "font-feature-values": true,
	"font-palette-values": true, "starting-style": true, "position-try": true,
	"view-transition": true, "viewport": true, "document": true, "custom-media": true,
}

// AtRuleKind returns the kind of an at-rule node, matching its name without
// regard to ASCII case; it is empty for other nodes.
func (n Node) AtRuleKind() AtRuleKind {
	if n.Kind() != NodeAtRule {
		return ""
	}
	if l := icss.ASCIILower(n.Name()); knownAtRules[l] {
		return AtRuleKind(l)
	}
	return AtUnknown
}

// ImportRule is the prelude of an @import rule (CSS Cascade 5, "@import"):
// a url, then optionally layer, supports() and a media query list.
type ImportRule struct {
	// URL is the url as a string, from a string, a url token or url("...");
	// HasURL is false when the rule has none.
	URL    string
	HasURL bool
	// HasLayer is set for "layer" and "layer(name)"; LayerName is the name
	// as written, empty for the anonymous layer.
	HasLayer  bool
	LayerName string
	// Supports is the text inside supports(...), valid when HasSupports.
	Supports    string
	HasSupports bool
	// Media is the media query list text that follows, to give to
	// [ParseMediaQueries]; it may be empty.
	Media string
}

// Import reads an @import rule. It reports false for any other node.
func (n Node) Import() (ImportRule, bool) {
	lo, hi, ok := n.atRulePrelude(AtImport)
	if !ok {
		return ImportRule{}, false
	}
	t := n.t.tk
	var r ImportRule
	i := lo
	switch {
	case i < hi && (t.Toks[i].Kind == icss.String || t.Toks[i].Kind == icss.URL):
		r.URL, r.HasURL = t.Value(i), true
		i = t.Next(i)
	case i < hi && t.Toks[i].Kind == icss.Function && t.ValueEquals(i, "url"):
		r.URL, r.HasURL = innerString(t, i)
		i = t.Next(i)
	}
	i = t.SkipWS(i, hi)
	if i < hi && t.Toks[i].Kind == icss.Ident && t.ValueEquals(i, "layer") {
		r.HasLayer = true
		i = t.SkipWS(i+1, hi)
	} else if i < hi && t.Toks[i].Kind == icss.Function && t.ValueEquals(i, "layer") {
		r.HasLayer = true
		a, b := t.Inner(i)
		a, b = t.TrimWS(a, b)
		r.LayerName = t.Text(a, b)
		i = t.SkipWS(t.Next(i), hi)
	}
	if i < hi && t.Toks[i].Kind == icss.Function && t.ValueEquals(i, "supports") {
		a, b := t.Inner(i)
		a, b = t.TrimWS(a, b)
		r.Supports, r.HasSupports = t.Text(a, b), true
		i = t.SkipWS(t.Next(i), hi)
	}
	r.Media = t.Text(i, hi)
	return r, true
}

// innerString is the string inside a function written as url("...").
func innerString(t *icss.Tokens, i int) (string, bool) {
	lo, hi := t.Inner(i)
	lo, hi = t.TrimWS(lo, hi)
	if lo < hi && t.Toks[lo].Kind == icss.String {
		return t.Value(lo), true
	}
	return "", false
}

// LayerRule is a @layer rule (CSS Cascade 5).
type LayerRule struct {
	// Statement is true for "@layer a, b;" and false for a block "@layer a { }".
	Statement bool
	// Names are the layer names as written, in order; a block rule has at
	// most one, and none for an anonymous layer.
	Names []string
}

// Layer reads a @layer rule. It reports false for any other node.
func (n Node) Layer() (LayerRule, bool) {
	lo, hi, ok := n.atRulePrelude(AtLayer)
	if !ok {
		return LayerRule{}, false
	}
	t := n.t.tk
	r := LayerRule{Statement: !n.HasBlock()}
	t.SplitComma(lo, hi, func(a, b int) bool {
		if a, b = t.TrimWS(a, b); b > a {
			r.Names = append(r.Names, t.Text(a, b))
		}
		return true
	})
	return r, true
}

// NamespaceRule is a @namespace rule (CSS Namespaces).
type NamespaceRule struct {
	// Prefix is the namespace prefix, valid when HasPrefix (the default
	// namespace has none).
	Prefix    string
	HasPrefix bool
	// URI is the namespace, from a string or url(), valid when HasURI.
	URI    string
	HasURI bool
}

// Namespace reads a @namespace rule. It reports false for any other node.
func (n Node) Namespace() (NamespaceRule, bool) {
	lo, hi, ok := n.atRulePrelude(AtNamespace)
	if !ok {
		return NamespaceRule{}, false
	}
	t := n.t.tk
	var r NamespaceRule
	for i := lo; i < hi; i = t.Next(i) {
		switch t.Toks[i].Kind {
		case icss.Ident:
			if !r.HasPrefix && !r.HasURI {
				r.Prefix, r.HasPrefix = t.Value(i), true
			}
		case icss.String, icss.URL:
			if !r.HasURI {
				r.URI, r.HasURI = t.Value(i), true
			}
		case icss.Function:
			if !r.HasURI && t.ValueEquals(i, "url") {
				r.URI, r.HasURI = innerString(t, i)
			}
		}
	}
	return r, true
}

// ContainerRule is a @container rule (CSS Containment 3).
type ContainerRule struct {
	// Name is the container name, valid when HasName.
	Name    string
	HasName bool
	// Condition is the container condition as written.
	Condition string
}

// Container reads a @container rule. It reports false for any other node.
func (n Node) Container() (ContainerRule, bool) {
	lo, hi, ok := n.atRulePrelude(AtContainer)
	if !ok {
		return ContainerRule{}, false
	}
	t := n.t.tk
	var r ContainerRule
	first := lo
	if first < hi && t.Toks[first].Kind == icss.Ident && !t.ValueEquals(first, "not") {
		r.Name, r.HasName = t.Value(first), true
		first = t.SkipWS(first+1, hi)
	}
	r.Condition = t.Text(first, hi)
	return r, true
}

// Charset reads a @charset rule and returns its encoding label, with false
// when the node is not one or the rule has no string. A @charset rule is not a
// rule of the stylesheet: it only sets the encoding of the bytes (CSS Syntax 3.2).
func (n Node) Charset() (string, bool) {
	lo, hi, ok := n.atRulePrelude(AtCharset)
	if !ok || lo >= hi || n.t.tk.Toks[lo].Kind != icss.String {
		return "", false
	}
	return n.t.tk.Value(lo), true
}

// atRulePrelude returns the trimmed prelude range of an at-rule of the kind.
func (n Node) atRulePrelude(k AtRuleKind) (lo, hi int, ok bool) {
	if n.AtRuleKind() != k {
		return 0, 0, false
	}
	lo, hi = n.t.sh.Prelude(int(n.i))
	lo, hi = n.t.tk.TrimWS(lo, hi)
	return lo, hi, true
}
