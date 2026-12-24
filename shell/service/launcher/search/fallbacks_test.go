package search

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/lib/fdtest"
	"github.com/stubbedev/lys/lib/waittest"
)

// fallbacksOver offers every kind of fallback in order, files and mail
// narrowable, scripts read from dir.
func fallbacksOver(order []config.LauncherFallback, dir string) *Fallbacks {
	return NewFallbacks(FallbacksConfig{
		Order: order, Web: NewWeb("Web", "https://web/?q={query}"),
		Quicklinks: []config.LauncherQuicklink{
			{Name: "Wiki", URL: "https://wiki/?s={query}", Keyword: "w"},
			{Name: "Home", URL: "https://home/"},
		},
		Scripts: NewScripts(ScriptsDeps{Dir: dir}),
		Narrows: func(source config.LauncherSearchProvider) bool { return source == config.SearchFiles },
	})
}

func fallbackTitles(rows []Entry) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.Title
	}
	return out
}

func TestFallbacksComeInTheConfiguredOrder(t *testing.T) {
	dir := t.TempDir()
	fdtest.WriteExecutable(t, filepath.Join(dir, "translate"), []byte("#!/bin/sh\n# @lys.title Translate\n# @lys.argument text\n"))
	fdtest.WriteExecutable(t, filepath.Join(dir, "plain"), []byte("#!/bin/sh\n# @lys.title Plain\n"))
	f := fallbacksOver([]config.LauncherFallback{config.FallbackScripts, config.FallbackFiles, config.FallbackMail, config.FallbackQuicklinks, config.FallbackWeb}, dir)
	var loaded []Entry
	f.Load(context.Background(), func(e []Entry) { loaded = e })
	got := fallbackTitles(f.Fallbacks(" hola ", loaded, true))
	want := []string{
		shelllocale.T("launcher-fallback-script", i18n.Str("script", "Translate"), i18n.Str("query", "hola")),
		shelllocale.T("launcher-fallback-files", i18n.Str("query", "hola")),
		shelllocale.T("launcher-web-search", i18n.Str("engine", "Wiki"), i18n.Str("query", "hola")),
		shelllocale.T("launcher-web-search", i18n.Str("engine", "Web"), i18n.Str("query", "hola")),
	}
	if !slices.Equal(got, want) {
		t.Errorf("fallbacks %q, want %q: a script with no argument, mail without a mail source and a link without {query} offer none", got, want)
	}
	if first := fallbackTitles(f.Fallbacks("hola", loaded, false)); !slices.Equal(first, want[:1]) {
		t.Errorf("only the first: %q", first)
	}
	if f.Fallbacks("  ", loaded, true) != nil {
		t.Error("a blank query has fallbacks")
	}
}

func TestEveryFallbackShowsWhenNothingElseMatchesOrTheQueryIsLong(t *testing.T) {
	s := &sink{}
	apps := &fakeProvider{spec: Spec{Section: SectionApps}, entries: []Entry{entry("Firefox")}, published: make(chan struct{})}
	e := start(t, s, nil, apps, fallbacksOver([]config.LauncherFallback{config.FallbackWeb, config.FallbackFiles}, t.TempDir()))
	<-apps.published
	web := func(q string) string {
		return shelllocale.T("launcher-web-search", i18n.Str("engine", "Web"), i18n.Str("query", q))
	}
	files := func(q string) string { return shelllocale.T("launcher-fallback-files", i18n.Str("query", q)) }
	e.SetQuery("fire", 1)
	until(t, s, "#"+SectionApps.Title(), "Firefox", "#"+SectionFallbacks.Title(), web("fire"))
	e.SetQuery("zzz", 2)
	until(t, s, "#"+SectionFallbacks.Title(), web("zzz"), files("zzz"))
	long := "firefox " + strings.Repeat("x", fallbackAllQuery)
	apps.entries = []Entry{entry(long)}
	e.SetQuery(long, 3)
	waittest.Until(t, func() bool { return slices.Contains(titles(s.last()), files(long)) }, "every fallback on a long query")
}

func TestTheFilesFallbackNarrowsTheRootToFiles(t *testing.T) {
	files := &fakeProvider{spec: Spec{Section: SectionFiles, MinQuery: 3}, entries: []Entry{entry("notes.txt")}}
	f := fallbacksOver([]config.LauncherFallback{config.FallbackFiles}, t.TempDir())
	level := &Level{Providers: []Provider{files, f}, Scopes: []Scope{{Source: config.SearchFiles, Title: "Files", Providers: []Provider{files}}}}
	s := &sink{}
	e := startLevel(t, s, level, nil)
	e.SetQuery("no", 1)
	want := shelllocale.T("launcher-fallback-files", i18n.Str("query", "no"))
	waittest.Until(t, func() bool { return slices.Contains(titles(s.last()), want) }, "the files fallback")
	e.Activate("fallback:files", 0)
	waittest.Until(t, func() bool {
		fr := s.last()
		return fr.Scope == "Files" && fr.Field == "no" && slices.Equal(titles(fr), []string{"notes.txt"})
	}, "the root narrowed to files with the query")
}

