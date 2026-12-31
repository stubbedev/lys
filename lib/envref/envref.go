// Package envref reads the variables of the environment that a configuration
// value names, so that every program of lys writes them the same way.
package envref

import (
	"cmp"

	"github.com/stubbedev/lys/lib/lazy"
)

// reference is ${NAME} or ${NAME:-what it is otherwise}.
var reference = lazy.Regexp{Pattern: `\$\{([A-Za-z_][A-Za-z0-9_]*)(:-([^}]*))?\}`}

// Alone reports whether text is one ${NAME} and nothing else, so that it says
// nothing of what the variable holds.
func Alone(text string) bool {
	m := reference.Get().FindStringSubmatch(text)
	return m != nil && m[0] == text && m[2] == ""
}

// Expand is text with the variables it names replaced by what get has of them,
// or by the text they have for want of it. missing are the names of those with
// neither, which are left out.
func Expand(text string, get func(name string) string) (out string, missing []string) {
	out = reference.Get().ReplaceAllStringFunc(text, func(found string) string {
		m := reference.Get().FindStringSubmatch(found)
		value := get(m[1])
		if value == "" && m[2] == "" {
			missing = append(missing, m[1])
		}
		return cmp.Or(value, m[3])
	})
	return out, missing
}
