package search

import (
	"context"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/waittest"
)

// scopedRoot is a root over apps, clipboard rows that need three letters
// and a calculator-like answer, each its own scope.
func scopedRoot(t *testing.T) (*Engine, *sink) {
	t.Helper()
	apps := &fakeProvider{spec: Spec{Section: SectionApps}, entries: []Entry{entry("Firefox"), entry("Files")}, published: make(chan struct{})}
	clip := &fakeProvider{spec: Spec{Section: SectionClipboard, MinQuery: 3}, entries: []Entry{entry("fi copied"), entry("other copied")}, published: make(chan struct{})}
	answer := &fakeProvider{spec: Spec{Section: SectionAnswer}, entries: []Entry{entry("fi answer")}}
	level := &Level{Providers: []Provider{apps, clip, answer}, Scopes: []Scope{
		{Source: config.SearchApps, Title: "Applications", Providers: []Provider{apps}},
		{Source: config.SearchClipboard, Title: "Clipboard History", Providers: []Provider{clip}},
		{Source: config.SearchBrowserTabs, Title: "Browser Tabs"},
	}}
	s := &sink{}
	e := startLevel(t, s, level, nil)
	<-apps.published
	<-clip.published
	return e, s
}

func TestALeadingWordNarrowsTheSearchToItsSource(t *testing.T) {
	e, s := scopedRoot(t)
	e.SetQuery("fi", 1)
	untilHas(t, s, "Firefox", "fi answer")
	e.SetQuery("/clip fi", 2)
	waittest.Until(t, func() bool {
		f := s.last()
		return f.Scope == "Clipboard History" && f.SetField && f.Field == "fi" && slices.Equal(titles(f), []string{"fi copied"})
	}, "the clipboard alone, below its three letters, the word gone from the field")
	e.SetQuery("", 3)
	until(t, s, "fi copied", "other copied")
	e.Widen()
	waittest.Until(t, func() bool { return s.last().Scope == "" }, "the scope gone")
}

func TestAScopeWordMatchesANameOrAPartOfIt(t *testing.T) {
	scopes := []Scope{{Source: config.SearchApps}, {Source: config.SearchBrowserTabs}, {Source: config.SearchBookmarks}, {Source: config.SearchScreenshotText}}
	for query, want := range map[string]config.LauncherSearchProvider{
		"/ap x": config.SearchApps, "/tabs x": config.SearchBrowserTabs, "/browser x": config.SearchBrowserTabs, "/book ": config.SearchBookmarks,
		"/screenshot x": config.SearchScreenshotText, "/text x": config.SearchScreenshotText, "/shots x": config.SearchScreenshotText, "/shot ": config.SearchScreenshotText,
	} {
		sc, _, ok := typedScope(scopes, query)
		if !ok || sc.Source != want {
			t.Errorf("%q names %v, want %s", query, sc, want)
		}
	}
	for _, query := range []string{"/ap", "/home/me ", "/zz x", "apps x", "/ x", "/"} {
		if sc, _, ok := typedScope(scopes, query); ok {
			t.Errorf("%q names the scope %s, want none", query, sc.Source)
		}
	}
	if sc, _, ok := typedScope([]Scope{{Source: config.SearchApps}}, "/shots x"); ok {
		t.Errorf("/shots names the scope %s without screenshot-text, want none", sc.Source)
	}
}

func TestControlNumberNarrowsToTheNthScope(t *testing.T) {
	e, s := scopedRoot(t)
	e.SetQuery("fi", 1)
	untilHas(t, s, "Firefox", "fi answer")
	e.Narrow(2)
	waittest.Until(t, func() bool {
		f := s.last()
		return f.Scope == "Clipboard History" && slices.Equal(titles(f), []string{"fi copied"})
	}, "the second scope, the query kept")
	e.Narrow(9)
	e.Narrow(1)
	waittest.Until(t, func() bool { return s.last().Scope == "Applications" }, "the first scope")
	if f := s.last(); !slices.Equal(titles(f), []string{"Files", "Firefox"}) {
		t.Errorf("rows in the apps scope = %q", titles(f))
	}
}

func TestANumberPastTheScopesChangesNothing(t *testing.T) {
	e, s := scopedRoot(t)
	e.SetQuery("fi", 1)
	untilHas(t, s, "Firefox", "fi answer")
	n := len(s.frames)
	e.Narrow(7)
	e.SetQuery("fir", 2)
	until(t, s, "#"+SectionAnswer.Title(), "fi answer", "#"+SectionApps.Title(), "Firefox")
	if f := s.last(); f.Scope != "" {
		t.Errorf("narrowed to %q by a number past the scopes", f.Scope)
	}
	if len(s.frames) <= n {
		t.Error("no frame after the query")
	}
}

func TestAScopeOutsideTheRootIsNotTyped(t *testing.T) {
	s := &sink{}
	p := &fakeProvider{spec: Spec{Section: SectionNone}, entries: []Entry{entry("/apps thing")}}
	e := startLevel(t, s, &Level{Providers: []Provider{p}}, nil)
	e.SetQuery("/apps th", 1)
	waittest.Until(t, func() bool { f := s.last(); return f.Query == "/apps th" && f.Scope == "" }, "the query read as typed")
}

