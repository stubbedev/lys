package widgets

import (
	"reflect"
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
		if got := BlockAbout(w); !reflect.DeepEqual(got, w.About()) {
			t.Errorf("%s is told of as %+v, want %+v", w, got, w.About())
		}
	}
}

func TestEveryRowOfTheSlashListHasItsIcon(t *testing.T) {
	m := Metrics{Font: treetest.Font(t), Scale: 1}
	e := widget.NewBlockEditor(m.Face(styling.Body), 0)
	e.SetIcons(m.BlockIcon)
	for _, g := range e.SlashCommands("") {
		for _, it := range g.Items {
			if it.Icon == nil {
				t.Errorf("%q has no icon", it.Label)
			}
		}
	}
	if m.BlockIcon(widget.BlockWordAlignLeft) != nil {
		t.Error("a word without an icon has one")
	}
}
