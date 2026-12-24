package output

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/actiontest"
	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/wmipc"
)

type fakeOutputs struct {
	actiontest.Recorder

	created []wmipc.CreateOutputParams
	removed []string
	changed []wmipc.SetOutputParams
}

func (f *fakeOutputs) OutputModes(context.Context) ([]wmipc.OutputModes, error) {
	return []wmipc.OutputModes{
		{Output: "DP-1", Description: "Monitor", Modes: []wmipc.OfferedMode{{Width: 2560, Height: 1440, RefreshMHz: 143912, Preferred: true}}},
		{Output: "eDP-1", Description: "Panel", Enabled: true, Modes: []wmipc.OfferedMode{
			{Width: 2560, Height: 1600, RefreshMHz: 59940, Preferred: true, Current: true},
			{Width: 1280, Height: 800, RefreshMHz: 59940},
		}},
	}, f.Failure
}

func (f *fakeOutputs) SetOutput(_ context.Context, change wmipc.SetOutputParams) error {
	f.changed = append(f.changed, change)
	return f.Failure
}

func (f *fakeOutputs) Outputs(context.Context) ([]wmipc.Output, error) {
	return []wmipc.Output{
		{Name: "eDP-1", Description: "Panel", Mode: wmipc.Mode{Width: 2560, Height: 1600, RefreshMHz: 59940}, Scale: 1.5, Workspace: 1, Powered: true, Focused: true, Primary: true, Capabilities: wmipc.OutputCapabilities{HDR: true}},
		{Name: "HDMI-A-1", Description: "Projector", Mode: wmipc.Mode{Width: 1920, Height: 1080, RefreshMHz: 60000}, Scale: 1, Rect: wmipc.Rect{X: 1707}, MirrorOf: "eDP-1", Transform: "90", Zoom: 2},
	}, f.Failure
}

func (f *fakeOutputs) Flips(context.Context) ([]wmipc.OutputFlips, error) {
	return []wmipc.OutputFlips{{Output: "eDP-1", Flips: 120}}, f.Failure
}

func (f *fakeOutputs) CreateOutput(_ context.Context, o wmipc.CreateOutputParams) (string, error) {
	f.created = append(f.created, o)
	return "VIRT-1", f.Failure
}

func (f *fakeOutputs) RemoveOutput(_ context.Context, name string) error {
	f.removed = append(f.removed, name)
	return f.Failure
}

func onOutputs(fake *fakeOutputs) op.Noun {
	return noun(services{outputs: clitest.Service[outputs](fake)})
}

func start() (op.Noun, *actiontest.Recorder) {
	fake := &fakeOutputs{}
	return onOutputs(fake), &fake.Recorder
}

func run(fake *fakeOutputs, args string) clitest.Outcome {
	return clitest.Run(onOutputs(fake), append([]string{"output"}, strings.Fields(args)...)...)
}

func TestReading(t *testing.T) {
	for args, want := range map[string]clitest.Outcome{
		"list":          {Out: "*\teDP-1\t2560x1600@59.94\t1.5\t1\tprimary\tPanel\n-\tHDMI-A-1\t1920x1080@60\t1\t\toff, mirrors eDP-1\tProjector\n"},
		"show":          {Out: "Output\teDP-1\nMode\t2560x1600@59.94\nScale\t1.5\nWorkspace\t1\nState\tprimary\nDescription\tPanel\nPosition\t0,0\nRotation\tnormal\nZoom\t1\nHDR\toff\nShader\t\nShader error\t\n"},
		"show HDMI-A-1": {Out: "Output\tHDMI-A-1\nMode\t1920x1080@60\nScale\t1\nWorkspace\t\nState\toff, mirrors eDP-1\nDescription\tProjector\nPosition\t1707,0\nRotation\t90\nZoom\t2\nHDR\tnot supported\nShader\t\nShader error\t\n"},
		"show DP-9":     {Status: 1, Err: "lysctl output show: the fake service: no output is called \"DP-9\"\n"},
		"modes":         {Out: "-\tDP-1\t2560x1440@143.912\tdisabled, preferred\tMonitor\n*\teDP-1\t2560x1600@59.94\tpreferred\tPanel\n-\teDP-1\t1280x800@59.94\t\tPanel\n"},
		"modes DP-1":    {Out: "-\tDP-1\t2560x1440@143.912\tdisabled, preferred\tMonitor\n"},
		"modes DP-9":    {Status: 1, Err: "lysctl output modes: the fake service: no output is called \"DP-9\"\n"},
		"frames":        {Out: "eDP-1\t120\n"},
		"frames --json": {Out: `[{"output":"eDP-1","flips":120}]` + "\n"},
	} {
		if got := run(&fakeOutputs{}, args); got != want {
			t.Errorf("%s: got %+v, want %+v", args, got, want)
		}
	}
}

