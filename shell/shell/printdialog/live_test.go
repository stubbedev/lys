package printdialog

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/shell/internal/ipp"
	"github.com/stubbedev/lys/shell/internal/ipp/ipptest"
	"github.com/stubbedev/lys/shell/service/printipc"
	"github.com/stubbedev/lys/ui/widget"
)

// idlePrinter is an idle, accepting queue's attributes.
func idlePrinter(extra ...ipp.Attr) []ipp.Attr {
	return append([]ipp.Attr{
		ipp.Enum("printer-state", ipp.StateIdle),
		{Name: "printer-is-accepting-jobs", Values: []ipp.Value{{Tag: ipp.TagBoolean, Int: 1}}},
		ipp.String(ipp.TagKeyword, "media-supported", "iso_a4_210x297mm", "iso_a5_148x210mm"),
	}, extra...)
}

// overIPP points the harness's dialog at a fake scheduler on loopback,
// reading printer state again every refresh of the harness's clock.
func overIPP(t *testing.T, hs *harness, refresh time.Duration) *ipptest.Server {
	t.Helper()
	srv := ipptest.Start(t)
	hs.h.d.CUPS = srv.Client()
	hs.h.d.RefreshEvery = refresh
	return srv
}

// The dialog maps before the scheduler answers, listing Print to File
// under a "looking" row, and fills the list when the answer comes.
func TestTheDialogShowsBeforeTheScheduler(t *testing.T) {
	hs := newHarness(t)
	srv := overIPP(t, hs, time.Hour)
	srv.SetPrinter("office", idlePrinter()...)
	srv.Hold()
	go hs.h.Prepare(testCaller, printipc.PrepareRequest{Title: "Doc"})
	c := waittest.For(t, hs.opened, "the dialog to show before the scheduler answers")
	if replies := srv.Replies(); replies != 0 {
		t.Fatalf("the dialog mapped after %d replies, want before any", replies)
	}
	var labels []string
	hs.do(func() { labels = treetest.Labels(c.Root) })
	if !slices.Contains(labels, shelllocale.T("print-looking")) || !slices.Contains(labels, shelllocale.T("print-to-file")) || slices.Contains(labels, "office") {
		t.Errorf("before the answer the list reads %q", labels)
	}
	srv.Release()
	hs.until(t, "the list to fill", func() bool {
		labels = treetest.Labels(c.Root)
		return slices.Contains(labels, "office")
	})
	if slices.Contains(labels, shelllocale.T("print-looking")) {
		t.Error("the looking row stayed after the answer")
	}
	hs.do(func() { treetest.Button(t, c.Root, shelllocale.T("print-cancel")).OnClick() })
}

// The scheduler's default is selected, the user's lpoptions default
// over it, and the app's printer over both.
func TestTheDefaultPrinterIsSelected(t *testing.T) {
	selected := func(hs *harness, r printipc.PrepareRequest) string {
		t.Helper()
		got, c := hs.prepareWith(t, testCaller, r)
		var name string
		hs.do(func() {
			q, _ := hs.h.sheet.selected()
			name = q.name
			treetest.Button(t, c.Root, shelllocale.T("print-cancel")).OnClick()
		})
		<-got
		return name
	}
	hs := newHarness(t)
	hs.printers = []ipp.Printer{{Name: "first"}, {Name: "second"}, {Name: "third"}}
	if got := selected(hs, printipc.PrepareRequest{}); got != "first" {
		t.Errorf("without a default %s is selected, want the first", got)
	}
	hs.def = "second"
	if got := selected(hs, printipc.PrepareRequest{}); got != "second" {
		t.Errorf("CUPS' default second: %s is selected", got)
	}
	lp := filepath.Join(t.TempDir(), "lpoptions")
	if err := os.WriteFile(lp, []byte("Dest second sides=one-sided\nDefault third/draft media=A4\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	hs.h.d.LPOptions = lp
	if got := selected(hs, printipc.PrepareRequest{}); got != "third" {
		t.Errorf("lpoptions' Default third: %s is selected", got)
	}
	if got := selected(hs, printipc.PrepareRequest{Settings: []printipc.Setting{{Key: "printer", Value: "first"}}}); got != "first" {
		t.Errorf("the app's printer first: %s is selected", got)
	}
	if got := selected(hs, printipc.PrepareRequest{Settings: []printipc.Setting{{Key: "printer", Value: "gone"}}}); got != "third" {
		t.Errorf("an app printer not listed: %s is selected, want the user's default", got)
	}
}

// The selected printer's state follows the scheduler while the dialog
// is open, in its row and without touching the form; closing the
// dialog disarms the next read, so it asks nothing more however long
// the clock runs.
func TestPrinterStateIsLive(t *testing.T) {
	const refresh = time.Minute
	hs := newHarness(t)
	srv := overIPP(t, hs, refresh)
	srv.SetPrinter("office", idlePrinter(ipp.String(ipp.TagText, "printer-location", "Hall"))...)
	got, c := hs.prepare(t)
	dropdowns := treetest.All[*widget.Dropdown](c.Root)
	copies := treetest.All[*widget.SpinButton](c.Root)[0]
	var detail *widget.Label
	hs.do(func() {
		copies.SetValue(3)
		dropdowns[dropPaper].SetSelected(1)
		detail = hs.h.sheet.details[hs.h.sheet.queues[0].id()]
	})
	srv.SetPrinter("office", ipp.Enum("printer-state", ipp.StateStopped),
		ipp.String(ipp.TagText, "printer-location", "Hall"),
		ipp.String(ipp.TagKeyword, "printer-state-reasons", "media-empty-error"),
		ipp.String(ipp.TagKeyword, "media-supported", "iso_a4_210x297mm", "iso_a5_148x210mm"))
	hs.clock.Advance(refresh)
	hs.until(t, "the row to read the refreshed state", func() bool {
		return detail.Text() == i18n.Detail("Hall", shelllocale.T("print-state-paused"), shelllocale.T("print-reason-media-empty"))
	})
	hs.do(func() {
		if copies.Value() != 3 || dropdowns[dropPaper].Selection() != "A5" || hs.h.sheet.details[hs.h.sheet.queues[0].id()] != detail {
			t.Errorf("the refresh rebuilt the form: %v copies on %q", copies.Value(), dropdowns[dropPaper].Selection())
		}
	})
	hs.do(func() { treetest.Button(t, c.Root, shelllocale.T("print-cancel")).OnClick() })
	<-got
	if n := hs.clock.Armed(); n != 0 {
		t.Errorf("the closed dialog left %d reads armed", n)
	}
	asked := len(srv.Ops())
	hs.clock.Advance(10 * refresh)
	if after := srv.Ops()[asked:]; len(after) != 0 {
		t.Errorf("the closed dialog asked %v", after)
	}
	for _, op := range srv.Ops() {
		if !slices.Contains([]uint16{ipp.OpCUPSGetPrinters, ipp.OpCUPSGetDefault, ipp.OpGetPrinterAttributes}, op) {
			t.Errorf("the dialog asked %#04x", op)
		}
	}
	if !strings.Contains(printerDetail(ipp.Printer{State: ipp.StateIdle, Accepting: true, Markers: []ipp.Marker{{Name: "Cyan", Level: 4}}}), shelllocale.T("print-supplies-low", i18n.Str("supplies", shelllocale.T("print-supply-level", i18n.Str("name", "Cyan"), i18n.Int("percent", 4))))) {
		t.Error("a low supply is not named")
	}
}
