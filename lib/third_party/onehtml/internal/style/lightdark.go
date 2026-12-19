package style

import (
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
)

// isImageLightDark reports whether the component at i is a light-dark()
// function whose arguments are images (or none): CSS Color 5, "light-dark()",
// accepts any <image> in the draft that extends it beyond colours. A colour
// pair is left to the colour parser.
func isImageLightDark(t *css.Tokens, i int) bool {
	if t.Kind(i) != css.Function || !asciiEq(t.Value(i), "light-dark") {
		return false
	}
	lo, hi := t.Inner(i)
	n, ok := 0, true
	t.SplitComma(lo, hi, func(a, b int) bool {
		n++
		a, b = t.TrimWS(a, b)
		ok = a < b && t.Next(a) == b && imageLike(t, a)
		return ok
	})
	return ok && n == 2
}

// imageLike reports whether the component at i is none, a url or an image
// function, or a light-dark() of images.
func imageLike(t *css.Tokens, i int) bool {
	switch t.Kind(i) {
	case css.URL:
		return true
	case css.Function:
		return isImageFn(t.Value(i)) || isImageLightDark(t, i)
	case css.Ident:
		return asciiEq(t.Value(i), "none")
	}
	return false
}

// resolveLightDark replaces every light-dark() in an image value with the
// argument the used colour scheme picks (CSS Color 5, "light-dark()": the first
// in a light scheme, the second in a dark one), innermost first. It does not
// recurse: each pass replaces the last function in token order, which has no
// light-dark() inside it.
func (s *Style) resolveLightDark(text string) string {
	for n := 0; n < 4096 && strings.Contains(asciiLower(text), "light-dark("); n++ {
		t, err := css.Tokenize(text, nil)
		if err != nil {
			return text
		}
		at := -1
		for i := 0; i < t.Len(); i++ {
			if t.Kind(i) == css.Function && asciiEq(t.Value(i), "light-dark") {
				at = i
			}
		}
		if at < 0 {
			return text
		}
		lo, hi := t.Inner(at)
		var parts [][2]int
		t.SplitComma(lo, hi, func(a, b int) bool {
			parts = append(parts, [2]int{a, b})
			return true
		})
		if len(parts) != 2 {
			return text
		}
		p := parts[0]
		if s.dark {
			p = parts[1]
		}
		a, b := t.TrimWS(p[0], p[1])
		sp := t.Span(at)
		text = text[:sp.Start] + t.Text(a, b) + text[sp.End:]
	}
	return text
}
