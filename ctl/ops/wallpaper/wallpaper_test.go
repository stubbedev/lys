package wallpaper

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/desktop/service/wallpaper/wallpapermode"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/shell/service/wallpaperipc"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

// fakeWallpapers cycles /pics on DP-1 and DP-2, of which the second has no
// wallpaper. It keeps the calls that change something.
type fakeWallpapers struct {
	state wallpaperipc.State
	// follows is what Follow yields.
	follows []wallpaperipc.State
	failure error
	calls   []string
}

func newFakeWallpapers() *fakeWallpapers {
	return &fakeWallpapers{state: wallpaperipc.State{
		Outputs: []wallpaperipc.OutputState{
			{Name: "DP-1", Path: "/pics/a.png", Fit: wallpapermode.FitFill},
			{Name: "DP-2", Fit: wallpapermode.FitCenter},
		},
		Cycling:       &wallpaperipc.Cycling{Directory: "/pics", Interval: 90 * time.Second, Order: wallpapermode.CyclingShuffle},
		ThemingOutput: "DP-2",
	}}
}

func (f *fakeWallpapers) call(args ...any) error {
	f.calls = append(f.calls, fmt.Sprintf("%q", args))
	return f.failure
}

func (f *fakeWallpapers) State(context.Context) (wallpaperipc.State, error) {
	return f.state, f.failure
}

func (f *fakeWallpapers) Follow(context.Context) iter.Seq2[wallpaperipc.State, error] {
	return func(yield func(wallpaperipc.State, error) bool) {
		for _, state := range f.follows {
			if !yield(state, nil) {
				return
			}
		}
		if f.failure != nil {
			yield(wallpaperipc.State{}, f.failure)
		}
	}
}

func (f *fakeWallpapers) Set(_ context.Context, output, path string) error {
	return f.call("set", output, path)
}

func (f *fakeWallpapers) SetFit(_ context.Context, output string, fit wallpapermode.FitMode) error {
	return f.call("fit", output, fit)
}

func (f *fakeWallpapers) StartCycling(_ context.Context, directory string, interval time.Duration, order wallpapermode.CyclingMode) error {
	return f.call("cycle", directory, interval.String(), order)
}

func (f *fakeWallpapers) StopCycling(context.Context) error { return f.call("stop") }
func (f *fakeWallpapers) Next(context.Context) error        { return f.call("next") }
func (f *fakeWallpapers) Previous(context.Context) error    { return f.call("previous") }

func (f *fakeWallpapers) SetThemingOutput(_ context.Context, output string) error {
	return f.call("theming", output)
}

func (f *fakeWallpapers) ExtractColors(context.Context) error { return f.call("extract") }

func (f *fakeWallpapers) run(args ...string) clitest.Outcome {
	return clitest.Run(noun(clitest.Service[wallpapers](f)), append([]string{"wallpaper"}, args...)...)
}

func done(out string) clitest.Outcome { return clitest.Outcome{Out: out} }

func failed(status int, verb, why string) clitest.Outcome {
	return clitest.Outcome{Status: status, Err: "lysctl wallpaper " + verb + ": " + why + "\n"}
}

const (
	stateText = "DP-1\tfill\t/pics/a.png\nDP-2\tcenter\tnone set\nCycling\tyes\nDirectory\t/pics\nEvery\t1m30s\nOrder\tshuffle\nColors from\tDP-2\n"
	stateJSON = `{"outputs":[{"name":"DP-1","path":"/pics/a.png","fit":"fill"},{"name":"DP-2","path":"","fit":"center"}],"cycling":{"directory":"/pics","order":"shuffle","interval_seconds":90},"theming_output":"DP-2"}` + "\n"
)

func TestCommands(t *testing.T) {
	here, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args  []string
		want  clitest.Outcome
		calls []string
	}{
		{[]string{"status"}, done(stateText), nil},
		{[]string{"status", "--json"}, done(stateJSON), nil},

		{[]string{"set", "/a b.png"}, done(""), []string{`["set" "" "/a b.png"]`}},
		{[]string{"set", "a.png"}, done(""), []string{fmt.Sprintf("%q", []string{"set", "", filepath.Join(here, "a.png")})}},
		{[]string{"set", "/a.png", "-o", "DP-1", "-f", "center"}, done(""), []string{`["set" "DP-1" "/a.png"]`, `["fit" "DP-1" "center"]`}},
		{[]string{"fit", "stretch"}, done(""), []string{`["fit" "" "stretch"]`}},
		{[]string{"fit", "fit", "--output", "DP-2"}, done(""), []string{`["fit" "DP-2" "fit"]`}},

		{[]string{"cycle", "/pics"}, done(""), []string{`["cycle" "/pics" "5m0s" "sequential"]`}},
		{[]string{"cycle", "/pics", "--every", "1h", "--order", "shuffle"}, done(""), []string{`["cycle" "/pics" "1h0m0s" "shuffle"]`}},
		{[]string{"stop"}, done(""), []string{`["stop"]`}},
		{[]string{"next"}, done(""), []string{`["next"]`}},
		{[]string{"previous"}, done(""), []string{`["previous"]`}},

		{[]string{"theming"}, done("DP-2\n"), nil},
		{[]string{"theming", "DP-1", "--json"}, done(`{"theming_output":"DP-1"}` + "\n"), []string{`["theming" "DP-1"]`}},
		{[]string{"theming", "default"}, done("default\n"), []string{`["theming" ""]`}},
		{[]string{"extract-colors"}, done(""), []string{`["extract"]`}},
	} {
		t.Run(fmt.Sprint(tc.args), func(t *testing.T) {
			fake := newFakeWallpapers()
			if got := fake.run(tc.args...); got != tc.want {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
			if !slices.Equal(fake.calls, tc.calls) {
				t.Errorf("called %q, want %q", fake.calls, tc.calls)
			}
		})
	}
}

