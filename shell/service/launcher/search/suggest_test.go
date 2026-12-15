package search

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/waittest"
)

// suggesting offers fixed rows and suggests those named in suggest.
type suggesting struct {
	fakeProvider
	suggest []string
}

func (p *suggesting) Suggests(e *Entry) bool { return slices.Contains(p.suggest, e.ID) }

func TestAnEmptyQuerySuggestsASuggestersRowsAboveWhatGetsUsed(t *testing.T) {
	now := time.Unix(1_800_000_000, 0).UTC()
	freq := tempFrecency(t, func() time.Time { return now })
	for _, used := range []string{"Zed", "Standup"} {
		if err := freq.Record(used, ""); err != nil {
			t.Fatal(err)
		}
	}
	s := &sink{}
	start(t, s, freq,
		&fakeProvider{spec: Spec{Section: SectionApps}, entries: []Entry{entry("Abc"), entry("Zed")}},
		&suggesting{spec: Spec{Section: SectionCalendar, MinQuery: 2}, entries: []Entry{entry("Standup"), entry("Review")}, suggest: []string{"Standup"}},
	)
	until(t, s, "#"+SectionCalendar.Title(), "Standup", "#"+SectionRecent.Title(), "Zed")
}

func TestASuggesterSuggestingNothingLeavesTheEmptyQueryAsItWas(t *testing.T) {
	s := &sink{}
	p := &suggesting{spec: Spec{Section: SectionCalendar}, entries: []Entry{entry("Review")}, published: make(chan struct{})}
	e := start(t, s, nil, p)
	<-p.published
	e.SetQuery("", 1)
	waittest.Until(t, func() bool { return s.last().QuerySeq == 1 }, "a frame")
	if rows := s.last().Rows; len(rows) != 0 {
		t.Errorf("rows %v", titles(s.last()))
	}
}

func TestASuggestionIsOnlyAtTheRootsEmptyQuery(t *testing.T) {
	s := &sink{}
	p := &suggesting{spec: Spec{Section: SectionCalendar}, entries: []Entry{entry("Standup"), entry("Review")}, suggest: []string{"Standup"}}
	e := start(t, s, nil, p)
	until(t, s, "#"+SectionCalendar.Title(), "Standup")
	e.SetQuery("rev", 1)
	until(t, s, "#"+SectionCalendar.Title(), "Review")
}

// selective is a Querier asking only queries starting with "ask",
// counting what it was asked.
type selective struct {
	mu    sync.Mutex
	asked []string
}

func (*selective) Spec() Spec             { return Spec{Section: SectionAnswer, MinQuery: 3} }
func (*selective) Actions(Entry) []Action { return nil }
func (*selective) Asks(query string) bool { return len(query) >= 3 && query[:3] == "ask" }
func (q *selective) questions() []string {
	q.mu.Lock()
	defer q.mu.Unlock()
	return slices.Clone(q.asked)
}

func (q *selective) Query(_ context.Context, query string, publish func([]Entry)) {
	q.mu.Lock()
	q.asked = append(q.asked, query)
	q.mu.Unlock()
	publish([]Entry{entry("answer to " + query)})
}

func TestASelectiveQuerierIsAskedOnlyWhatItAsks(t *testing.T) {
	s := &sink{}
	q := &selective{}
	e := start(t, s, nil, q)
	e.SetQuery("tell me", 1)
	waittest.Until(t, func() bool { return s.last().QuerySeq == 1 }, "a frame")
	if asked := q.questions(); len(asked) != 0 {
		t.Fatalf("asked %q", asked)
	}
	e.SetQuery("ask me", 2)
	until(t, s, "#"+SectionAnswer.Title(), "answer to ask me")
	e.SetQuery("tell me", 3)
	waittest.Until(t, func() bool { return s.last().QuerySeq == 3 && len(s.last().Rows) == 0 }, "the answer forgotten")
	if asked := q.questions(); !slices.Equal(asked, []string{"ask me"}) {
		t.Errorf("asked %q", asked)
	}
}

func TestASuggestersRowsShowThoseUsedMostFirstUpToItsSectionsCap(t *testing.T) {
	now := time.Unix(1_800_000_000, 0).UTC()
	freq := tempFrecency(t, func() time.Time { return now })
	for _, used := range []string{"Mute", "Mute", "Reload"} {
		if err := freq.Record(used, ""); err != nil {
			t.Fatal(err)
		}
	}
	var entries []Entry
	var ids []string
	for _, title := range []string{"New Window", "Reload", "Mute", "Close", "Float", "Fullscreen", "Minimize", "Quit"} {
		entries = append(entries, entry(title))
		ids = append(ids, title)
	}
	s := &sink{}
	start(t, s, freq, &suggesting{spec: Spec{Section: SectionFocusedApp, MinQuery: 2}, entries: entries, suggest: ids})
	until(t, s, "#"+SectionFocusedApp.Title(), "Mute", "Reload", "New Window", "Close", "Float", "Fullscreen")
}

// anyAsker answers whatever it is asked but the empty query.
type anyAsker struct{ selective }

func (*anyAsker) Spec() Spec       { return Spec{Section: SectionNone} }
func (*anyAsker) Asks(string) bool { return true }

// emptyAsker answers whatever it is asked, the empty query too.
type emptyAsker struct{ anyAsker }

func (*emptyAsker) AsksEmpty() {}

func TestAnEmptyQuerierIsAskedTheEmptyQueryAsItsLevelOpensAndWhenEmptiedAgain(t *testing.T) {
	s := &sink{}
	q := &emptyAsker{}
	e := startLevel(t, s, &Level{Title: "list", Providers: []Provider{q}}, nil)
	until(t, s, "answer to ")
	e.SetQuery("a", 1)
	until(t, s, "answer to a")
	e.SetQuery("", 2)
	until(t, s, "answer to ")
	if asked := q.questions(); !slices.Equal(asked, []string{"", "a", ""}) {
		t.Errorf("asked %q, want the empty query at the open and once emptied", asked)
	}
	plain := &anyAsker{}
	s2 := &sink{}
	startLevel(t, s2, &Level{Title: "list", Providers: []Provider{plain}}, nil)
	waittest.Until(t, func() bool { return s2.last().Title == "list" }, "the level")
	if asked := plain.questions(); len(asked) != 0 {
		t.Errorf("a Querier that asks no empty query was asked %q", asked)
	}
}
