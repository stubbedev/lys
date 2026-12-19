package onerender

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/stubbedev/lys/lib/third_party/onehtml"
)

// How a run ends. Every public operation finishes with well-formed output,
// stops with an error from this list, or records a [Diagnostic]. None of them
// panics on input from a document, a style, a font, an image or an option.
//
//   - A limit stopped the work: the error matches [ErrLimit] (display list
//     limits, tree limits ([ErrTreeLimit]), font limits ([ErrTooManyFaces] and
//     a [FontLoadError] of status [FontInputTooLarge] or [FontLimitExceeded]),
//     and the rasterizer's and accessibility's limits). The layout work limit
//     is not an error: the pass lays the rest out empty and notes a
//     [DiagLimitExceeded] diagnostic.
//   - An argument was outside its documented range: the error matches
//     [ErrInvalidArgument], or for display-list coordinates [ErrListRange].
//   - A page was fed by two routes: [ErrOwned].
//   - The caller cancelled: the error is the context's, matching
//     [context.Canceled] or [context.DeadlineExceeded].
//   - Something was left out or approximated: a diagnostic, see
//     [Page.DiagnosticReport].

// ErrLimit is matched by every error that says a documented limit stopped the
// work: a display list bound, a tree bound, a font bound, a surface or layer
// bound of the rasterizer, a node bound of the accessibility facts. The
// specific error says which; test with errors.Is(err, ErrLimit) to treat them
// alike. [raster.ErrLimit] and [accessibility.ErrLimit] are this value.
var ErrLimit = errors.New("onerender: limit exceeded")

// limitError is a specific error that also matches [ErrLimit].
type limitError struct{ msg string }

func (e *limitError) Error() string        { return e.msg }
func (e *limitError) Is(target error) bool { return target == ErrLimit }

// ErrInvalidArgument is matched by an error about an argument outside its
// documented range, such as a device pixel ratio of 0.
var ErrInvalidArgument = errors.New("onerender: argument out of range")

// ErrOwned is returned by [Page.LoadDocument] and [Page.Update] on a page that
// a [Builder] drives: the builder keeps its own document for that page, and a
// second source would leave the two out of step. Pick one way of filling a
// page: a document, a [Tree], or a Builder.
var ErrOwned = errors.New("onerender: the page is driven by a Builder")

// DiagnosticKind says what a [Diagnostic] reports.
type DiagnosticKind uint8

// The diagnostic kinds.
const (
	// DiagInvalidValue: a style value that could not be used (a declaration
	// invalid at computed-value time).
	DiagInvalidValue DiagnosticKind = iota
	// DiagLimitExceeded: a limit cut some input off.
	DiagLimitExceeded
	// DiagUnsupported: something the library does not do.
	DiagUnsupported
	// DiagMissingResource: a resource the document names was not supplied.
	DiagMissingResource
	// DiagMissingGlyph: no font had a glyph for a character.
	DiagMissingGlyph

	numDiagKinds
)

var diagKindNames = [numDiagKinds]string{"invalid-value", "limit-exceeded", "unsupported", "missing-resource", "missing-glyph"}

// String returns the kind's kebab-case name.
func (k DiagnosticKind) String() string {
	if k < numDiagKinds {
		return diagKindNames[k]
	}
	return fmt.Sprintf("kind(%d)", uint8(k))
}

// Valid reports whether k is one of the kinds above; the kinds are the
// values from 0 up to the first one that is not valid.
func (k DiagnosticKind) Valid() bool { return k < numDiagKinds }

// Diagnostic is one note about input the page could not take as given.
type Diagnostic struct {
	Kind    DiagnosticKind
	Message string
}

// String returns the kind and the message, "missing-resource: resource not
// supplied: logo.png".
func (d Diagnostic) String() string { return d.Kind.String() + ": " + d.Message }

// MaxDiagnostics is how many diagnostics a page keeps; later ones are counted
// but not kept.
const MaxDiagnostics = 256

