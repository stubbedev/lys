package search

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"sync"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/config/configtest"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/shell/service/launcher/modes"
	"github.com/stubbedev/lys/shell/service/launcher/rowid"
)

// fakeConfig is a config that holds search. It records the writes saved;
// err refuses every one.
type fakeConfig struct {
	search config.LauncherSearchConfig
	mu     sync.Mutex
	writes []config.Write
	err    error
}

func (f *fakeConfig) Write(_ context.Context, change config.Change) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	cur := config.Defaults()
	cur.Launcher.Search = f.search
	f.writes = append(f.writes, configtest.Written(cur, []config.Change{change})...)
	return nil
}

func (f *fakeConfig) saved() []config.Write {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.writes)
}

// shortcutRoot is a root of two sources, apps and links, named by
// shortcuts.
func shortcutRoot(sc *Shortcuts) *Level {
	apps := &fakeProvider{spec: Spec{Section: SectionApps}, entries: []Entry{entry("Firefox"), entry("Files"), entry("Foot")}}
	links := &fakeProvider{spec: Spec{Section: SectionLinks}, entries: []Entry{entry("Forum")}}
	return &Level{
		Providers: []Provider{apps, links},
		Scopes: []Scope{
			{Source: config.SearchApps, Title: "Apps", Providers: []Provider{apps}},
			{Source: config.SearchLinks, Title: "Links", Providers: []Provider{links}},
		},
		Shortcuts: sc,
	}
}

func TestAnAliasTypedWholePutsItsRowFirstAndNowhereElse(t *testing.T) {
	s := &sink{}
	sc := NewShortcuts(config.LauncherSearchConfig{Aliases: []config.LauncherAlias{{Alias: "fo", Row: "links/Forum"}}}, nil, nil)
	e := startLevel(t, s, shortcutRoot(sc), nil)
	for i, q := range []string{"fo", "FO "} {
		e.SetQuery(q, uint64(i+1))
		got := titles(frameWhere(t, s, func(f Frame) bool { return f.Query == q && len(f.Rows) > 0 }))
		if len(got) < 2 || got[0] != "#"+SectionLinks.Title() || got[1] != "Forum" || countOf(got, "Forum") != 1 {
			t.Errorf("the alias %q lists %q, want Forum first under its heading, once", q, got)
		}
	}
	e.SetQuery("for", 3)
	got := titles(frameWhere(t, s, func(f Frame) bool { return f.Query == "for" && len(f.Rows) > 0 }))
	if countOf(got, "Forum") != 1 {
		t.Errorf("a query that is no alias lists %q", got)
	}
	e.SetQuery("foo", 4)
	got = titles(frameWhere(t, s, func(f Frame) bool { return f.Query == "foo" && len(f.Rows) > 0 }))
	if countOf(got, "Forum") != 0 {
		t.Errorf("a query only beginning with the alias lists the aliased row: %q", got)
	}
}

func countOf(rows []string, title string) int {
	n := 0
	for _, r := range rows {
		if r == title {
			n++
		}
	}
	return n
}

func TestAnAliasOfARowGoneRanksNothing(t *testing.T) {
	s := &sink{}
	sc := NewShortcuts(config.LauncherSearchConfig{Aliases: []config.LauncherAlias{{Alias: "q", Row: "links/Gone"}, {Alias: "z", Row: "nosuch"}}}, nil, nil)
	e := startLevel(t, s, shortcutRoot(sc), nil)
	for i, q := range []string{"q", "z"} {
		e.SetQuery(q, uint64(i+1))
		if f := untilQuery(t, s, q); len(f.Rows) != 0 {
			t.Errorf("%q listed %q", q, titles(f))
		}
	}
}

func TestFavouritesLeadAnEmptyQueryInTheirOrder(t *testing.T) {
	s := &sink{}
	sc := NewShortcuts(config.LauncherSearchConfig{Favourites: []string{"links/Forum", "apps/Gone", "apps/Foot"}}, nil, nil)
	startLevel(t, s, shortcutRoot(sc), nil)
	until(t, s, "#"+SectionFavourites.Title(), "Forum", "Foot")
}

func TestNoFavouritesListNoHeading(t *testing.T) {
	s := &sink{}
	e := startLevel(t, s, shortcutRoot(NewShortcuts(config.LauncherSearchConfig{Favourites: []string{"apps/Gone"}}, nil, nil)), nil)
	e.SetQuery("fire", 1)
	until(t, s, "#"+SectionApps.Title(), "Firefox")
	e.SetQuery("", 2)
	if f := untilQuery(t, s, ""); len(f.Rows) != 0 {
		t.Errorf("no favourite loaded listed %q", titles(f))
	}
}

