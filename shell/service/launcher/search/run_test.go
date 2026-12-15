package search

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/waittest"

	"github.com/stubbedev/lys/shell/service/launcher/rowid"
)

// countedProvider is a fakeProvider counting its loads.
type countedProvider struct {
	fakeProvider
	loads atomic.Int32
}

func (p *countedProvider) Load(ctx context.Context, publish func([]Entry)) {
	p.loads.Add(1)
	p.fakeProvider.Load(ctx, publish)
}

// liveProvider publishes its rows, then again until its context ends.
type liveProvider struct {
	fakeProvider
	ended chan struct{}
}

func (*liveProvider) Live() {}

func (p *liveProvider) Load(ctx context.Context, publish func([]Entry)) {
	defer close(p.ended)
	publish(p.entries)
	publish(append([]Entry{entry("Later")}, p.entries...))
	<-ctx.Done()
}

// runRoot is a root of apps, whose rows run, and links, which nothing
// asking for an app should load.
func runRoot(apps Provider, links *countedProvider) *Level {
	return &Level{
		Providers: []Provider{apps, links},
		Scopes: []Scope{
			{Source: config.SearchApps, Title: "Apps", Providers: []Provider{apps}},
			{Source: config.SearchLinks, Title: "Links", Providers: []Provider{links}},
		},
	}
}

func TestRunRowRunsTheDefaultActionAskingOnlyItsSource(t *testing.T) {
	var ran []string
	apps := &fakeProvider{spec: Spec{Section: SectionApps}, entries: []Entry{entry("Firefox"), entry("Foot")}, actions: []Action{
		{Title: "Open", Run: func(context.Context) Outcome { ran = append(ran, "open"); return Close{} }},
		{Title: "Other", Run: func(context.Context) Outcome { ran = append(ran, "other"); return Cancel{} }},
	}}
	links := &countedProvider{spec: Spec{Section: SectionLinks}, entries: []Entry{entry("Forum")}}
	o, err := RunRow(t.Context(), runRoot(apps, links), rowid.New(config.SearchApps, "Foot"))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := o.(Close); !ok || len(ran) != 1 || ran[0] != "open" {
		t.Errorf("ran %q, outcome %#v; want the default action alone", ran, o)
	}
	if n := links.loads.Load(); n != 0 {
		t.Errorf("running an app loaded the links %d times", n)
	}
}

func TestRunRowSaysWhyARowDoesNotRun(t *testing.T) {
	apps := &fakeProvider{spec: Spec{Section: SectionApps}, entries: []Entry{entry("Foot")}}
	links := &countedProvider{spec: Spec{Section: SectionLinks}, entries: []Entry{entry("Forum")}}
	root := runRoot(apps, links)
	for _, c := range []struct {
		id   rowid.ID
		want error
	}{
		{rowid.New(config.SearchApps, "Gone"), ErrRowGone},
		{rowid.New(config.SearchFiles, "/a"), ErrSourceOff},
		{rowid.New(config.SearchApps, "Foot"), ErrNothingToRun},
	} {
		o, err := RunRow(t.Context(), root, c.id)
		if !errors.Is(err, c.want) || o != nil {
			t.Errorf("RunRow(%s) = %#v, %v; want %v", c.id, o, err, c.want)
		}
	}
}

func TestFindRowReadsALiveSourcesFirstListAndStopsIt(t *testing.T) {
	live := &liveProvider{spec: Spec{Section: SectionTray}, entries: []Entry{entry("Mute")}, ended: make(chan struct{})}
	root := &Level{Providers: []Provider{live}, Scopes: []Scope{{Source: config.SearchTray, Providers: []Provider{live}}}}
	if _, err := FindRow(t.Context(), root, rowid.New(config.SearchTray, "Later")); !errors.Is(err, ErrRowGone) {
		t.Errorf("a row only a later list has: %v, want ErrRowGone", err)
	}
	waittest.For(t, live.ended, "the live source to stop")
	live.ended = make(chan struct{})
	row, err := FindRow(t.Context(), root, rowid.New(config.SearchTray, "Mute"))
	if err != nil || row.Entry.Title != "Mute" {
		t.Fatalf("FindRow = %v, %v", row.Entry, err)
	}
	waittest.For(t, live.ended, "the live source to stop once found")
}

func TestFindRowCancelledIsNoGoneRow(t *testing.T) {
	apps := &fakeProvider{spec: Spec{Section: SectionApps}, entries: []Entry{entry("Foot")}, gate: make(chan struct{})}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := FindRow(ctx, runRoot(apps, &countedProvider{}), rowid.New(config.SearchApps, "Foot"))
	if !errors.Is(err, context.Canceled) || errors.Is(err, ErrRowGone) {
		t.Errorf("a cancelled find: %v, want context.Canceled", err)
	}
}

func TestThenIsWhatTheEngineDoesOnceTheRootIsOut(t *testing.T) {
	s := &sink{}
	apps := &fakeProvider{spec: Spec{Section: SectionApps}, entries: []Entry{entry("Foot")}}
	level := &Level{Title: "Asked", Providers: []Provider{&fakeProvider{spec: Spec{Section: SectionNone}, entries: []Entry{entry("Answer")}}}}
	e := Start(EngineDeps{Spawn: func(run func()) { go run() }, Root: &Level{Providers: []Provider{apps}}, Then: Push{Level: level}, Sink: s, Deliver: func(fn func()) { fn() }})
	t.Cleanup(func() { stopped(t, e) })
	waittest.Until(t, func() bool { f := s.last(); return f.Depth == 1 && f.Title == "Asked" }, "the level the row pushed")
	e.Back()
	waittest.Until(t, func() bool { return s.last().Depth == 0 }, "the root under it")

	ended := &sink{}
	e2 := Start(EngineDeps{Spawn: func(run func()) { go run() }, Root: &Level{Providers: []Provider{apps}}, Then: Copy{Text: "x"}, Sink: ended, Deliver: func(fn func()) { fn() }})
	t.Cleanup(func() { stopped(t, e2) })
	waittest.Until(t, func() bool {
		ended.mu.Lock()
		defer ended.mu.Unlock()
		return len(ended.finished) == 1
	}, "the session ended")
}

func TestNoThenLeavesTheRoot(t *testing.T) {
	s := &sink{}
	e := startLevel(t, s, &Level{Providers: []Provider{&fakeProvider{spec: Spec{Section: SectionApps}, entries: []Entry{entry("Foot")}}}}, nil)
	e.SetQuery("foot", 1)
	f := untilQuery(t, s, "foot")
	if f.Depth != 0 {
		t.Errorf("an engine without Then left the root: depth %d", f.Depth)
	}
}
