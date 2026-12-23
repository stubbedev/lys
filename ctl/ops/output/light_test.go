package output

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/service/backlight"
	"github.com/stubbedev/lys/desktop/service/backlight/backlighttest"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/power/autobrightness"
	"github.com/stubbedev/lys/shell/service/brightness"
	"github.com/stubbedev/lys/shell/service/brightnessipc"
	"github.com/stubbedev/lys/shell/service/nightlightipc"
)

// fakeLight is a focused output at 60% and another at 40%, automatic
// brightness, and the night light. It keeps the calls that change something.
type fakeLight struct {
	night      nightlightipc.Status
	failure    error
	compositor error
	calls      []string
}

func (f *fakeLight) call(what string, args ...any) error {
	f.calls = append(f.calls, fmt.Sprintf(what, args...))
	return f.failure
}

func (f *fakeLight) Levels(context.Context) ([]brightnessipc.Level, error) {
	return []brightnessipc.Level{{Output: "DP-2", Percent: 40}, {Output: "eDP-1", Percent: 59.6}}, f.failure
}

func (f *fakeLight) Set(_ context.Context, output string, change brightnessipc.Change) (float64, error) {
	level := change.From(60)
	return level, f.call("%q to %v", output, level)
}

func (f *fakeLight) Resume(context.Context) error { return f.call("resume") }

func (f *fakeLight) Status(context.Context) (nightlightipc.Status, error) { return f.night, f.failure }

func (f *fakeLight) SetEnabled(_ context.Context, on bool) error {
	f.night = nightlightipc.Status{}
	if on {
		f.night = nightlightipc.Status{Enabled: true, Temperature: 4000}
	}
	return f.call("night light %v", on)
}

func (f *fakeLight) Preview(_ context.Context, kelvin uint32) error {
	return f.call("preview %d", kelvin)
}

func (f *fakeLight) noun() op.Noun {
	compositor := &fakeOutputs{}
	compositor.Failure = f.compositor
	return noun(services{
		outputs:        clitest.Service[outputs](compositor),
		backlights:     clitest.Service[backlights](f),
		autoBrightness: clitest.Service[autoBrightness](f),
		nightLight:     clitest.Service[nightLight](f),
	})
}

func (f *fakeLight) run(args string) clitest.Outcome {
	return clitest.Run(f.noun(), append([]string{"output"}, strings.Fields(args)...)...)
}

func done(out string) clitest.Outcome { return clitest.Outcome{Out: out} }

func failed(verb, why string) clitest.Outcome {
	return clitest.Outcome{Status: 1, Err: "lysctl output " + verb + ": the fake service: " + why + "\n"}
}

