package main

import (
	"reflect"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	"github.com/stubbedev/lys/shell/service/widgetipc"
)

// fakeDesktop has the widget gpu and the preset vol, and keeps what it was
// last asked for.
type fakeDesktop struct {
	output dbustest.Var[string]
	toast  dbustest.Var[widgetipc.Toast]
}

func (d *fakeDesktop) Update(id, output string) error {
	if id != "gpu" {
		return dbusx.ErrNotFound.Errorf("no custom widget is called %q", id)
	}
	d.output.Store(output)
	return nil
}

func (d *fakeDesktop) ShowToast(toast widgetipc.Toast) error {
	if toast.Preset != "" && toast.Preset != "vol" {
		return dbusx.ErrNotFound.Errorf("no toast preset is called %q", toast.Preset)
	}
	d.toast.Store(toast)
	return nil
}

func serveDesktop(t *testing.T) *fakeDesktop {
	t.Helper()
	dbustest.Session(t)
	desktop := &fakeDesktop{}
	shellbustest.Serve(t, dbustest.SessionConn(t), widgetipc.NewDaemon(desktop, widgetipc.Configured{Widgets: []string{"gpu"}}).Export)
	return desktop
}

func TestWidgetUpdateReachesTheShell(t *testing.T) {
	desktop := serveDesktop(t)
	runSteps(t, []step{
		{[]string{"widget", "update", "gpu", `{"text":"42"}`}, ""},
		{[]string{"widget", "update", "cpu", "42"}, "Error: Failed to update the widget: no custom widget is called \"cpu\"\n"},
	})
	if got := desktop.output.Load(); got != `{"text":"42"}` {
		t.Errorf("the widget got %q", got)
	}
}

func TestWidgetCommandsWithoutAShellFail(t *testing.T) {
	dbustest.Session(t)
	runSteps(t, []step{
		{[]string{"widget", "update", "gpu", "42"}, "Error: Shell service not running. Start lys-shell shell first.\n"},
		{[]string{"toast", "x"}, "Error: Shell service not running. Start lys-shell shell first.\n"},
	})
}

func TestToastReachesTheShell(t *testing.T) {
	desktop := serveDesktop(t)
	fifty := 50.0
	for _, c := range []struct {
		args []string
		want widgetipc.Toast
	}{
		{[]string{"toast", "Saved"}, widgetipc.Toast{Label: "Saved"}},
		{[]string{"toast", "--preset", "vol", "--percentage", "50"}, widgetipc.Toast{Preset: "vol", Percentage: &fifty}},
		{[]string{"toast", "", "--icon", "x", "--class", "c", "--duration", "900"}, widgetipc.Toast{Icon: "x", Class: "c", DurationMS: 900}},
	} {
		runSteps(t, []step{{c.args, ""}})
		if got := desktop.toast.Load(); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q showed %+v, want %+v", c.args, got, c.want)
		}
	}
	runSteps(t, []step{
		{[]string{"toast", "--icon", "x"}, "Error: a toast needs a label or --preset\n"},
		{[]string{"toast", "--preset", "nope"}, "Error: Failed to show the toast: no toast preset is called \"nope\"\n"},
	})
}
