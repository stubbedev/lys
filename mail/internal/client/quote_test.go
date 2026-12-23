package client

import (
	"testing"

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
