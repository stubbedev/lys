package widget

import (
	"testing"

	"github.com/stubbedev/lys/ui/internal/style"
)

func TestAnEntryWrapperIsEmptyExactlyWhenItsEntryIs(t *testing.T) {
	face := entryFace(t)
	for _, w := range []interface {
		Widget
		SetText(string)
	}{
		NewEntry(TextFace{Font: face, Px: 14}, Current().Text),
		NewSearchEntry(TextFace{Font: face, Px: 14}, "find"),
		NewSpinButton(TextFace{Font: face, Px: 14}, Current().Text, 0, 10, 1, 0),
	} {
		hasText := func() bool {
			var tg style.Target
			nodeOf(w).fillTarget(&tg, w)
			return tg.HasText
		}
		w.SetText("")
		if hasText() {
			t.Errorf("%T without text holds text content, so :empty misses it", w)
		}
		w.SetText("7")
		if !hasText() {
			t.Errorf("%T showing text has no text content, so :empty matches it", w)
		}
	}
}