func TestAMalformedArgumentReachesNoWallpaper(t *testing.T) {
	for _, args := range [][]string{
		{"set"},
		{"set", ""},
		{"set", "/a.png", "--fit", "tile"},
		{"fit"},
		{"fit", "tile"},
		{"cycle"},
		{"cycle", "/pics", "--every", "300"},
		{"cycle", "/pics", "--order", "random"},
		{"next", "DP-1"},
	} {
		fake := newFakeWallpapers()
		if got := fake.run(args...); got.Status != 2 || got.Out != "" || len(fake.calls) != 0 {
			t.Errorf("%q: %+v and called %q, want status 2 and no call", args, got, fake.calls)
		}
	}
}

func TestEveryCommandReportsAFailure(t *testing.T) {
	for _, args := range [][]string{
		{"status"},
		{"set", "/a.png", "--fit", "fill"},
		{"fit", "fill"},
		{"cycle", "/pics"},
		{"stop"},
		{"next"},
		{"previous"},
		{"theming"},
		{"theming", "DP-1"},
		{"extract-colors"},
		{"watch"},
	} {
		fake := newFakeWallpapers()
		fake.failure = errors.New("no wallpapers")
		if got, want := fake.run(args...), failed(1, args[0], "the fake service: no wallpapers"); got != want {
			t.Errorf("%q: got %+v, want %+v", args, got, want)
		}
		if len(fake.calls) > 1 {
			t.Errorf("%q went on after the failure: %q", args, fake.calls)
		}
	}
}

func TestNothingCyclesAndNoOutputIsConnected(t *testing.T) {
	fake := &fakeWallpapers{state: wallpaperipc.State{Outputs: []wallpaperipc.OutputState{}}}
	if got, want := fake.run("status"), (clitest.Outcome{Out: "Cycling\tno\nDirectory\t\nEvery\t\nOrder\t\nColors from\tdefault\n", Err: "No output is connected.\n"}); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if got, want := fake.run("status", "--json"), done(`{"outputs":[],"cycling":null,"theming_output":""}`+"\n"); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestAnOutputIsCompleted(t *testing.T) {
	const outputs = "DP-1\t/pics/a.png\nDP-2\n"
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"set", "/a.png", "--output", ""}, outputs + ":4\n"},
		{[]string{"fit", "fill", "-o", ""}, outputs + ":4\n"},
		{[]string{"theming", ""}, outputs + "default\tThe first output by name\n:4\n"},
	} {
		got := clitest.Run(noun(clitest.Service[wallpapers](newFakeWallpapers())), append([]string{"__complete", "wallpaper"}, tc.args...)...)
		if got.Out != tc.want {
			t.Errorf("%q: got %q, want %q", tc.args, got.Out, tc.want)
		}
	}
}

func TestWatchPrintsEveryState(t *testing.T) {
	fake := newFakeWallpapers()
	stopped := fake.state
	stopped.Cycling = nil
	fake.follows = []wallpaperipc.State{fake.state, stopped}
	const stoppedJSON = `{"outputs":[{"name":"DP-1","path":"/pics/a.png","fit":"fill"},{"name":"DP-2","path":"","fit":"center"}],"cycling":null,"theming_output":"DP-2"}` + "\n"
	if got, want := fake.run("watch", "--json"), done(stateJSON+stoppedJSON); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestOnATerminal(t *testing.T) {
	for _, verb := range []string{"status", "watch"} {
		fake := newFakeWallpapers()
		fake.follows = []wallpaperipc.State{fake.state}
		got := clitest.Terminal.Run(noun(clitest.Service[wallpapers](fake)), "wallpaper", verb)
		clitest.Golden(t, verb+".golden", got.Out)
	}
}
