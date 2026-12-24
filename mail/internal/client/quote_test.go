package client

import (
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/mail/internal/client/locale"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

func TestASignatureIsSwappedWhereItStandsOrAdded(t *testing.T) {
	swap := func(text, old, sig string) string {
		return withSignature(richtext.FromPlain(text), old, sig).Text()
	}
	if got := swap("Hi\n\n-- \nOld\n\n> quote\n", "Old", "New\r\nLine"); got != "Hi\n\n-- \nNew\nLine\n\n> quote\n" {
		t.Errorf("swapped %q", got)
	}
	if got := swap("Hi\n", "Old", "New"); got != "Hi\n\n-- \nNew\n" {
		t.Errorf("added %q", got)
	}
	if got := swap("Hi\n\n-- \nOld\n", "Old", ""); got != "Hi\n" {
		t.Errorf("removed %q", got)
	}
	if got := swap("Hi\n", "", ""); got != "Hi\n" {
		t.Errorf("no signature %q", got)
	}
	bold := richtext.FromPlain("Hi\n\n-- \nOld\n").ToggleMarks(richtext.Pos{}, richtext.Pos{Offset: 2}, richtext.Bold)
	if got := withSignature(bold, "Old", "New"); got.Text() != "Hi\n\n-- \nNew\n" || got.MarksIn(richtext.Pos{}, richtext.Pos{Offset: 2}) != richtext.Bold {
		t.Errorf("swapping the signature of a formatted text leaves %q, formatted %v", got.Text(), got.Formatted())
	}
}

func TestTheWordsOfAnAnswerCarryNoIsolationMarks(t *testing.T) {
	seen := map[string]bool{}
	for _, lang := range i18n.Shipped() {
		l, err := i18n.Select(locale.Assets(), []i18n.LangID{lang})
		if err != nil {
			t.Fatal(err)
		}
		w := wordsOf(l, time.UTC)
		wrote := w.Wrote("4/3/2026", "Grace")
		if !strings.Contains(wrote, "4/3/2026") || !strings.Contains(wrote, "Grace") {
			t.Errorf("%v: %q names neither the date nor the sender", lang, wrote)
		}
		for _, text := range []string{wrote, w.Forwarded, w.Subject, w.Date, w.From, w.To, w.Cc} {
			if text == "" || strings.ContainsAny(text, "\u2066\u2067\u2068\u2069") {
				t.Errorf("%v: %+q, want words without isolation marks", lang, text)
			}
		}
		seen[wrote] = true
	}
	if len(seen) < 2 {
		t.Errorf("every language writes %v", seen)
	}
}
