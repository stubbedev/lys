package main

import (
	"testing"

	"github.com/stubbedev/lys/desktop/service/backlight/backlighttest"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/power/autobrightness"
	"github.com/stubbedev/lys/shell/service/brightness"
)

var (
	panelBacklight   = brightness.Device{Name: "intel_backlight", Type: brightness.TypeRaw, Brightness: 500, Max: 1000, Connector: "eDP-1"}
	monitorBacklight = brightness.Device{Name: "ddci2c-6", Type: brightness.TypeDDC, Brightness: 40, Max: 100, Connector: "DP-2"}
)

func serveBrightness(t *testing.T, src brightness.Source, focused string) {
	t.Helper()
	outputs := brightness.NewOutputs(src, func() (string, bool) { return focused, focused != "" }, func() float64 { return 5 })
	outputs.SetConnected([]string{"eDP-1", "DP-2", "HDMI-A-1"})
	shellbustest.Serve(t, dbustest.SessionConn(t), brightness.NewDaemon(outputs).Export)
}

func TestBrightnessCommandsAgainstTheDaemon(t *testing.T) {
	dbustest.Session(t)
	runSteps(t, []step{{[]string{"brightness", "+10"}, "Error: Brightness service not running. Start lys-shell shell first.\n"}})
	src := backlighttest.NewSource(panelBacklight, monitorBacklight)
	serveBrightness(t, src, "eDP-1")
	runSteps(t, []step{
		{[]string{"brightness", "+10"}, "60%\n"},
		{[]string{"brightness", "-10", "--output", "DP-2"}, "DP-2: 30%\n"},
		{[]string{"brightness", "-o", "DP-2", "-100"}, "DP-2: 5%\n"},
		{[]string{"brightness", "0"}, "5%\n"},
		{[]string{"brightness", "100", "-o", "eDP-1"}, "eDP-1: 100%\n"},
		{[]string{"brightness", "50", "--output", "HDMI-A-1"}, "Error: Failed to set brightness: no backlight or DDC/CI monitor drives output HDMI-A-1 (outputs with one: DP-2, eDP-1)\n"},
		{[]string{"brightness", "50", "--output", "DP-9"}, "Error: Failed to set brightness: no output DP-9 (outputs: DP-2, HDMI-A-1, eDP-1)\n"},
	})
	if raw := src.Raw(); raw[panelBacklight.Name] != 1000 || raw[monitorBacklight.Name] != 5 {
		t.Errorf("levels after the run = %v", raw)
	}
}

func TestBrightnessCommandNeedsAFocusedOutputOrAName(t *testing.T) {
	dbustest.Session(t)
	src := backlighttest.NewSource(monitorBacklight)
	serveBrightness(t, src, "")
	runSteps(t, []step{
		{[]string{"brightness", "+5"}, "Error: Failed to set brightness: the compositor reports no focused output; name one\n"},
		{[]string{"brightness", "+5", "-o", "DP-2"}, "DP-2: 45%\n"},
	})
}

type fakeAutoBrightness struct {
	resumes dbustest.Var[int]
	refuse  *dbus.Error
}

func (f *fakeAutoBrightness) Resume() *dbus.Error {
	if f.refuse != nil {
		return f.refuse
	}
	f.resumes.Update(func(n int) int { return n + 1 })
	return nil
}

func serveAutoBrightness(t *testing.T, f *fakeAutoBrightness) func() {
	t.Helper()
	release, err := dbusx.Serve(dbustest.SessionConn(t), dbusx.Service{
		Name:       autobrightness.ServiceName,
		Path:       autobrightness.ServicePath,
		Interface:  autobrightness.Interface,
		Methods:    f,
		Properties: dbusx.Getters{autobrightness.Property: func() any { return autobrightness.Paused.String() }},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	return release
}

func TestBrightnessAutoHandsTheBacklightBack(t *testing.T) {
	dbustest.Session(t)
	notRunning := "Error: automatic brightness is not running: nothing owns dev.stubbe.lys.AutoBrightness1 on the session bus\n"
	runSteps(t, []step{{[]string{"brightness", "auto"}, notRunning}})
	f := &fakeAutoBrightness{}
	release := serveAutoBrightness(t, f)
	runSteps(t, []step{
		{[]string{"brightness", "auto"}, ""},
		{[]string{"brightness", "auto", "--output", "DP-2"}, "Error: automatic brightness takes no output; drop --output DP-2\n"},
	})
	if got := f.resumes.Load(); got != 1 {
		t.Errorf("Resume reached automatic brightness %d times, want once", got)
	}
	release()
	runSteps(t, []step{{[]string{"brightness", "auto"}, notRunning}})
}

func TestBrightnessAutoReportsARefusal(t *testing.T) {
	dbustest.Session(t)
	serveAutoBrightness(t, &fakeAutoBrightness{refuse: dbusx.Failed("no ambient light sensor")})
	runSteps(t, []step{{[]string{"brightness", "auto"}, "Error: Failed to resume automatic brightness: hand the backlight back to dev.stubbe.lys.AutoBrightness1: no ambient light sensor\n"}})
}

func TestBrightnessAutoLeavesTheShellsDaemonAlone(t *testing.T) {
	dbustest.Session(t)
	src := backlighttest.NewSource(panelBacklight)
	serveBrightness(t, src, "eDP-1")
	f := &fakeAutoBrightness{}
	serveAutoBrightness(t, f)
	runSteps(t, []step{
		{[]string{"brightness", "auto"}, ""},
		{[]string{"brightness", "+10"}, "60%\n"},
	})
	if got := f.resumes.Load(); got != 1 {
		t.Errorf("Resume reached automatic brightness %d times, want once", got)
	}
}
