package search

import (
	"context"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// Links offers the configured quick links. A link whose URL takes
// {query} completes to its keyword: "gh rust" answers with the filled
// URL.
type Links struct {
	env   Env
	links []config.LauncherQuicklink
}

// NewLinks offers links.
func NewLinks(env Env, links []config.LauncherQuicklink) *Links {
	return &Links{env: env, links: links}
}

// Spec implements Provider.
func (*Links) Spec() Spec { return Spec{Section: SectionLinks, Weight: 8} }

func linkIcon(raw string) launcher.Icon {
	if raw == "" {
		return launcher.IconName(symbolic.Link)
	}
	return appIcon(raw, symbolic.Link)
}

// Load implements Provider.
func (l *Links) Load(_ context.Context, publish func([]Entry)) {
	entries := make([]Entry, 0, len(l.links))
	for _, q := range l.links {
		id := "quicklink:" + q.Name
		e := Entry{ID: id, Learn: id, Title: q.Name, Subtitle: q.URL, Keywords: q.Keyword, Icon: linkIcon(q.Icon), Data: q}
		if strings.Contains(q.URL, config.QueryToken) && q.Keyword != "" {
			e.Completion = q.Keyword + " "
		}
		entries = append(entries, e)
	}
	publish(entries)
}

// filledLink is a quick link with its query in.
type filledLink struct {
	name, url string
}

// Answer implements Answerer: "<keyword> <text>" fills that link.
func (l *Links) Answer(query string) []Entry {
	word, rest, ok := strings.Cut(strings.TrimLeft(query, " "), " ")
	rest = strings.TrimSpace(rest)
	if !ok || rest == "" {
		return nil
	}
	var out []Entry
	for _, q := range l.links {
		if q.Keyword != word {
			continue
		}
		if target, ok := config.FillQueryURL(q.URL, rest); ok {
			out = append(out, Entry{
				ID: "quicklink-filled:" + q.Name, Learn: "quicklink:" + q.Name, Title: q.Name + ": " + rest, Subtitle: target,
				Icon: linkIcon(q.Icon), Data: filledLink{name: q.Name, url: target},
			})
		}
	}
	return out
}

// Actions implements Provider.
func (l *Links) Actions(e Entry) []Action {
	switch d := e.Data.(type) {
	case filledLink:
		return l.urlActions(d.url)
	case config.LauncherQuicklink:
		if !strings.Contains(d.URL, config.QueryToken) {
			return l.urlActions(d.URL)
		}
		// Enter on a link that wants a query asks for one.
		return []Action{{Title: shelllocale.T("launcher-action-open"), Icon: symbolic.Open, Run: func(context.Context) Outcome {
			if d.Keyword != "" {
				return SetQuery{Text: d.Keyword + " "}
			}
			return Push{Level: l.queryLevel(d)}
		}}}
	}
	return nil
}

func (l *Links) urlActions(target string) []Action {
	return []Action{
		{Title: shelllocale.T("launcher-action-open"), Icon: symbolic.Open, Run: func(context.Context) Outcome {
			return l.env.open(shelllocale.T("launcher-action-open"), target)
		}},
		copyAction(shelllocale.T("launcher-action-copy-url"), target),
	}
}

// queryLevel asks for a keyword-less link's query in the field.
func (l *Links) queryLevel(q config.LauncherQuicklink) *Level {
	return &Level{
		Title: q.Name, Placeholder: shelllocale.T("launcher-placeholder-query"), SubmitTitle: shelllocale.T("launcher-action-open"),
		Submit: func(_ context.Context, text string) Outcome {
			target, ok := config.FillQueryURL(q.URL, strings.TrimSpace(text))
			if !ok {
				return Stay{}
			}
			return l.env.open(q.Name, target)
		},
	}
}
