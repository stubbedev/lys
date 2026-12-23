package widget

import (
	"reflect"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	"github.com/stubbedev/lys/shell/service/widgetipc"
)

// desktop is a shell with the widget weather and the preset saved.
type desktop struct {
	updates dbustest.Var[[]updated]
	toasts  dbustest.Var[[]widgetipc.Toast]
}

func (d *desktop) Update(id, text string) error {
	if id != "weather" {
		return dbusx.ErrNotFound.Errorf("no custom widget is called %q", id)
	}
	d.updates.Update(func(all []updated) []updated { return append(all, updated{id, text}) })
	return nil
}

func (d *desktop) ShowToast(t widgetipc.Toast) error {
	if t.Preset != "" && t.Preset != saved.ID {
		return dbusx.ErrNotFound.Errorf("no toast preset is called %q", t.Preset)
	}
	d.toasts.Update(func(all []widgetipc.Toast) []widgetipc.Toast { return append(all, t) })
	return nil
}

func connect(t *testing.T) *dial.Connections {
	t.Helper()
	connections := dial.New()
	t.Cleanup(func() { _ = connections.Close() })
	return connections
}

func run(on *dial.Connections, args string) clitest.Outcome {
	return clitest.Run(Noun(on), append([]string{"widget"}, strings.Fields(args)...)...)
}

func TestTheServiceOverWidget1(t *testing.T) {
	dbustest.Session(t)
	shell := &desktop{}
	shellbustest.Serve(t, dbustest.SessionConn(t), widgetipc.NewDaemon(shell, widgetipc.Configured{Widgets: []string{"weather"}, Presets: []widgetipc.Preset{saved}}).Export)
	connections := connect(t)
	for _, tc := range []struct {
		args string
		want clitest.Outcome
	}{
		{"list", done("weather\n")},
		{"list-presets", done("saved\tSaved\tld-check-symbolic\n")},
		{"update weather 21°", done("")},
		{"update load 3", failed(1, "update", `the shell: no custom widget is called "load"`)},
		{"toast --preset saved --percentage 0 --duration 2s", done("")},
		{"toast --preset lost", failed(1, "toast", `the shell: no toast preset is called "lost"`)},
	} {
		if got := run(connections, tc.args); got != tc.want {
			t.Errorf("%s: got %+v, want %+v", tc.args, got, tc.want)
		}
	}
	if got, want := shell.updates.Load(), []updated{{"weather", "21°"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("updated %q, want %q", got, want)
	}
	if got, want := shell.toasts.Load(), []widgetipc.Toast{{Preset: "saved", Percentage: new(0.0), DurationMS: 2000}}; !reflect.DeepEqual(got, want) {
		t.Errorf("showed %+v, want %+v", got, want)
	}
}

func TestWithoutTheShell(t *testing.T) {
	dbustest.Session(t)
	connections := connect(t)
	for _, args := range []string{"list", "list-presets", "update weather 21°", "toast x"} {
		if got := run(connections, args); got.Status != 3 || got.Out != "" || !strings.Contains(got.Err, "the shell is not running") {
			t.Errorf("%s: %+v, want status 3", args, got)
		}
	}
}
