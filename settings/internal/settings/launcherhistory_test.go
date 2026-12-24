package settings

import (
	"context"
	"errors"
	"testing"

	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/shell/service/launcherbus"
	"github.com/stubbedev/lys/ui/app"
)

func clearHistoryControl(t *testing.T, k *kit) *clearHistory {
	t.Helper()
	p := buildPage(k, launcherPage(nil))
	return treetest.First[*clearHistory](t, p)
}

func TestClearingTheLauncherHistoryAsksThenAsksLysShell(t *testing.T) {
	k := testKit(t, "")
	cleared := 0
	k.clearHistory = func() error {
		cleared++
		return nil
	}
	pickers := &fakePickers{}
	k.pickers = pickers
	c := clearHistoryControl(t, k)
	c.button.OnClick()
	if len(pickers.dialogs) != 1 || cleared != 0 {
		t.Fatalf("clear opened %d dialogs and cleared %d times before an answer", len(pickers.dialogs), cleared)
	}
	ask := pickers.dialogs[0]
	if ask.Title != locale.T().Get(clearHistoryKey+"-title") || !ask.Modal || ask.CancelResponse != app.ResponseCancel {
		t.Fatalf("dialog %q modal %v cancel %q", ask.Title, ask.Modal, ask.CancelResponse)
	}
	ask.OnResponse(app.ResponseCancel)
	if cleared != 0 || c.outcome.Visible() {
		t.Fatalf("cancelling cleared %d times", cleared)
	}
	ask.OnResponse(responseConfirm)
	if cleared != 1 {
		t.Fatalf("confirming cleared %d times, want once", cleared)
	}
	if !c.outcome.Visible() || c.outcome.kind == stateError || c.outcome.Text() != locale.T().Get(clearHistoryKey+"-done") {
		t.Errorf("a cleared history shows %q (visible %v)", c.outcome.Text(), c.outcome.Visible())
	}
}

func TestAFailedClearSaysWhy(t *testing.T) {
	k := testKit(t, "")
	k.clearHistory = func() error { return errors.New("lys-shell is not running") }
	pickers := &fakePickers{}
	k.pickers = pickers
	c := clearHistoryControl(t, k)
	c.button.OnClick()
	pickers.dialogs[0].OnResponse(responseConfirm)
	if !failedWith(c.outcome, locale.T().Get(clearHistoryKey+"-failed"), "lys-shell is not running") {
		t.Errorf("a failed clear shows %q over %q (visible %v)", c.outcome.Text(), c.outcome.detail.Text(), c.outcome.Visible())
	}
	if !c.button.Enabled() {
		t.Error("after a failed clear the button stays disabled")
	}
}

func TestWithoutAWindowToAskInNothingIsCleared(t *testing.T) {
	k := testKit(t, "")
	cleared := 0
	k.clearHistory = func() error {
		cleared++
		return nil
	}
	k.pickers = nil
	c := clearHistoryControl(t, k)
	c.button.OnClick()
	if cleared != 0 || !failedWith(c.outcome, locale.T().Get(clearHistoryKey+"-failed"), "no window to ask in") {
		t.Errorf("without a window clear cleared %d times and shows %q over %q", cleared, c.outcome.Text(), c.outcome.detail.Text())
	}
}

type fakeHistory struct {
	launcherbus.Launcher
	cleared chan struct{}
}

func (h fakeHistory) ClearHistory(context.Context) error {
	h.cleared <- struct{}{}
	return nil
}

func TestTheShellClearsTheHistoryOverTheBus(t *testing.T) {
	bus := dbustest.Start(t)
	dial := func() (*dbus.Conn, error) { return bus.Conn(t), nil }
	if err := clearHistoryOver(dial); !errors.Is(err, dbusx.ErrNotRunning) {
		t.Errorf("without lys-shell clearing says %v", err)
	}
	history := fakeHistory{cleared: make(chan struct{}, 1)}
	shellbustest.Serve(t, bus.Conn(t), func(conn *dbus.Conn) (func(), error) { return launcherbus.Export(conn, history) })
	if err := clearHistoryOver(dial); err != nil {
		t.Fatal(err)
	}
	waittest.For(t, history.cleared, "the launcher to forget")
}