func TestAScriptFallbackRunsTheScriptWithTheQuery(t *testing.T) {
	dir := t.TempDir()
	fdtest.WriteExecutable(t, filepath.Join(dir, "echo"), []byte("#!/bin/sh\n# @lys.title Echo\n# @lys.output copy\n# @lys.argument text\nprintf '%s' \"$1\"\n"))
	f := fallbacksOver([]config.LauncherFallback{config.FallbackScripts}, dir)
	var loaded []Entry
	f.Load(context.Background(), func(e []Entry) { loaded = e })
	rows := f.Fallbacks("$(rm -rf ~)", loaded, true)
	if len(rows) != 1 {
		t.Fatalf("rows %q", fallbackTitles(rows))
	}
	if c, ok := f.Actions(rows[0])[0].Run(context.Background()).(Copy); !ok || c.Text != "$(rm -rf ~)" {
		t.Errorf("the script ran to %#v, want the query back as data", c)
	}
}

func TestTabHandsAScriptCommandTheQueryAsItsFirstArgument(t *testing.T) {
	dir := t.TempDir()
	fdtest.WriteExecutable(t, filepath.Join(dir, "two"), []byte("#!/bin/sh\n# @lys.title Two\n# @lys.argument a\n# @lys.argument b\n"))
	fdtest.WriteExecutable(t, filepath.Join(dir, "none"), []byte("#!/bin/sh\n# @lys.title None\n"))
	p := NewScripts(ScriptsDeps{Dir: dir})
	var rows []Entry
	p.Load(context.Background(), func(e []Entry) { rows = e })
	byTitle := func(title string) Entry {
		return rows[slices.IndexFunc(rows, func(e Entry) bool { return e.Title == title })]
	}
	if p.TakesQuery(byTitle("None")) || !p.TakesQuery(byTitle("Two")) {
		t.Fatal("only a script with an argument takes the query")
	}
	push, ok := p.PassQuery(context.Background(), byTitle("Two"), "first").(Push)
	if !ok {
		t.Fatalf("PassQuery = %#v, want the form", push)
	}
	if got := formSubtitles(t, push.Level); !slices.Equal(got, []string{"first", shelllocale.T("launcher-script-field-required")}) {
		t.Fatalf("the form holds %q, want the query as the first argument and the second still to fill", got)
	}
	if o := p.PassQuery(context.Background(), byTitle("None"), "x"); o != nil {
		t.Errorf("a script without arguments was handed the query: %#v", o)
	}
}

func TestTheRootReadsTheScriptFallbacksWithoutTheScriptsSource(t *testing.T) {
	dir := t.TempDir()
	fdtest.WriteExecutable(t, filepath.Join(dir, "translate"), []byte("#!/bin/sh\n# @lys.title Translate\n# @lys.argument text\n"))
	cfg := config.DefaultsLauncher().Search
	cfg.Providers = []config.LauncherSearchProvider{config.SearchWeb}
	cfg.Fallbacks = []config.LauncherFallback{config.FallbackScripts, config.FallbackWeb}
	cfg.CommandsDir = dir
	s := &sink{}
	e := startLevel(t, s, NewRoot(cfg, config.PowerConfig{}, Deps{Getenv: func(string) string { return "" }, Sources: NewSources(nil, time.Now)}, t.TempDir()), nil)
	e.SetQuery("hola", 1)
	until(t, s, "#"+SectionFallbacks.Title(),
		shelllocale.T("launcher-fallback-script", i18n.Str("script", "Translate"), i18n.Str("query", "hola")),
		shelllocale.T("launcher-web-search", i18n.Str("engine", cfg.WebEngine), i18n.Str("query", "hola")))
	cfg.Providers = nil
	if root := NewRoot(cfg, config.PowerConfig{}, Deps{Getenv: func(string) string { return "" }}, t.TempDir()); len(root.Providers) != 0 {
		t.Errorf("fallbacks without the web source: %d providers", len(root.Providers))
	}
}

func TestEveryFallbackHasItsRows(t *testing.T) {
	for _, kind := range []config.LauncherFallback{config.FallbackWeb, config.FallbackQuicklinks, config.FallbackFiles, config.FallbackMail, config.FallbackScripts} {
		if fallbackKinds[kind] == nil {
			t.Errorf("the %s fallback builds no rows", kind)
		}
	}
}
