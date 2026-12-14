package search

import (
	"reflect"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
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
	for _, named := range []func(name string) bool{
		func(name string) bool { return strings.HasPrefix(name, word) },
		func(name string) bool { return strings.Contains(name, "-"+word) },
	} {
		if i := slices.IndexFunc(scopes, func(s Scope) bool { return named(string(s.Source)) }); i >= 0 {
			return &scopes[i], rest, true
		}
	}
	return nil, "", false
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
	return i18n.Settings().Get(config.EnumLabelKey(reflect.TypeFor[config.LauncherSearchProvider]().Name(), string(source)))
}
