package onerender

import (
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml"
)

// sheetRelative wraps a computed-style getter so that a relative url() in an
// image-valued property of a rule from a linked style sheet resolves against
// that sheet's address, not the document's (CSS Values 4 section 4.5.1:
// relative URLs in a style sheet are relative to the sheet). Everything else
// passes through unchanged.
func sheetRelative(cs *onehtml.ComputedStyle) func(string) string {
	return func(name string) string {
		v := cs.Get(name)
		switch name {
		case "background-image", "list-style-image", "mask-image", "border-image-source", "content":
			if strings.Contains(v, "url(") {
				if src, ok := cs.Source(name); ok && src.Kind == onehtml.SourceSheet && src.SheetURL != "" {
					return absolutizeURLs(v, src.SheetURL)
				}
			}
		}
		return v
	}
}

// absolutizeURLs resolves each url("...") of a serialized value against base.
// data: references are left as they are.
func absolutizeURLs(v, base string) string {
	var b strings.Builder
	for {
		i := strings.Index(v, `url("`)
		if i < 0 {
			break
		}
		start := i + 5
		end := strings.Index(v[start:], `")`)
		if end < 0 {
			break
		}
		ref := v[start : start+end]
		b.WriteString(v[:start])
		if len(ref) >= 5 && asciiLower(ref[:5]) == "data:" {
			b.WriteString(ref)
		} else {
			b.WriteString(resolveRef(base, ref))
		}
		v = v[start+end:]
	}
	b.WriteString(v)
	return b.String()
}

// usedDarkScheme reports whether a color-scheme value makes an element use the
// dark scheme (CSS Color Adjust 1 section 2.1): it names dark and either does
// not name light or the host prefers dark. "normal" and unknown names give
// light, and "only" pins the single scheme named.
func usedDarkScheme(v string, prefersDark bool) bool {
	dark, light, only := false, false, false
	// Walk the words in place: this runs on every paint, so it must not
	// allocate. Words split on spaces only (the value has no function syntax).
	v = asciiLower(v)
	for i := 0; i < len(v); {
		for i < len(v) && v[i] == ' ' {
			i++
		}
		j := i
		for j < len(v) && v[j] != ' ' {
			j++
		}
		switch v[i:j] {
		case "dark":
			dark = true
		case "light":
			light = true
		case "only":
			only = true
		}
		i = j
	}
	if only && dark && !light {
		return true
	}
	return dark && (!light || prefersDark)
}
