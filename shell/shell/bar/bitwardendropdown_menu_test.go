package bar

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/ui/menutest"
	"github.com/stubbedev/lys/ui/widget"
)

func TestBitwardenItemContextMenuCopiesItsFields(t *testing.T) {
	v := unlockedVault()
	view, copies := bitwardenTestView(t, v, config.Defaults())
	mail := v.entries[0].item
	var items []widget.MenuItem
	doOnLoopOf(view.ctx, func() {
		row := treetest.All[*widget.Item](view.list)[0]
		items = menutest.RightClick(t, view.list, row, widget.Size{W: 382, H: 300})
	})
	want := make([]string, len(mail.Fields))
	for i, f := range mail.Fields {
		want[i] = shelllocale.T("dropdown-bitwarden-copy-field", i18n.Str("field", bwFieldName(f)))
	}
	if got := menutest.Labels(items); !slices.Equal(got, want) {
		t.Fatalf("Mail's menu = %q, want %q", got, want)
	}
	doOnLoopOf(view.ctx, func() { menutest.Choose(t, items, want[len(want)-1]) })
	waitIdle(t, view)
	if len(*copies) != 1 {
		t.Errorf("choosing a copy entry made %d copies, want 1", len(*copies))
	}
}
