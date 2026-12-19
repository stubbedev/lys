package onerender

import (
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml"
)

// registeredInitials turns the @property rules of a document into a user-origin
// style sheet that gives each registered custom property its initial value
// (CSS Properties and Values API 1, "@property"). The cascade does not know
// registrations, and sheets such as Tailwind's rely on them: an unregistered
// --tw-border-style would make every var() that uses it invalid. A property
// that inherits gets its value on the root element; one that does not gets it
// on every element, at the lowest priority, so any declaration still wins.
// Only the initial value is modelled: syntax checking and animation of
// registered properties are not.
func registeredInitials(doc *onehtml.Document) string {
	var b strings.Builder
	n := 0
	for _, sh := range doc.Stylesheets() {
		for r := range sh.Rules() {
			sel := r.Selector()
			if len(sel) < 11 || asciiLower(sel[:10]) != "@property " {
				continue
			}
			name := trimSpace(sel[10:])
			if len(name) < 3 || name[:2] != "--" || strings.ContainsAny(name, "{};:\"'\\") {
				continue
			}
			init, inherits := "", false
			for d := range r.Declarations() {
				switch asciiLower(d.Name) {
				case "initial-value":
					init = trimSpace(d.Value)
				case "inherits":
					inherits = asciiLower(trimSpace(d.Value)) == "true"
				}
			}
			if init == "" || strings.ContainsAny(init, "{}") || n >= 4096 {
				continue
			}
			n++
			sel2 := "*"
			if inherits {
				sel2 = ":root"
			}
			b.WriteString(sel2 + "{" + name + ":" + init + "}\n")
		}
	}
	return b.String()
}
