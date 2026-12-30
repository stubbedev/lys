package bar

import (
	"context"
	"slices"
	"testing"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/osdview"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/ui/widget"
)

func TestAnUndoThatCameTooLateSaysSo(t *testing.T) {
	cfg := config.DefaultsOsd()
	cfg.Enabled = false
	shown := make(chan osdview.Event, 1)
	offer := undoOffer(newTestContext(t, config.Defaults()), func(ev osdview.Event) { shown <- ev })
	offer("“Bread” deleted", func(context.Context) error { return calendarapi.ErrNoUndo })
	ev := waittest.For(t, shown, "the offer")
	if !ev.Undoes() || !ev.Wanted(cfg) {
		t.Fatal("the change is not offered to be undone")
	}
	view := osdview.New(treetest.Font(t), 1)
	view.Apply(ev, cfg)
	treetest.WithClass(view.Root(), "osd-undo")[0].(*widget.Button).OnClick()
	ev = waittest.For(t, shown, "why it failed")
	view.Apply(ev, cfg)
	if got, want := treetest.Labels(view.Root()), shelllocale.T("undo-late"); ev.Undoes() || !ev.Wanted(cfg) || !slices.Contains(got, want) {
		t.Errorf("it says %q, want %q", got, want)
	}
}
