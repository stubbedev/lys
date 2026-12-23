package search

import (
	"context"
	"crypto/rand"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/waittest"
)

func listed(rows []Row) []string {
	var out []string
	for _, r := range rows {
		if r.Entry == nil {
			out = append(out, "#"+r.Header)
			continue
		}
		out = append(out, r.Entry.Title)
	}
	return out
}

func TestOnceListsWhatEveryKindOfProviderAnswers(t *testing.T) {
	apps := &fakeProvider{spec: Spec{Section: SectionApps}, entries: []Entry{entry("ask Firefox"), entry("Foot")}}
	tray := &liveProvider{spec: Spec{Section: SectionTray}, entries: []Entry{entry("ask Mute")}, ended: make(chan struct{})}
	asked := &selective{}
	kept := NewSources(nil, time.Now)
	links := kept.keep("links", wholeSource(&fakeProvider{spec: Spec{Section: SectionLinks}, entries: []Entry{entry("ask Forum")}}), keepSpec{})
	root := func() *Level { return &Level{Providers: []Provider{apps, tray, asked, links}} }
	want := []string{
		"#" + SectionAnswer.Title(), "answer to ask", "#" + SectionApps.Title(), "ask Firefox",
		"#" + SectionTray.Title(), "ask Mute", "#" + SectionLinks.Title(), "ask Forum",
	}
	for _, rows := range []string{"loaded", "kept"} {
		tray.ended = make(chan struct{})
		if got := listed(Once(t.Context(), root(), nil, "ask")); !slices.Equal(got, want) {
			t.Errorf("%s: listed %q, want %q", rows, got, want)
		}
		waittest.For(t, tray.ended, "the live provider to stop")
	}
	tray.ended = make(chan struct{})
	if got := listed(Once(t.Context(), root(), nil, "foo")); !slices.Equal(got, []string{"#" + SectionApps.Title(), "Foot"}) {
		t.Errorf("a query the querier does not ask listed %q", got)
	}
	if got := asked.questions(); !slices.Equal(got, []string{"ask", "ask"}) {
		t.Errorf("the querier was asked %q", got)
	}
}

func TestOnceRanksByWhatWasLearned(t *testing.T) {
	learned := tempFrecency(t, time.Now)
	if err := learned.Record("Foot", "fo"); err != nil {
		t.Fatal(err)
	}
	apps := &fakeProvider{spec: Spec{Section: SectionApps}, entries: []Entry{entry("Food"), entry("Foot")}}
	got := listed(Once(t.Context(), &Level{Providers: []Provider{apps}}, learned, "foo"))
	if len(got) != 3 || got[1] != "Foot" {
		t.Errorf("listed %q, want the app used first", got)
	}
}

// deafProvider goes on after its context ended.
type deafProvider struct {
	fakeProvider
	until chan struct{}
}

func (p *deafProvider) Load(context.Context, func([]Entry)) { <-p.until }

func TestOnceTakesWhatThereIsWhenItsTimeIsUp(t *testing.T) {
	apps := &fakeProvider{spec: Spec{Section: SectionApps}, entries: []Entry{entry("Foot")}, published: make(chan struct{})}
	deaf := &deafProvider{spec: Spec{Section: SectionLinks}, until: make(chan struct{})}
	t.Cleanup(func() { close(deaf.until) })
	ctx, cancel := context.WithCancel(t.Context())
	go func() {
		<-apps.published
		cancel()
	}()
	if got := listed(Once(ctx, &Level{Providers: []Provider{deaf, apps}}, nil, "foot")); !slices.Contains(got, "Foot") {
		t.Errorf("listed %q, want what was there in time", got)
	}
}

func TestOnceNarrowedLoadsOnlyTheScope(t *testing.T) {
	apps := &countedProvider{spec: Spec{Section: SectionApps}, entries: []Entry{entry("Foot")}}
	links := &countedProvider{spec: Spec{Section: SectionLinks}, entries: []Entry{entry("Forum")}}
	got := listed(Once(t.Context(), runRoot(apps, links), nil, "/"+string(config.SearchLinks)+" fo"))
	if !slices.Equal(got, []string{"Forum"}) || apps.loads.Load() != 0 || links.loads.Load() != 1 {
		t.Errorf("listed %q, loading apps %d and links %d times", got, apps.loads.Load(), links.loads.Load())
	}
}

func TestOnceLeavesOutWhatOnlyTheUserIsToSee(t *testing.T) {
	history := newFakeHistory(t, [2]string{mediatype.Text, "https://secret.example/"})
	newest := NewestClipboardText(history)
	for _, c := range []struct {
		name, query string
		provider    Provider
	}{
		{"a generated password", "password ", NewGenerators(rand.Reader)},
		{"the clipboard's text, transformed", "upper ", NewTextTransforms(newest)},
		{"the clipboard history", "secret", NewClipboard(history, false)},
		{"the clipboard's action", "secret", NewClipboardActions(ClipboardActionsDeps{Newest: newest})},
	} {
		s := &sink{}
		e := start(t, s, nil, c.provider)
		e.SetQuery(c.query, 1)
		waittest.Until(t, func() bool { f := s.last(); return f.QuerySeq == 1 && len(f.Rows) > 0 }, "the panel to list "+c.name)
		if got := listed(Once(t.Context(), &Level{Providers: []Provider{c.provider}}, nil, c.query)); len(got) != 0 {
			t.Errorf("%s is told: %q", c.name, got)
		}
	}
}