// frameWhere waits for a frame ok takes, and is it.
func frameWhere(t *testing.T, s *sink, ok func(Frame) bool) Frame {
	t.Helper()
	var got Frame
	waittest.Until(t, func() bool { got = s.last(); return ok(got) }, "the frame wanted")
	return got
}

// actionsOf types query, opens the actions panel of row, and is the
// actions it lists.
func actionsOf(t *testing.T, s *sink, e *Engine, query, row string) []string {
	t.Helper()
	e.SetQuery(query, 1)
	frameWhere(t, s, func(f Frame) bool { return f.Query == query && slices.Contains(titles(f), row) })
	e.ShowActions(row)
	return titles(frameWhere(t, s, func(f Frame) bool { return f.Depth == 1 }))
}

func equalWrites(a, b []config.Write) bool { return reflect.DeepEqual(a, b) }

func TestARowsActionsSetItsAliasAndFavourite(t *testing.T) {
	s := &sink{}
	cfg := &fakeConfig{search: config.LauncherSearchConfig{Aliases: []config.LauncherAlias{{Alias: "ff", Row: "apps/Firefox"}}, Favourites: []string{"apps/Foot", "apps/Files"}}}
	sc := NewShortcuts(cfg.search, cfg, nil)
	e := startLevel(t, s, shortcutRoot(sc), nil)
	got := actionsOf(t, s, e, "fire", "Firefox")
	want := []string{
		shelllocale.T("launcher-action-set-alias"), shelllocale.T("launcher-action-remove-alias", i18n.Str("alias", "ff")), shelllocale.T("launcher-action-add-favourite"),
	}
	if !slices.Equal(got, want) {
		t.Fatalf("actions %q, want %q", got, want)
	}
	e.Activate("0", 0)
	frameWhere(t, s, func(f Frame) bool { return f.Depth == 2 && f.Field == "ff" && f.CanSubmit })
	e.Submit("web")
	f := frameWhere(t, s, func(f Frame) bool { return f.Depth == 0 && f.Field == "web" })
	if titles(f)[1] != "Firefox" {
		t.Errorf("the new alias lists %q, want Firefox first", titles(f))
	}
	want2 := []config.Write{{Path: aliasesPath, Value: []any{map[string]any{"alias": "web", "row": "apps/Firefox"}}}}
	if got := cfg.saved(); !equalWrites(got, want2) {
		t.Errorf("saved %#v, want %#v", got, want2)
	}
}

func TestFavouritesMoveAndLeaveThroughTheActions(t *testing.T) {
	s := &sink{}
	cfg := &fakeConfig{search: config.LauncherSearchConfig{Favourites: []string{"apps/Foot", "apps/Files"}}}
	sc := NewShortcuts(cfg.search, cfg, nil)
	e := startLevel(t, s, shortcutRoot(sc), nil)
	got := actionsOf(t, s, e, "files", "Files")
	want := []string{shelllocale.T("launcher-action-set-alias"), shelllocale.T("launcher-action-remove-favourite"), shelllocale.T("launcher-action-favourite-up")}
	if !slices.Equal(got, want) {
		t.Fatalf("actions %q, want %q", got, want)
	}
	e.Activate("2", 0)
	frameWhere(t, s, func(f Frame) bool {
		return f.Depth == 0 && slices.Equal(titles(f), []string{"#" + SectionFavourites.Title(), "Files", "Foot"})
	})
	if got := cfg.saved(); !equalWrites(got, []config.Write{{Path: favouritesPath, Value: []any{"apps/Files", "apps/Foot"}}}) {
		t.Errorf("saved %#v", got)
	}
}