func TestTheLightOfTheOutputs(t *testing.T) {
	warm := nightlightipc.Status{Enabled: true, Temperature: 3500}
	for _, tc := range []struct {
		args  string
		night nightlightipc.Status
		want  clitest.Outcome
		calls []string
	}{
		{args: "brightness", want: done("60%\n")},
		{args: "brightness --json", want: done(`{"brightness":60}` + "\n")},
		{args: "brightness --output DP-2", want: done("40%\n")},
		{args: "brightness -o HDMI-A-1", want: failed("brightness", `no output that can be dimmed is called "HDMI-A-1"`)},
		{args: "brightness 50", want: done("50%\n"), calls: []string{`"" to 50`}},
		{args: "brightness +10 --json", want: done(`{"brightness":70}` + "\n"), calls: []string{`"" to 70`}},
		{args: "brightness -10% -o DP-2", want: done("50%\n"), calls: []string{`"DP-2" to 50`}},
		{args: "brightness 0", want: done("0%\n"), calls: []string{`"" to 0`}},

		{args: "resume-auto-brightness", want: done(""), calls: []string{"resume"}},

		{args: "night-light", want: done("off\n")},
		{args: "night-light --json", want: done(`{"night_light":false}` + "\n")},
		{args: "night-light", night: warm, want: done("on\t3500K\n")},
		{args: "night-light --json", night: warm, want: done(`{"night_light":true,"temperature_kelvin":3500}` + "\n")},
		{args: "night-light on", want: done("on\t4000K\n"), calls: []string{"night light true"}},
		{args: "night-light off", night: warm, want: done("off\n"), calls: []string{"night light false"}},
		{args: "night-light toggle", night: warm, want: done("off\n"), calls: []string{"night light false"}},
		{args: "night-light toggle", want: done("on\t4000K\n"), calls: []string{"night light true"}},

		{args: "preview-night-light 3000", want: done(""), calls: []string{"preview 3000"}},
	} {
		t.Run(tc.args, func(t *testing.T) {
			fake := &fakeLight{night: tc.night}
			if got := fake.run(tc.args); got != tc.want {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
			if !slices.Equal(fake.calls, tc.calls) {
				t.Errorf("called %q, want %q", fake.calls, tc.calls)
			}
		})
	}
}

func TestAMalformedLightChangesNothing(t *testing.T) {
	for _, args := range []string{"brightness bright", "brightness 101", "brightness +", "brightness 5 6", "resume-auto-brightness now", "night-light warm", "preview-night-light", "preview-night-light warm", "preview-night-light -5"} {
		fake := &fakeLight{}
		if got := fake.run(args); got.Status != 2 || got.Out != "" || len(fake.calls) != 0 {
			t.Errorf("%s: %+v and called %q, want status 2 and no call", args, got, fake.calls)
		}
	}
}

func TestEveryLightCommandReportsAFailure(t *testing.T) {
	for _, args := range []string{"brightness", "brightness -o DP-2", "brightness 5", "resume-auto-brightness", "night-light", "night-light on", "night-light toggle", "preview-night-light 3000"} {
		verb, _, _ := strings.Cut(args, " ")
		if got, want := (&fakeLight{failure: errors.New("no light")}).run(args), failed(verb, "no light"); got != want {
			t.Errorf("%s: got %+v, want %+v", args, got, want)
		}
	}
}

// Only the brightness of the focused output needs lys-wm to say which that
// is; a change leaves it to lys-shell, which runs on other compositors too.
func TestOnlyTheFocusNeedsTheCompositor(t *testing.T) {
	fake := &fakeLight{compositor: wmipc.NotFound("no lys-wm")}
	want := failed("brightness", "which output has the focus is not known, name one with --output: no lys-wm")
	if got := fake.run("brightness"); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
	for args, want := range map[string]string{"brightness -o DP-2": "40%\n", "brightness +5": "65%\n"} {
		if got := fake.run(args); got != done(want) {
			t.Errorf("%s: got %+v, want %q", args, got, want)
		}
	}
}

func TestTheOutputsThatCanBeDimmedAreCompleted(t *testing.T) {
	got := clitest.Run((&fakeLight{}).noun(), "__complete", "output", "brightness", "--output", "")
	if want := "DP-2\t40%\neDP-1\t60%\n:4\n"; got.Out != want {
		t.Errorf("got %q, want %q", got.Out, want)
	}
}

func connect(t *testing.T) *dial.Connections {
	t.Helper()
	connections := dial.New()
	t.Cleanup(func() { _ = connections.Close() })
	return connections
}

type controlledNight struct{ daemon *nightlightipc.Daemon }

func (n *controlledNight) SetEnabled(on bool) error {
	if !on {
		return dbusx.ErrRefused.Errorf("another program has the colours")
	}
	n.daemon.Show(nightlightipc.Status{Enabled: true, Temperature: 4500})
	return nil
}

func (*controlledNight) Preview(uint32) error { return nil }

// TestTheLightOverTheBus holds the operations to the services themselves.
func TestTheLightOverTheBus(t *testing.T) {
	dbustest.Session(t)
	shell := dbustest.SessionConn(t)
	src := backlighttest.NewSource(backlight.Device{Name: "intel_backlight", Type: backlight.TypeRaw, Brightness: 50, Max: 100, Connector: "eDP-1"})
	levels := brightness.NewOutputs(src, func() (string, bool) { return "eDP-1", true }, func() float64 { return 5 })
	levels.SetConnected([]string{"eDP-1", "HDMI-A-1"})
	night := &controlledNight{}
	night.daemon = nightlightipc.NewDaemon(night)
	shellbustest.Serve(t, shell, brightnessipc.NewDaemon(levels).Export, night.daemon.Export)
	connections := connect(t)
	for _, step := range []struct {
		args   string
		status op.Kind
		out    string
	}{
		{"brightness --output eDP-1", 0, "50%\n"},
		{"brightness +20", 0, "70%\n"},
		{"brightness 1", 0, "5%\n"},
		{"brightness --output eDP-1", 0, "5%\n"},
		{"brightness 50 --output HDMI-A-1", op.Failed, ""},
		{"brightness 50 --output DP-9", op.Failed, ""},
		{"night-light", 0, "off\n"},
		{"night-light toggle", 0, "on\t4500K\n"},
		{"night-light off", op.Refused, ""},
		{"preview-night-light 3000", 0, ""},
		{"preview-night-light 500", op.Misused, ""},
		{"resume-auto-brightness", op.NotRunning, ""},
	} {
		got := clitest.Run(Noun(connections), append([]string{"output"}, strings.Fields(step.args)...)...)
		if got.Status != int(step.status) || got.Out != step.out || (got.Err == "") != (step.status == 0) {
			t.Errorf("%s: got %+v, want status %d and %q", step.args, got, step.status, step.out)
		}
	}
}

func TestResumingReachesAutomaticBrightness(t *testing.T) {
	dbustest.Session(t)
	resumes := make(chan struct{}, 2)
	_, release, err := autobrightness.Serve(dbustest.SessionConn(t), autobrightness.Paused, func(context.Context) error {
		resumes <- struct{}{}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	if got := clitest.Run(Noun(connect(t)), "output", "resume-auto-brightness"); got != done("") {
		t.Errorf("got %+v, want nothing", got)
	}
	if got := len(resumes); got != 1 {
		t.Errorf("Resume reached automatic brightness %d times, want once", got)
	}
}

func TestWithoutTheServicesOfTheLight(t *testing.T) {
	dbustest.Session(t)
	connections := connect(t)
	for args, why := range map[string]string{
		"brightness":               "the brightness service is not running (lys-shell provides it)",
		"brightness 50":            "the brightness service is not running (lys-shell provides it)",
		"resume-auto-brightness":   "automatic brightness is not running (lys-power provides it)",
		"night-light":              "the night light is not running (lys-shell provides it)",
		"night-light on":           "the night light is not running (lys-shell provides it)",
		"preview-night-light 3000": "the night light is not running (lys-shell provides it)",
	} {
		got := clitest.Run(Noun(connections), append([]string{"output"}, strings.Fields(args)...)...)
		if got.Status != int(op.NotRunning) || got.Out != "" || !strings.Contains(got.Err, why) {
			t.Errorf("%s: %+v, want status %d and %q", args, got, op.NotRunning, why)
		}
	}
}
