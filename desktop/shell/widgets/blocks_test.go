package widgets

import (
	"testing"

	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/ui/widget"
)

func TestEveryWordOfTheBlockEditorIsTranslated(t *testing.T) {
	for _, w := range widget.BlockWords() {
		if got := BlockWord(w); got != w.String() {
			t.Errorf("%d reads %q, want %q", w, got, w)
		}
	}
}

func TestEveryRowOfTheSlashListHasItsIcon(t *testing.T) {
	m := Metrics{Font: treetest.Font(t), Scale: 1}
	e := widget.NewBlockEditor(m.Face(styling.Body), 0)
	e.SetIcons(func(w widget.BlockWord) widget.Widget {
		if blockIcons[w] == "" {
			t.Errorf("%q has no icon", w)
		}
		return m.BlockIcon(w)
	})
	if groups := e.SlashCommands(""); len(groups) != 1 || len(groups[0].Items) != len(blockIcons) {
		t.Errorf("%d icons for the rows of %v", len(blockIcons), groups)
	}
}