func TestAShortcutIsKeptBesideThoseTheConfigGotMeanwhile(t *testing.T) {
	foot := rowid.New(config.SearchApps, "Foot")
	alias := func(name, row string) config.LauncherAlias { return config.LauncherAlias{Alias: name, Row: row} }
	named := config.LauncherSearchConfig{Aliases: []config.LauncherAlias{alias("t", "apps/Foot")}, Favourites: []string{"apps/Files", "apps/Foot"}}
	meanwhile := config.LauncherSearchConfig{
		Aliases:    []config.LauncherAlias{alias("t", "apps/Foot"), alias("w", "apps/Web")},
		Favourites: []string{"apps/Files", "apps/Web", "apps/Foot"},
		Hotkeys:    []config.LauncherHotkey{{Row: "apps/Web", Title: "Web"}},
	}
	for name, tc := range map[string]struct {
		run  func(sc *Shortcuts) Outcome
		want config.Write
	}{
		"an alias removed":    {func(sc *Shortcuts) Outcome { return sc.actions(foot, "Foot")[1].Run(t.Context()) }, config.Write{Path: aliasesPath, Value: config.Encode([]config.LauncherAlias{alias("w", "apps/Web")})}},
		"a favourite removed": {func(sc *Shortcuts) Outcome { return sc.actions(foot, "Foot")[2].Run(t.Context()) }, config.Write{Path: favouritesPath, Value: []any{"apps/Files", "apps/Web"}}},
		"a favourite moved":   {func(sc *Shortcuts) Outcome { return sc.actions(foot, "Foot")[3].Run(t.Context()) }, config.Write{Path: favouritesPath, Value: []any{"apps/Files", "apps/Foot", "apps/Web"}}},
		"a hotkey set":        {func(sc *Shortcuts) Outcome { return sc.keepHotkey(t.Context(), foot, "Foot") }, config.Write{Path: config.LauncherHotkeysPath, Value: config.Encode(append(slices.Clone(meanwhile.Hotkeys), config.LauncherHotkey{Row: "apps/Foot", Title: "Foot"}))}},
	} {
		cfg := &fakeConfig{search: meanwhile}
		tc.run(NewShortcuts(named, cfg, nil))
		if got := cfg.saved(); !equalWrites(got, []config.Write{tc.want}) {
			t.Errorf("%s saved %#v, want %#v", name, got, tc.want)
		}
	}
}

func TestAFavouriteMovesOnlyWhereThereIsRoom(t *testing.T) {
	ids := []string{"a", "b", "c"}
	for _, tc := range []struct {
		id   rowid.ID
		by   int
		want []string
	}{
		{"b", -1, []string{"b", "a", "c"}},
		{"b", 1, []string{"a", "c", "b"}},
		{"a", -1, ids},
		{"c", 1, ids},
		{"gone", 1, ids},
	} {
		if got := moved(ids, tc.id, tc.by); !slices.Equal(got, tc.want) {
			t.Errorf("%s moved by %d: %v, want %v", tc.id, tc.by, got, tc.want)
		}
	}
	if got := with(ids, "b"); !slices.Equal(got, ids) {
		t.Errorf("a favourite added again: %v", got)
	}
}

func TestAShortcutTheConfigRefusesIsSaidAndKeptAsItWas(t *testing.T) {
	s := &sink{}
	cfg := &fakeConfig{err: errors.New("config: read-only")}
	sc := NewShortcuts(config.LauncherSearchConfig{}, cfg, nil)
	e := startLevel(t, s, shortcutRoot(sc), nil)
	actionsOf(t, s, e, "foot", "Foot")
	e.Activate("1", 0)
	want := modes.RanFailed(shelllocale.T("launcher-favourites-save"), cfg.err)
	waittest.Until(t, func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return slices.Contains(s.notices, want)
	}, "the refusal said")
	if len(sc.favourites) != 0 {
		t.Errorf("a refused save kept %v", sc.favourites)
	}
}

func TestWithoutAConfigRowsOfferNoShortcuts(t *testing.T) {
	if got := NewShortcuts(config.LauncherSearchConfig{}, nil, nil).actions(rowid.New(config.SearchApps, "Foot"), "Foot"); len(got) != 0 {
		t.Errorf("actions %d without a config to save to", len(got))
	}
}

func TestARowOfALevelWithoutScopesHasNoRowID(t *testing.T) {
	st := &levelState{level: &Level{Shortcuts: NewShortcuts(config.LauncherSearchConfig{}, nil, nil)}}
	if _, ok := st.rowID(Row{Entry: &Entry{ID: "x"}}); ok {
		t.Error("a row of no source has a row ID")
	}
	if _, _, ok := rowid.ID("apps").Split(); ok {
		t.Error("a row ID without an entry parted")
	}
}

