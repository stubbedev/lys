package css

import (
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/cond"
	icss "github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
)

// Environment describes the output a media query list is evaluated against
// (Media Queries 5). The zero value is a 1280 x 720 light-scheme screen with
// no preferences set, a mouse and 8-bit colour. Fields hold the keyword the
// feature takes; an unknown keyword leaves the default.
type Environment struct {
	// Print selects the print media type; otherwise it is screen.
	Print bool
	// Width and Height are the viewport in CSS pixels; zero means 1280 x 720.
	Width, Height float64
	// DevicePixelRatio is the resolution in dots per px; zero means 1.
	DevicePixelRatio float64
	// ColorScheme is prefers-color-scheme: "light" or "dark".
	ColorScheme string
	// ReducedMotion, ReducedTransparency and ReducedData make the matching
	// prefers-reduced-* feature "reduce".
	ReducedMotion, ReducedTransparency, ReducedData bool
	// Contrast is prefers-contrast: "no-preference", "more", "less" or "custom".
	Contrast string
	// ForcedColors makes forced-colors "active".
	ForcedColors bool
	// Hover and AnyHover are "hover" or "none"; Pointer and AnyPointer are
	// "fine", "coarse" or "none". Empty means a mouse: "hover" and "fine".
	Hover, AnyHover     string
	Pointer, AnyPointer string
	// ColorBits is the bits per colour component, zero meaning 8. Monochrome
	// makes the display monochrome (color is 0, monochrome is 8).
	ColorBits  int
	Monochrome bool
	// Scripting makes scripting "enabled"; otherwise it is "none".
	Scripting bool
}

func (e Environment) env() *cond.Env {
	c := &cond.Env{
		Print: e.Print, Width: e.Width, Height: e.Height, DevicePixelRatio: e.DevicePixelRatio,
		Dark: e.ColorScheme == "dark", ReducedMotion: e.ReducedMotion,
		ReducedTransparency: e.ReducedTransparency, ReducedData: e.ReducedData,
		ForcedColors: e.ForcedColors, HoverNone: e.Hover == "none", AnyHoverNone: e.AnyHover == "none",
		Pointer: e.Pointer, AnyPointer: e.AnyPointer, ColorBits: e.ColorBits,
		Monochrome: e.Monochrome, Scripting: e.Scripting,
	}
	if e.Contrast != "no-preference" {
		c.Contrast = e.Contrast
	}
	return c
}

// MediaQueryList is a parsed media query list (Media Queries 5, as CSSOM
// reads it). A query that does not parse is "not all" and the others still
// count; an empty list matches everything. The zero value is the empty list.
type MediaQueryList struct {
	tk *icss.Tokens
	q  []cond.Query
}

// ParseMediaQueries parses a media query list, such as the value of a media
// attribute or the prelude of @media. Malformed queries never fail the parse;
// the only error is a limit ([ErrLimit]).
func ParseMediaQueries(text string, opts ...ParseOption) (MediaQueryList, error) {
	tk, err := icss.Tokenize(text, options(opts))
	if err != nil {
		return MediaQueryList{}, wrapErr(err)
	}
	return MediaQueryList{tk, cond.Queries(tk, 0, len(tk.Toks))}, nil
}

// Len returns the number of queries; an empty list has none.
func (l MediaQueryList) Len() int { return len(l.q) }

// String returns the list as CSSOM serializes a media query list: queries
// joined by ", ", keywords and feature names in lower case, one space around
// ":" and range operators, and "not all" for a query that does not parse.
func (l MediaQueryList) String() string {
	var sb strings.Builder
	for i, q := range l.q {
		if i > 0 {
			sb.WriteString(", ")
		}
		sb.WriteString(q.Text)
	}
	return sb.String()
}

// Queries returns the queries of the list in order.
func (l MediaQueryList) Queries() []MediaQuery {
	out := make([]MediaQuery, len(l.q))
	for i := range l.q {
		out[i] = MediaQuery{l.tk, l.q[i]}
	}
	return out
}

// Matches reports whether the list matches env: true for an empty list,
// otherwise whether any of its queries does.
func (l MediaQueryList) Matches(env Environment) bool {
	if len(l.q) == 0 {
		return true
	}
	e := env.env()
	for _, q := range l.q {
		if cond.QueryMatches(l.tk, q.Lo, q.Hi, e) {
			return true
		}
	}
	return false
}

// MediaQuery is one comma-separated query of a [MediaQueryList].
type MediaQuery struct {
	tk *icss.Tokens
	q  cond.Query
}

// String returns the query as CSSOM serializes it, or "not all" when it is not valid.
func (q MediaQuery) String() string { return q.q.Text }

// Valid reports whether the query parses.
func (q MediaQuery) Valid() bool { return q.q.Valid }

// Negated reports whether a media type is preceded by "not".
func (q MediaQuery) Negated() bool { return q.q.Negated }

// Only reports whether a media type is preceded by "only".
func (q MediaQuery) Only() bool { return q.q.Only }

// Type returns the lower-case media type a valid query names ("screen",
// "print", "all", ...), and is empty for a query that is only a condition.
func (q MediaQuery) Type() string { return q.q.Type }

// Matches reports whether the query matches env.
func (q MediaQuery) Matches(env Environment) bool {
	return q.tk != nil && cond.QueryMatches(q.tk, q.q.Lo, q.q.Hi, env.env())
}