// DiagnosticReport is the bounded list of a page's diagnostics.
type DiagnosticReport struct {
	// Capacity is how many entries the list keeps ([MaxDiagnostics]).
	Capacity int
	// Entries are the first Capacity diagnostics, in the order raised.
	Entries []Diagnostic
	// Dropped counts the diagnostics raised past Capacity.
	Dropped int

	counts [numDiagKinds]int
}

// Count returns how many diagnostics of kind k were raised, kept or dropped.
// An invalid kind has none.
func (r *DiagnosticReport) Count(k DiagnosticKind) int {
	if !k.Valid() {
		return 0
	}
	return r.counts[k]
}

// Total returns how many diagnostics were raised, kept or dropped.
func (r *DiagnosticReport) Total() int { return len(r.Entries) + r.Dropped }

// diagBag collects the diagnostics of a page.
type diagBag struct {
	entries []Diagnostic
	dropped int
	counts  [numDiagKinds]int
	seen    map[string]bool // once-only notes
}

func (b *diagBag) add(k DiagnosticKind, msg string) {
	if k >= numDiagKinds {
		k = DiagUnsupported
	}
	b.counts[k]++
	if len(b.entries) < MaxDiagnostics {
		b.entries = append(b.entries, Diagnostic{k, msg})
		return
	}
	b.dropped++
}

// once adds a note the first time it is raised.
func (b *diagBag) once(k DiagnosticKind, msg string) {
	key := k.String() + "\x00" + msg
	if b.seen[key] {
		return
	}
	if b.seen == nil {
		b.seen = map[string]bool{}
	}
	// The set of notes already made is bounded; past it a note may repeat.
	if len(b.seen) < 4096 {
		b.seen[key] = true
	}
	b.add(k, msg)
}

func (b *diagBag) report() *DiagnosticReport {
	r := &DiagnosticReport{Capacity: MaxDiagnostics, Entries: append([]Diagnostic(nil), b.entries...), Dropped: b.dropped, counts: b.counts}
	return r
}

// DiagnosticReport returns the page's diagnostics so far, with the count of
// each kind. The report is a copy.
func (p *Page) DiagnosticReport() *DiagnosticReport { return p.bag.report() }

// Diagnostics returns the diagnostics kept so far, in the order raised, at
// most [MaxDiagnostics] of them; [Page.DiagnosticReport] also counts the ones
// dropped past that. The slice is a copy. A page driven by a [Builder] holds
// the builder's notes too.
func (p *Page) Diagnostics() []Diagnostic { return append([]Diagnostic(nil), p.bag.entries...) }

// note records a diagnostic.
func (p *Page) note(k DiagnosticKind, msg string) { p.bag.add(k, msg) }

// limitHit records, once, that a limit cut something off.
func (p *Page) limitHit(what string) { p.bag.once(DiagLimitExceeded, "limit reached: "+what) }

// noteMissing records, once per url, that the host supplied no resource for
// a url the document names.
func (p *Page) noteMissing(u string) {
	p.bag.once(DiagMissingResource, "resource not supplied: "+shortURL(u))
}

// noteUnreadableImage records, once per url, an image whose bytes are not in a
// format the page reads.
func (p *Page) noteUnreadableImage(u string) {
	p.bag.once(DiagUnsupported, "image not readable: "+shortURL(u))
}

// noteInvalidDeclarations records a diagnostic for each declaration of the
// element that won the cascade but is invalid at computed-value time (CSS
// Custom Properties 1 section 3.1): the property behaves as if unset. Each
// declaration of each element is noted once, however often the element's
// style is computed again.
func (p *Page) noteInvalidDeclarations(n onehtml.Node, cs *onehtml.ComputedStyle) {
	for _, d := range cs.InvalidDeclarations() {
		p.bag.once(DiagInvalidValue, "invalid at computed-value time: "+d.Property+": "+shortText(d.Value, 80)+" (element "+strconv.Itoa(n.Index())+")")
	}
}

func shortText(s string, max int) string {
	if len(s) > max {
		return s[:max] + "..."
	}
	return s
}
