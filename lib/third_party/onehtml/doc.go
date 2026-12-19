// Package onehtml parses HTML exactly as a browser does and gives the result
// as a read-only document tree.
//
// The parser is the WHATWG HTML standard's: the tokenizer state machine and
// the tree construction algorithm in full, including fragments with a
// context element, foreign content (SVG and MathML), templates, the adoption
// agency algorithm and foster parenting. Whatever the bytes, the result is the
// tree a browser builds; malformed markup is not an error. Parse errors the
// standard lists are recorded in [Document.Errors]. The encoding is found as
// the Encoding Standard says: byte order mark, transport label ([WithEncoding]),
// then a prescan of <meta> declarations, with a restart if the parse finds
// one late.
//
// # Two layers
//
// The happy path is [Parse] (or [ParseBytes]) followed by the methods of
// [Node]:
//
//	doc, err := onehtml.Parse(r)
//	if err != nil { ... }
//	for n := range doc.Body().Descendants() {
//		if n.Is("a") { href, _ := n.Get("href"); ... }
//	}
//	html := doc.Body().InnerHTML()
//
// The low level is the same data seen closely: every [Node] and [Attr] knows
// its byte range in the original input ([Node.Span], [Node.StartTagSpan],
// [Attr.Span], [Attr.ValueSpan]), which quote an attribute used, and whether
// the parser made it up (an implied tbody, a reparented misnested element).
// [Document.Source] is the input as given and [Document.SourceOffset] maps an
// offset in the decoded text back to it. [NewTokenizer] runs the tokenizer
// alone, and [Document.Errors] lists parse errors with their positions.
//
// # Nodes
//
// A [Node] is a small value: a document pointer and an index into the
// document's node arena. Copy it freely; the zero Node is invalid and every
// method of it is safe, returning zero values. Nodes stay valid as long as the
// document is reachable. Traversals ([Node.Children], [Node.Descendants],
// [Node.Ancestors]) are [iter.Seq] values and use no recursion, so depth of
// the document cannot exhaust the stack.
//
// Element and attribute names of HTML elements are lower case, SVG and
// MathML names have the case the standard's adjustment tables give them.
// Comparisons the standard defines as ASCII case-insensitive ([Node.Attribute],
// [Node.Is]) fold ASCII only.
//
// # Editing
//
// A [Document] never changes. [Document.Apply] takes a list of [Edit] values
// (set or remove an attribute, replace text, insert, append, prepend, wrap,
// unwrap, replace or remove nodes, with markup parsed in the target's
// context) and returns a new snapshot, or fails with an [*EditError] and
// applies nothing. [Document.Edit] returns an [Editor] for building edits up
// node by node and committing them. A commit copies the node records (one
// memory copy) and shares everything else with the snapshot before it: the
// source, the decoded text, the source map and the attribute records. Handles
// into an older snapshot go on reading that snapshot. Each commit returns a
// [ChangeSet]: the net added, removed, moved, re-parented, re-attributed and
// re-texted nodes, with the attributes that differ, and the ranges of the
// original input the edits made stale. Surviving nodes keep their
// [Node.Index], so a consumer can carry per-node results across snapshots.
// Edited nodes keep their original source ranges; [Node.Edited] and
// [Node.Moved] say where the tree no longer matches them.
//
// The Editor also has the DOM's mutation methods: create nodes and fragments,
// clone, parse markup in a context, [Editor.AppendChild] and its relatives
// (fragments give their children), [Editor.ReplaceChildren], class and
// attribute toggles. A refusal is an [*EditError] whose Kind names the DOM
// error, and nothing changes. [ChangeSet.Merge] joins consecutive commits into
// their net effect, and [ChangeSet.Impact] says whether a commit touches
// attributes, structure, text or style sheets.
//
// # Lossless editing
//
// [Rewrite] makes a list of edits and writes the result as bytes. Every edit
// becomes a splice at the bytes it touches in the original input, so quoting,
// case, entities, comments, line endings, a byte order mark and malformed
// markup elsewhere come back exactly as they were; with no edits the output is
// the input. Inserted text is written in the document's own encoding (a
// character the encoding lacks becomes a character reference in text and
// attribute values, and makes an edit of raw text, such as a script, invalid)
// and in the style the neighbouring markup uses. Every splice is checked by
// parsing the output: if it does not give the tree the edits should have made,
// the nearest enclosing element is rewritten from the expected tree instead
// ([EditedRange.Level] says so), and an edit nothing can express is
// [EditFailed]. A transaction applies all of its edits or none; each edit
// has its own [EditOutcome] and a reason.
//
// Stylesheets are edited the same way. [ParseStylesheet] reads a linked sheet
// the caller supplies (the library never fetches one), [Document.Stylesheets]
// gives the <style> elements, and [SetDeclaration], [RemoveDeclaration],
// [InsertRuleAfter], [AppendRule], [RemoveRule] and [ReplaceRule] address
// rules and declarations. [SetStyle] and [RemoveStyle] edit a style attribute.
//
// Edits can be saved and replayed. [ReadEditFile] and [MarshalEditFile] read
// and write the JSON edit format (bounded by [EditLimits]); each saved target
// carries a locator, a fingerprint and optionally the byte range it had.
// [Replay] finds every target again, applies what resolves and reports what
// does not: stale (gone or changed), ambiguous (several matches), invalid or
// failed. Nothing is guessed. [NewLocatorIndex] and [ElementFingerprint]
// make the targets to save.
//
// # Hostile input
//
// No input makes the parser panic or run unboundedly. [Limits] bound input
// size, nesting depth, attributes per tag, node count and recorded errors;
// they are checked before the work they guard, and exceeding one makes the
// parse fail with a [*LimitError] (which matches [ErrLimit] with errors.Is).
// The css and encoding packages return their own LimitError with the same
// fields, and their ErrLimit is this one.
// Nothing is fetched and no script is run: scripts are inert text.
//
// # Selectors
//
// [Node.Select], [Node.Matches] and [Node.Closest] take Selectors Level 4
// text; [CompileSelector] compiles it once for reuse, and [Matcher] is the
// low-level interface the cascade drives. Matching follows HTML (ASCII
// case-insensitive type and attribute names, the HTML pseudo-classes such as
// :checked, :disabled, :lang(), :dir() and :valid) and never recurses on
// document depth. :hover, :focus and the other interaction states match only
// when the caller supplies them with [WithState].
//
// # The cascade
//
// [Document.Style] computes CSS for the document: the HTML standard's default
// style sheet, <style> elements, linked sheets the caller supplies
// ([WithStylesheets]), @import, style attributes and presentational hints, with
// origins, !important, @layer, specificity, CSS Nesting, @scope, @media under a
// [StyleContext], @supports and custom properties. [Styles.ComputedStyle] gives
// the values getComputedStyle would; [Styles.MatchedRules] shows which rules
// matched. There is no layout: values that need it (a percentage width) stay as
// specified and @container never matches.
//
// # Serialization
//
// [Node.OuterHTML] and [Node.InnerHTML] implement the standard's HTML
// fragment serialization algorithm.
package onehtml
