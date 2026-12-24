package search

import (
	"reflect"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/settingslocale"
)

// scopeLead starts a query that names a scope: `/apps firefox`.
const scopeLead = '/'

// scopeKeys is how many scopes Ctrl+1…9 reach.
const scopeKeys = 9

// typedScope is the scope a query names with its leading `/word` and a
// space, and the query after it: the first scope whose name starts with
// word, else the first one a part of whose hyphenated name does (`/tabs`
// for browser-tabs). A query naming none, or not ending its word with a
// space yet, is no scope's.
func typedScope(scopes []Scope, query string) (*Scope, string, bool) {
	if len(scopes) == 0 || len(query) < 2 || query[0] != scopeLead {
		return nil, "", false
	}
	word, rest, ok := strings.Cut(query[1:], " ")
	if !ok || word == "" {
		return nil, "", false
	}
	for _, named := range []func(s Scope) bool{
		func(s Scope) bool {
			return strings.HasPrefix(string(s.Source), word) || slices.ContainsFunc(scopeAliases(s.Source), func(alias string) bool { return strings.HasPrefix(alias, word) })
		},
		func(s Scope) bool { return strings.Contains(string(s.Source), "-"+word) },
	} {
		if i := slices.IndexFunc(scopes, named); i >= 0 {
			return &scopes[i], rest, true
		}
	}
	return nil, "", false
}

func scopeAliases(source config.LauncherSearchProvider) []string {
	if source == config.SearchScreenshotText {
		return []string{"shots"}
	}
	return nil
}

type prefixed interface {
	prefixes() []string
}

func prefixesOf(providers []Provider) []string {
	var out []string
	for _, p := range providers {
		pr, ok := providerAs[prefixed](p)
		if !ok {
			continue
		}
		for _, prefix := range pr.prefixes() {
			if prefix != "" && !slices.Contains(out, prefix) {
				out = append(out, prefix)
			}
		}
	}
	return out
}

func prefixMatch(query, prefix string) bool {
	if prefix == "" || len(query) < len(prefix) || !strings.EqualFold(query[:len(prefix)], prefix) {
		return false
	}
	if len(query) == len(prefix) {
		return true
	}
	last, _ := utf8.DecodeLastRuneInString(prefix)
	return !wordRune(last) || query[len(prefix)] == ' '
}

func wordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

func (st *levelState) prefixScope(query string) *Scope {
	if sc := prefixedScope(st.level.prefixScopes, query); sc != nil {
		return sc
	}
	return prefixedScope(st.level.Scopes, query)
}

func prefixedScope(scopes []Scope, query string) *Scope {
	for i := range scopes {
		prefixes := scopes[i].prefixes
		if prefixes == nil {
			prefixes = prefixesOf(scopes[i].Providers)
		}
		for _, prefix := range prefixes {
			if prefixMatch(query, prefix) {
				return &scopes[i]
			}
		}
	}
	return nil
}

// scopeOf is the scope of source among scopes, nil for none.
func scopeOf(scopes []Scope, source config.LauncherSearchProvider) *Scope {
	if i := slices.IndexFunc(scopes, func(s Scope) bool { return s.Source == source }); i >= 0 {
		return &scopes[i]
	}
	return nil
}

// numberedScope is the n-th (1-based) scope Ctrl+n reaches, nil past
// them.
func numberedScope(scopes []Scope, n int) *Scope {
	if n < 1 || n > min(len(scopes), scopeKeys) {
		return nil
	}
	return &scopes[n-1]
}

// narrow keeps st's search to sc, or to every source for nil.
func (st *levelState) narrow(sc *Scope) {
	st.scope = sc
	for _, c := range st.corpora {
		c.outOfScope = sc != nil && !slices.Contains(sc.Providers, c.prov)
	}
}

// setQuery has st search for text, narrowed to the scope text names when
// it searches every source. It reports whether that took the scope's name
// off the query, so that the field no longer holds it.
func (st *levelState) setQuery(text string) (shortened bool) {
	if st.scope == nil {
		if sc, rest, ok := typedScope(st.level.Scopes, text); ok {
			st.narrow(sc)
			st.query = rest
			return true
		}
		if sc := st.prefixScope(text); sc != nil {
			st.narrow(sc)
		}
	}
	st.query = text
	return false
}

// scopeTitle is the chip naming st's scope, "" for none.
func (st *levelState) scopeTitle() string {
	if st.scope == nil {
		return ""
	}
	return st.scope.Title
}

// minQuery is the query length below which c's rows stay out: none in a
// scope, which says what is wanted, but for a Querier, which asks
// something beyond the process for each query.
func (st *levelState) minQuery(c *corpus) int {
	if _, asks := c.prov.(Querier); st.scope != nil && !asks {
		return 0
	}
	return c.spec.MinQuery
}

// SourceTitle is a source's name as the settings list it.
func SourceTitle(source config.LauncherSearchProvider) string {
	return settingslocale.Desktop().Get(config.EnumLabelKey(reflect.TypeFor[config.LauncherSearchProvider]().Name(), string(source)))
}