// Answering a keystroke and an empty query at a root with aliases and
// favourites allocates nothing once warm, whether the query is an alias
// or not.
func TestShortcutsCostAKeystrokeNoAllocation(t *testing.T) {
	e, st := benchEngine(5000)
	prov := st.corpora[0].prov
	st.level.Scopes = []Scope{{Source: config.SearchFiles, Providers: []Provider{prov}}}
	first := st.corpora[0].entries[0].ID
	st.level.Shortcuts = NewShortcuts(config.LauncherSearchConfig{
		Aliases:    []config.LauncherAlias{{Alias: "rep", Row: string(rowid.New(config.SearchFiles, first))}},
		Favourites: []string{string(rowid.New(config.SearchFiles, st.corpora[0].entries[7].ID)), "files/gone"},
	}, nil, nil)
	rows := make([]Row, 0, 64)
	queries := []string{"r", "re", "rep", "repo", "", "rep"}
	warm := func() {
		st.corpora[0].scanned = false
		for _, q := range queries {
			st.query = q
			rows = e.compute(st, false, rows[:0])
		}
	}
	warm()
	if got := testbuild.AllocsPerRun(20, warm); got != 0 {
		t.Errorf("%v allocations per typed word, want none", got)
	}
	st.query = "rep"
	rows = e.compute(st, false, rows[:0])
	if len(rows) < 2 || rows[1].Entry == nil || rows[1].Entry.ID != first {
		t.Errorf("the alias did not lead the rows")
	}
}

func TestSetHotkeyKeepsTheRowAndOpensTheHotkeysOnce(t *testing.T) {
	s := &sink{}
	cfg := &fakeConfig{}
	opened := make(chan struct{}, 2)
	sc := NewShortcuts(config.LauncherSearchConfig{}, cfg, func() { opened <- struct{}{} })
	e := startLevel(t, s, shortcutRoot(sc), nil)
	got := actionsOf(t, s, e, "foot", "Foot")
	if last := got[len(got)-1]; last != shelllocale.T("launcher-action-set-hotkey") {
		t.Fatalf("actions %q end with %q, want Set Hotkey…", got, last)
	}
	e.Activate("2", 0)
	var then CloseThen
	waittest.Until(t, func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		if len(s.finished) != 1 {
			return false
		}
		then, _ = s.finished[0].(CloseThen)
		return then.Run != nil
	}, "the panel closed to open Settings")
	then.Run()
	waittest.For(t, opened, "Settings opened")
	want := []config.Write{{Path: config.LauncherHotkeysPath, Value: []any{map[string]any{"row": "apps/Foot", "title": "Foot"}}}}
	if got := cfg.saved(); !equalWrites(got, want) {
		t.Fatalf("saved %#v, want %#v", got, want)
	}
	if acts := sc.actions(rowid.New(config.SearchApps, "Foot"), "Foot"); acts[len(acts)-1].Title != shelllocale.T("launcher-action-change-hotkey") {
		t.Errorf("a row with a hotkey offers %q", acts[len(acts)-1].Title)
	}
	if o := sc.keepHotkey(t.Context(), rowid.New(config.SearchApps, "Foot"), "Foot"); o == nil {
		t.Fatal("Change Hotkey… did nothing")
	}
	if got := cfg.saved(); len(got) != 1 {
		t.Errorf("a row with a hotkey saved again: %#v", got)
	}
}

func TestAHotkeyTheConfigRefusesIsSaidAndOpensNothing(t *testing.T) {
	cfg := &fakeConfig{err: errors.New("config: read-only")}
	sc := NewShortcuts(config.LauncherSearchConfig{}, cfg, func() { t.Error("Settings opened for a refused hotkey") })
	o := sc.keepHotkey(t.Context(), rowid.New(config.SearchApps, "Foot"), "Foot")
	f, ok := o.(Failed)
	if !ok || f.Summary != modes.RanFailed(shelllocale.T("launcher-hotkeys-save"), cfg.err) {
		t.Errorf("a refused hotkey: %#v", o)
	}
	if len(sc.hotkeys) != 0 {
		t.Errorf("a refused save kept %v", sc.hotkeys)
	}
}

func TestWithoutSettingsNoRowOffersAHotkey(t *testing.T) {
	sc := NewShortcuts(config.LauncherSearchConfig{}, &fakeConfig{}, nil)
	for _, a := range sc.actions(rowid.New(config.SearchApps, "Foot"), "Foot") {
		if a.Title == shelllocale.T("launcher-action-set-hotkey") {
			t.Error("Set Hotkey… offered with no Settings to record it in")
		}
	}
}
