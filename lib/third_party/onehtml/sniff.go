package onehtml

import (
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/encoding"
)

// SniffResult is the outcome of [SniffEncoding].
type SniffResult struct {
	// Encoding is the standard name of the encoding, for example "UTF-8" or
	// "windows-1252".
	Encoding string
	// Certain is true when a byte order mark, [WithEncoding] or
	// [WithContentType] decided, so that no <meta> can change it. It is false
	// for a <meta> found by the prescan and for the default, which a <meta>
	// met later in the parse may still replace.
	Certain bool
	// BOMLength is the length of the byte order mark at the start of the
	// input, which the parser skips; 0 when there is none.
	BOMLength int
}

// SniffEncoding reports the encoding [Parse] starts decoding b with, before
// any markup is parsed: a byte order mark first, then the [WithEncoding]
// label, then the charset of [WithContentType], then a <meta> declaration in
// the first bytes (1024, or [WithPrescanLimit]), then the [WithDefaultEncoding]
// label, then windows-1252. Other options are ignored. A parse may still
// change a tentative result when it meets a <meta> beyond the prescan; the
// final answer is [Document.Encoding].
func SniffEncoding(b []byte, opts ...ParseOption) SniffResult {
	cfg := newConfig(opts)
	e, conf, bom := encoding.SniffWith(b, encoding.SniffOptions{
		Override: cfg.transport, ContentType: cfg.contentType, Default: cfg.defaultEnc, PrescanLimit: cfg.prescan})
	return SniffResult{Encoding: e.Name(), Certain: conf == encoding.Certain, BOMLength: bom}
}

// FragmentContextOf describes element n as the context of fragment parsing,
// with the things the standard derives from the element's surroundings: the
// namespace and name, whether n or an ancestor is a form, whether n is an HTML
// integration point (an annotation-xml with the matching encoding attribute),
// and the quirks mode of n's document. Use it to parse markup the way a
// browser does when setting innerHTML on n. A node that is not an element
// gives the zero context, an HTML body.
func FragmentContextOf(n Node) FragmentContext {
	if !n.IsElement() {
		return FragmentContext{Namespace: HTML, Name: "body"}
	}
	ctx := FragmentContext{Namespace: n.Namespace(), Name: n.Name(), QuirksMode: n.Document().QuirksMode()}
	for a := n; a.Valid() && a.IsElement(); a = a.Parent() {
		if a.Namespace() == HTML && a.Name() == "form" {
			ctx.InsideForm = true
			break
		}
	}
	if ctx.Namespace == MathML && ctx.Name == "annotation-xml" {
		if v, ok := n.Get("encoding"); ok {
			ctx.IntegrationPoint = equalFold(v, "text/html") || equalFold(v, "application/xhtml+xml")
		}
	}
	return ctx
}
