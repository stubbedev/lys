// Package posixlocale reads which locale the environment names for each
// category, as setlocale does.
package posixlocale

import "cmp"

// The variables that name a locale for every category: AllEnv before a
// category's own, LangEnv after it.
const (
	AllEnv  = "LC_ALL"
	LangEnv = "LANG"
)

// Category is a locale category, named by its own variable.
type Category string

// The categories.
const (
	Character      = "LC_CTYPE"
	Numeric        = "LC_NUMERIC"
	Time           = "LC_TIME"
	Monetary       = "LC_MONETARY"
	Messages       = "LC_MESSAGES"
	Paper          = "LC_PAPER"
	Measurement    = "LC_MEASUREMENT"
	Identification = "LC_IDENTIFICATION"
)

// Name is the locale getenv names for c, "" when it names none.
func Name(getenv func(string) string, c Category) string {
	return cmp.Or(getenv(AllEnv), getenv(string(c)), getenv(LangEnv))
}
