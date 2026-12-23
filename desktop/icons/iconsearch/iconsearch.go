// Package iconsearch finds icons by a part of their name.
package iconsearch

import "github.com/stubbedev/lys/desktop/launchermatch"

// Index is a set of icon names to search.
type Index struct {
	names  []string
	engine *launchermatch.Engine
}

// New indexes names.
func New(names []string) Index {
	opts := launchermatch.DefaultOptions()
	opts.Method, opts.Case, opts.Sort = launchermatch.MatchFuzzy, launchermatch.CaseModeSmart, true
	engine := launchermatch.NewEngine(opts)
	engine.SetTexts(names, nil)
	return Index{names: names, engine: engine}
}

// Search is the names query matches as the launcher's fuzzy mode does,
// best first, case-sensitive only for a query with a capital.
func (i Index) Search(query string) []string {
	i.engine.SetQuery(query)
	matched := i.engine.Matched()
	found := make([]string, len(matched))
	for n, at := range matched {
		found[n] = i.names[at]
	}
	return found
}