func TestCommandsRunTheirAction(t *testing.T) {
	actiontest.Check(t, start, []actiontest.Case{
		{Args: []string{"focus", "next"}, Want: "focusoutput next"},
		{Args: []string{"power", "off"}, Want: "dpms off"},
		{Args: []string{"power", "toggle", "DP-1"}, Want: "dpms toggle DP-1"},
		{Args: []string{"primary", "DP-1"}, Want: "primaryoutput DP-1"},
		{Args: []string{"clear-primary"}, Want: "clearprimaryoutput"},
		{Args: []string{"mirror", "HDMI-A-1", "eDP-1"}, Want: "mirror HDMI-A-1 eDP-1"},
		{Args: []string{"unmirror", "HDMI-A-1"}, Want: "unmirror HDMI-A-1"},
		{Args: []string{"zoom", "in"}, Want: "zoom in"},
		{Args: []string{"zoom", "2.5"}, Want: "zoom set 2.5"},
		{Args: []string{"cast"}, Want: "casttarget output"},
		{Args: []string{"cast", "DP-1"}, Want: "casttarget output DP-1"},
	})
}

func TestMisusedCommandsRunNothing(t *testing.T) {
	actiontest.CheckMisused(t, start, [][]string{
		{"focus"},
		{"power"},
		{"power", "DP-1"},
		{"mirror", "HDMI-A-1"},
		{"zoom", "sideways"},
		{"create"},
		{"create", "1920"},
		{"create", "1920x1080@0"},
		{"create", "800x600", "--scale", "0"},
		{"create", "800x600", "--scale", "-1"},
		{"create", "800x600", "600x800"},
		{"remove"},
		{"mode", "DP-1"},
		{"mode", "DP-1", "2560"},
		{"scale", "DP-1"},
		{"scale", "DP-1", "0"},
		{"rotate", "DP-1", "45"},
		{"enable"},
		{"disable"},
	})
}

func TestAVirtualOutputIsMadeAndRemoved(t *testing.T) {
	fake := &fakeOutputs{}
	for args, want := range map[string]string{
		"create 1920x1080": "VIRT-1\n",
		"remove VIRT-1":    "",
	} {
		if got := run(fake, args); (got != clitest.Outcome{Out: want}) {
			t.Errorf("%s: got %+v, want %q", args, got, want)
		}
	}
	if got := run(fake, "create 2560x1600@120 --name tablet --scale 2 --json"); got.Out != `{"name":"VIRT-1"}`+"\n" {
		t.Errorf("create --json: got %+v", got)
	}
	want := []wmipc.CreateOutputParams{
		{Mode: wmipc.Mode{Width: 1920, Height: 1080, RefreshMHz: wmipc.DefaultRefreshMHz}},
		{Name: "tablet", Mode: wmipc.Mode{Width: 2560, Height: 1600, RefreshMHz: 120000}, Scale: 2},
	}
	if !slices.Equal(fake.created, want) || !slices.Equal(fake.removed, []string{"VIRT-1"}) {
		t.Errorf("made %+v and removed %q, want %+v", fake.created, fake.removed, want)
	}
}

func TestAnOutputIsChanged(t *testing.T) {
	for args, want := range map[string]wmipc.SetOutputParams{
		"mode DP-1 1920x1080":        {Name: "DP-1", Mode: &wmipc.Mode{Width: 1920, Height: 1080}},
		"mode DP-1 2560x1440@59.951": {Name: "DP-1", Mode: &wmipc.Mode{Width: 2560, Height: 1440, RefreshMHz: 59951}},
		"scale DP-1 1.5":             {Name: "DP-1", Scale: 1.5},
		"rotate DP-1 flipped-90":     {Name: "DP-1", Transform: wmipc.TransformFlipped90},
		"rotate DP-1 normal":         {Name: "DP-1", Transform: wmipc.TransformNormal},
		"enable DP-1":                {Name: "DP-1", Enabled: new(true)},
		"disable DP-1":               {Name: "DP-1", Enabled: new(false)},
	} {
		fake := &fakeOutputs{}
		if got := run(fake, args); got != (clitest.Outcome{}) || !reflect.DeepEqual(fake.changed, []wmipc.SetOutputParams{want}) {
			t.Errorf("%s: %+v and asked for %+v, want %+v", args, got, fake.changed, want)
		}
	}
}

func TestARefusedChangeSaysWhy(t *testing.T) {
	fake := &fakeOutputs{}
	fake.Failure = wmipc.ErrNoOutputLit
	if got := run(fake, "disable eDP-1"); got.Status == 0 || !strings.Contains(got.Err, wmipc.ErrNoOutputLit.Message) {
		t.Errorf("got %+v", got)
	}
}

func TestAModeIsCompletedWithThoseOfItsOutput(t *testing.T) {
	for args, want := range map[string][]string{
		"mode ":      {"DP-1", "eDP-1"},
		"enable ":    {"DP-1", "eDP-1"},
		"mode DP-1 ": {"2560x1440@143.912"},
	} {
		got := clitest.Run(onOutputs(&fakeOutputs{}), append([]string{"__complete", "output"}, strings.Split(args, " ")...)...)
		var offered []string
		for line := range strings.Lines(got.Out) {
			if name, _, _ := strings.Cut(strings.TrimSpace(line), "\t"); !strings.HasPrefix(name, ":") {
				offered = append(offered, name)
			}
		}
		if !slices.Equal(offered, want) {
			t.Errorf("%soffers %q, want %q", args, offered, want)
		}
	}
}
