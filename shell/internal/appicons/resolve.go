package appicons

import (
	"sort"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/glob"
)

// The prefixes of the patterns that a user maps to an icon: titlePrefix
// matches the window title, app: (or no prefix) the app id.
const (
	titlePrefix = "title:"
	appPrefix   = "app:"
)

// resolvedLimit bounds the memo: a title-following map sees every title
// a window ever had, so the memo starts over once it holds this many.
const resolvedLimit = 1024

// Window is what the resolver reads off a compositor window. The Has
// flags distinguish an unset field from an empty one.
type Window struct {
	AppID    string
	Title    string
	HasAppID bool
	HasTitle bool
}

// Resolver picks windows' icons under one user map and one built-in table,
// the user's patterns split and sorted once and every answer memoized. It
// belongs to one goroutine.
type Resolver struct {
	titles   []config.IconMapping
	apps     []config.IconMapping
	builtin  []config.IconMapping
	fallback string
	resolved map[Window]string
}

// HasTitlePatterns reports whether the user map matches window titles,
// so a title change can change an icon.
func HasTitlePatterns(userMap map[string]string) bool {
	for key := range userMap {
		if strings.HasPrefix(key, titlePrefix) {
			return true
		}
	}
	return false
}

// NewResolver is the resolver for userMap before builtin, whose patterns
// match the app id, falling back to fallback.
func NewResolver(userMap map[string]string, builtin []config.IconMapping, fallback string) *Resolver {
	keys := make([]string, 0, len(userMap))
	for key := range userMap {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	r := &Resolver{builtin: builtin, fallback: fallback, resolved: map[Window]string{}}
	for _, key := range keys {
		if pattern, ok := strings.CutPrefix(key, titlePrefix); ok {
			r.titles = append(r.titles, config.IconMapping{Pattern: pattern, Icon: userMap[key]})
			continue
		}
		r.apps = append(r.apps, config.IconMapping{Pattern: strings.TrimPrefix(key, appPrefix), Icon: userMap[key]})
	}
	return r
}

// Resolve picks a window's icon: title-prefixed user patterns against
// the title first, then app- or un-prefixed user patterns against the
// app id, then the built-in table, then the fallback. User patterns are
// tried in sorted key order. Matching is glob.Wildcard: case-sensitive.
func (r *Resolver) Resolve(w Window) string {
	if len(r.titles) == 0 {
		w.Title, w.HasTitle = "", false
	}
	if icon, ok := r.resolved[w]; ok {
		return icon
	}
	if len(r.resolved) >= resolvedLimit {
		clear(r.resolved)
	}
	icon := r.resolve(w)
	r.resolved[w] = icon
	return icon
}

func (r *Resolver) resolve(w Window) string {
	if w.HasTitle {
		if icon, ok := match(r.titles, w.Title); ok {
			return icon
		}
	}
	if !w.HasAppID {
		return r.fallback
	}
	if icon, ok := match(r.apps, w.AppID); ok {
		return icon
	}
	if icon, ok := match(r.builtin, w.AppID); ok {
		return icon
	}
	return r.fallback
}

func match(patterns []config.IconMapping, query string) (string, bool) {
	for _, p := range patterns {
		if glob.Wildcard(p.Pattern, query) {
			return p.Icon, true
		}
	}
	return "", false
}
