package search

import (
	"context"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// FallbacksConfig is what the fallbacks search with: the configured
// fallbacks in their order, how a search opens, the web engine (nil:
// none), the quick links, the scripts (nil: none) and whether the root
// can be narrowed to a source.
type FallbacksConfig struct {
	Env        Env
	Order      []config.LauncherFallback
	Web        *Web
	Quicklinks []config.LauncherQuicklink
	Scripts    *Scripts
	AskAI      func(ctx context.Context, query string) Outcome
	Narrows    func(source config.LauncherSearchProvider) bool
}

// Fallbacks closes the list with the ways to search elsewhere
// launcher.search.fallbacks names, in its order: every one when nothing
// else matches or the query is long, else only the first.
type Fallbacks struct {
	c FallbacksConfig
	// kinds are the configured fallbacks' row builders, in their order.
	kinds []fallbackKind
}

// fallbackKind builds one fallback's rows for a query: loaded are the
// script commands Fallbacks loaded.
type fallbackKind func(f *Fallbacks, query string, loaded []Entry) []Entry

// fallbackKinds builds each fallback's rows.
var fallbackKinds = map[config.LauncherFallback]fallbackKind{
	config.FallbackWeb:        (*Fallbacks).web,
	config.FallbackQuicklinks: (*Fallbacks).quicklinks,
	config.FallbackFiles:      narrowTo(config.SearchFiles, "launcher-fallback-files", iconFolder),
	config.FallbackMail:       narrowTo(config.SearchMail, "launcher-fallback-mail", launcher.IconName(symbolic.Mail)),
	config.FallbackScripts:    (*Fallbacks).scripts,
	config.FallbackAI:         (*Fallbacks).ai,
}

// NewFallbacks offers c's fallbacks; one it cannot offer (Mail without a
// mail source) offers nothing.
func NewFallbacks(c FallbacksConfig) *Fallbacks {
	f := &Fallbacks{c: c, kinds: make([]fallbackKind, len(c.Order))}
	for i, kind := range c.Order {
		f.kinds[i] = fallbackKinds[kind]
	}
	return f
}

// Spec implements Provider.
func (*Fallbacks) Spec() Spec { return Spec{Section: SectionFallbacks} }

// Whole implements Whole.
func (*Fallbacks) Whole() {}

// Load implements Loader: the script commands, for the scripts fallback.
func (f *Fallbacks) Load(ctx context.Context, publish func([]Entry)) {
	if f.c.Scripts != nil {
		f.c.Scripts.Load(ctx, publish)
	}
}

// Fallbacks implements Fallback.
func (f *Fallbacks) Fallbacks(query string, loaded []Entry, all bool) []Entry {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil
	}
	var out []Entry
	for _, kind := range f.kinds {
		rows := kind(f, q, loaded)
		if !all && len(rows) > 0 {
			return rows[:1]
		}
		out = append(out, rows...)
	}
	return out
}

// fallbackRow is a fallback row's data: what it does.
type fallbackRow interface{ actions(f *Fallbacks) []Action }

// Actions implements Provider.
func (f *Fallbacks) Actions(e Entry) []Action {
	if r, ok := e.Data.(fallbackRow); ok {
		return r.actions(f)
	}
	return nil
}

func (r webSearch) actions(f *Fallbacks) []Action { return webActions(f.c.Env, r.target) }

func (f *Fallbacks) ai(query string, _ []Entry) []Entry {
	if f.c.AskAI == nil {
		return nil
	}
	return []Entry{aiFallback{query: query}.entry()}
}

type aiFallback struct{ query string }

func (r aiFallback) entry() Entry {
	return Entry{
		ID: "fallback:ai", Title: shelllocale.T("launcher-fallback-ai", i18n.Str("query", r.query)),
		Icon: launcher.IconName(symbolic.MessageCircle), Data: r,
	}
}

func (r aiFallback) actions(f *Fallbacks) []Action {
	return []Action{{Title: shelllocale.T("launcher-action-ask-ai"), Icon: symbolic.MessageCircle, Run: func(ctx context.Context) Outcome {
		return f.c.AskAI(ctx, r.query)
	}}}
}

func (f *Fallbacks) web(query string, _ []Entry) []Entry {
	if f.c.Web == nil {
		return nil
	}
	return f.c.Web.Answer(query)
}

func (f *Fallbacks) quicklinks(query string, _ []Entry) []Entry {
	var rows []Entry
	for _, q := range f.c.Quicklinks {
		target, ok := config.FillQueryURL(q.URL, query)
		if !ok {
			continue
		}
		rows = append(rows, Entry{
			ID: "fallback-quicklink:" + q.Name, Learn: "quicklink:" + q.Name, Title: shelllocale.T("launcher-web-search", i18n.Str("engine", q.Name), i18n.Str("query", query)),
			Subtitle: target, Icon: linkIcon(q.Icon), Data: webSearch{target: target},
		})
	}
	return rows
}

// narrowed is a search of one source: the source and the query.
type narrowed struct {
	source config.LauncherSearchProvider
	query  string
}

func (r narrowed) actions(*Fallbacks) []Action {
	return []Action{{Title: shelllocale.T("launcher-action-search"), Icon: symbolic.Search, Run: func(context.Context) Outcome {
		return Narrow{Source: r.source, Text: r.query}
	}}}
}

// narrowTo is the fallback searching source, its row titled by key:
// none while the root cannot be narrowed to it.
func narrowTo(source config.LauncherSearchProvider, key string, icon launcher.Icon) fallbackKind {
	return func(f *Fallbacks, query string, _ []Entry) []Entry {
		if f.c.Narrows == nil || !f.c.Narrows(source) {
			return nil
		}
		return []Entry{{ID: "fallback:" + string(source), Title: shelllocale.T(key, i18n.Str("query", query)), Icon: icon, Data: narrowed{source: source, query: query}}}
	}
}

// scriptRun is a script command run with the query as its first
// argument.
type scriptRun struct {
	script Script
	query  string
}

func (r scriptRun) actions(f *Fallbacks) []Action {
	return []Action{{Title: shelllocale.T("launcher-action-run"), Icon: symbolic.Play, Run: func(ctx context.Context) Outcome {
		return f.c.Scripts.withValues(ctx, r.script, []string{r.query})
	}}}
}

func (f *Fallbacks) scripts(query string, loaded []Entry) []Entry {
	var rows []Entry
	for _, e := range loaded {
		sc, ok := e.Data.(Script)
		if !ok || !f.c.Scripts.TakesQuery(e) {
			continue
		}
		rows = append(rows, Entry{
			ID: "fallback-" + e.ID, Learn: e.Learn, Title: shelllocale.T("launcher-fallback-script", i18n.Str("script", sc.Title), i18n.Str("query", query)),
			Icon: e.Icon, Data: scriptRun{script: sc, query: query},
		})
	}
	return rows
}
