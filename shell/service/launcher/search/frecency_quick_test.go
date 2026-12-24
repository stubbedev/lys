package search

import (
	"maps"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
)

func TestAQuickKeyIsTheShortestStartNoOtherRowWasPickedFor(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	f := tempFrecency(t, func() time.Time { return now })
	for _, use := range [][2]string{
		{"firefox", "fire"}, {"firefox", "ff"}, {"files", "fil"}, {"foot", "foot"}, {"äpfel", "äp"}, {"apple", "ap"},
	} {
		if err := f.Record(use[0], use[1]); err != nil {
			t.Fatal(err)
		}
	}
	want := map[string]string{"firefox": "ff", "files": "fil", "foot": "fo", "äpfel": "ä", "apple": "a"}
	if got := f.QuickKeys(); !maps.Equal(got, want) {
		t.Errorf("quick keys %v, want %v", got, want)
	}
}

func TestARowWhoseEveryQueryOthersShareHasNoQuickKey(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	f := tempFrecency(t, func() time.Time { return now })
	for _, use := range [][2]string{{"firefox", "f"}, {"files", "fi"}, {"files", "f"}, {"never", ""}} {
		if err := f.Record(use[0], use[1]); err != nil {
			t.Fatal(err)
		}
	}
	got := f.QuickKeys()
	if _, ok := got["firefox"]; ok {
		t.Errorf("firefox, picked only for what files was too, has the quick key %q", got["firefox"])
	}
	if _, ok := got["never"]; ok {
		t.Error("a row picked with nothing typed has a quick key")
	}
	if got["files"] != "fi" {
		t.Errorf("files' quick key %q, want fi", got["files"])
	}
}

func TestRowsCarryTheirQuickKeyAndAnswersNone(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	freq := tempFrecency(t, func() time.Time { return now })
	if err := freq.Record("Firefox", "fx"); err != nil {
		t.Fatal(err)
	}
	s := &sink{}
	e := start(t, s, freq, &fakeProvider{spec: Spec{Section: SectionApps}, entries: []Entry{entry("Firefox"), entry("Foot")}})
	e.SetQuery("f", 1)
	f := frameWhere(t, s, func(f Frame) bool { return f.Query == "f" && len(f.Rows) > 2 })
	quick := map[string]string{}
	for _, r := range f.Rows {
		if r.Entry != nil {
			quick[r.Entry.Title] = r.QuickHint()
		}
	}
	if quick["Firefox"] != shelllocale.T("launcher-quick-key", i18n.Str("keys", "f")) || quick["Foot"] != "" {
		t.Errorf("quick keys %v, want Firefox's alone", quick)
	}
}
