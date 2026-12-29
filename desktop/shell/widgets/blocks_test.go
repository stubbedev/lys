package widgets

import (
	"testing"

	"github.com/stubbedev/lys/ui/widget"
)

func TestEveryWordOfTheBlockEditorIsTranslated(t *testing.T) {
	for _, w := range widget.BlockWords() {
		if got := BlockWord(w); got != w.String() {
			t.Errorf("%d reads %q, want %q", w, got, w)
		}
	}
}