func TestTheRootsScopesFollowTheConfiguredOrderAndSkipAnswers(t *testing.T) {
	cfg := config.DefaultsLauncher().Search
	cfg.Providers = []config.LauncherSearchProvider{config.SearchCalculator, config.SearchLinks, config.SearchSystem, config.SearchShell}
	root := NewRoot(cfg, config.PowerConfig{}, Deps{Getenv: func(string) string { return "" }}, t.TempDir())
	var got []config.LauncherSearchProvider
	for _, sc := range root.Scopes {
		got = append(got, sc.Source)
		if sc.Title != SourceTitle(sc.Source) || sc.Title == "" {
			t.Errorf("%s's chip reads %q", sc.Source, sc.Title)
		}
	}
	if want := []config.LauncherSearchProvider{config.SearchLinks, config.SearchSystem}; !slices.Equal(got, want) {
		t.Errorf("scopes %v, want %v: the calculator and the shell only answer", got, want)
	}
	if sc := prefixedScope(root.prefixScopes, ">ls"); sc == nil || sc.Source != config.SearchShell {
		t.Errorf("the shell's prefix names %v, want the shell", sc)
	}
}

type prefixedFake struct {
	fakeProvider
	list []string
}

func (p *prefixedFake) prefixes() []string { return p.list }

func TestASourcePrefixNarrowsTheSearch(t *testing.T) {
	apps := &fakeProvider{spec: Spec{Section: SectionApps}, entries: []Entry{entry("ws 3 app")}}
	work := &prefixedFake{fakeProvider{spec: Spec{Section: SectionWorkspaces}, entries: []Entry{entry("ws 3"), entry("Workspace 2")}}, []string{"ws"}}
	level := &Level{Providers: []Provider{apps, work}, Scopes: []Scope{
		{Source: config.SearchApps, Title: "Applications", Providers: []Provider{apps}},
		{Source: config.SearchWorkspaces, Title: "Workspaces", Providers: []Provider{work}},
	}}
	s := &sink{}
	e := startLevel(t, s, level, nil)
	e.SetQuery("ws 3", 1)
	waittest.Until(t, func() bool {
		f := s.last()
		return f.Scope == "Workspaces" && f.Query == "ws 3" && slices.Equal(titles(f), []string{"ws 3"})
	}, "the workspace source alone with its prefix kept")
	e.SetQuery("", 2)
	until(t, s, "ws 3", "Workspace 2")
	e.Widen()
	waittest.Until(t, func() bool { return s.last().Scope == "" }, "the scope gone")
}

func TestAPrefixNamesItsSourceOnlyAsAWholeWordAtTheStart(t *testing.T) {
	scopes := []Scope{{Source: config.SearchTimers, Title: "Timers", prefixes: []string{"timer"}}, {Source: config.SearchShell, Title: "Shell", prefixes: []string{">"}}}
	for query, want := range map[string]config.LauncherSearchProvider{
		"timer 5": config.SearchTimers, "TIMER": config.SearchTimers, ">ls": config.SearchShell, ">": config.SearchShell,
	} {
		sc := prefixedScope(scopes, query)
		if sc == nil || sc.Source != want {
			t.Errorf("%q names %v, want %s", query, sc, want)
		}
	}
	for _, query := range []string{"x timer ", "timer5", "timer-", "ls >", "", "time"} {
		if sc := prefixedScope(scopes, query); sc != nil {
			t.Errorf("%q names the scope %s, want none", query, sc.Source)
		}
	}
}

// takesQuery is a row that takes an argument.
type takesQuery struct {
	fakeProvider
	passed chan string
}

func (*takesQuery) TakesQuery(e Entry) bool { return e.ID == "takes" }

func (p *takesQuery) PassQuery(_ context.Context, _ Entry, query string) Outcome {
	p.passed <- query
	return Close{}
}

func TestTabHandsTheQueryToARowThatTakesIt(t *testing.T) {
	s := &sink{}
	p := &takesQuery{passed: make(chan string, 1)}
	p.spec, p.entries = Spec{Section: SectionNone}, []Entry{entry("takes"), entry("taken not")}
	e := start(t, s, nil, p)
	e.SetQuery("take", 1)
	untilHas(t, s, "takes", "taken not")
	rows := s.last().Rows
	takes := rows[slices.IndexFunc(rows, func(r Row) bool { return r.Entry.ID == "takes" })]
	other := rows[slices.IndexFunc(rows, func(r Row) bool { return r.Entry.ID == "taken not" })]
	if !takes.TakesQuery() || other.TakesQuery() {
		t.Fatalf("TakesQuery: %v for the row that takes it, %v for the one that does not", takes.TakesQuery(), other.TakesQuery())
	}
	e.PassQuery("taken not")
	e.PassQuery("takes")
	if got := waittest.For(t, p.passed, "the query handed over"); got != "take" {
		t.Errorf("handed %q, want the query", got)
	}
	select {
	case got := <-p.passed:
		t.Errorf("a row that takes no query was handed %q", got)
	default:
	}
}
