package capture

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/shell/service/recorderipc"
	"github.com/stubbedev/lys/shell/service/screenshotipc"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

func began() time.Time { return time.Date(2026, 3, 4, 12, 45, 0, 0, time.UTC) }

// fakeShell takes pictures and records without a screen. It keeps the calls
// that change something.
type fakeShell struct {
	windows []wmipc.Window
	// opens is a window that opens during the first call.
	opens    *wmipc.Window
	overview bool
	status   recorderipc.Status
	follows  []recorderipc.Status
	failure  error
	calls    []string
	// unlimited is whether the last call may take as long as it likes.
	unlimited bool
}

func recording() recorderipc.Status {
	return recorderipc.Status{State: recorderipc.Recording, File: "/v/a.mp4", Started: began(), PausedFor: 10 * time.Second, Replay: recorderipc.ReplayArmed, ReplayBytes: 5 << 20}
}

func idle() recorderipc.Status {
	return recorderipc.Status{State: recorderipc.Idle, Replay: recorderipc.ReplayOff}
}

func (f *fakeShell) call(ctx context.Context, name string, args ...any) error {
	_, limited := ctx.Deadline()
	f.unlimited = !limited
	f.calls = append(f.calls, strings.TrimSpace(fmt.Sprintf(name+strings.Repeat(" %+v", len(args)), args...)))
	return f.failure
}

func (f *fakeShell) Capture(ctx context.Context, _ portaldialogs.Caller, shot screenshotipc.Shot) (string, error) {
	return "/p/shot.png", f.call(ctx, "capture", shot.Mode, shot.Target)
}

func (f *fakeShell) Read(ctx context.Context, _ portaldialogs.Caller, kind config.ScreenReading) (string, error) {
	return "two\nlines", f.call(ctx, "read", kind)
}

func (f *fakeShell) PickColorText(ctx context.Context, _ portaldialogs.Caller, pick screenshotipc.Pick) (string, error) {
	return "#102030", f.call(ctx, "pick", pick)
}

func (f *fakeShell) Status(context.Context) (recorderipc.Status, error) { return f.status, f.failure }

func (f *fakeShell) Follow(context.Context) iter.Seq2[recorderipc.Status, error] {
	return func(yield func(recorderipc.Status, error) bool) {
		for _, s := range f.follows {
			if !yield(s, nil) {
				return
			}
		}
		if f.failure != nil {
			yield(recorderipc.Status{}, f.failure)
		}
	}
}

func (f *fakeShell) Start(ctx context.Context) (string, error) {
	return "/v/new.mp4", f.call(ctx, "start")
}

func (f *fakeShell) Stop(ctx context.Context) (string, error) { return "/v/a.mp4", f.call(ctx, "stop") }
func (f *fakeShell) Pause(ctx context.Context) error          { return f.call(ctx, "pause") }
func (f *fakeShell) Resume(ctx context.Context) error         { return f.call(ctx, "resume") }
func (f *fakeShell) StartReplay(ctx context.Context) error    { return f.call(ctx, "arm") }
func (f *fakeShell) StopReplay(ctx context.Context) error     { return f.call(ctx, "disarm") }

func (f *fakeShell) SaveReplay(ctx context.Context) (string, error) {
	return "/v/replay.mp4", f.call(ctx, "save")
}

func (*fakeShell) Now() time.Time { return began().Add(100 * time.Second) }

func (*fakeShell) Outputs(context.Context) ([]wmipc.Output, error) {
	return []wmipc.Output{
		{Name: "DP-1", Description: "Left", Rect: wmipc.Rect{Width: 100, Height: 100}, Focused: true},
		{Name: "DP-2", Rect: wmipc.Rect{X: 100, Width: 100, Height: 100}},
		{Name: "HDMI-A-1", MirrorOf: "DP-2"},
	}, nil
}

func (f *fakeShell) Windows(context.Context) ([]wmipc.Window, error) {
	if f.windows == nil {
		return []wmipc.Window{{ID: 42, AppID: "foot", Title: "~"}}, nil
	}
	windows := slices.Clone(f.windows)
	if f.opens != nil && len(f.calls) != 0 {
		windows = append(windows, *f.opens)
	}
	return windows, nil
}

func (f *fakeShell) Overview(context.Context) (bool, error) { return f.overview, nil }

func (f *fakeShell) services() services {
	return services{
		screenshots: clitest.Service[screenshots](f), recorder: clitest.Service[recorder](f), desk: clitest.Service[desk](f),
	}
}

func (f *fakeShell) run(args ...string) clitest.Outcome {
	return clitest.Run(noun(f.services()), append([]string{"capture"}, args...)...)
}

func done(out string) clitest.Outcome { return clitest.Outcome{Out: out} }

func failed(status int, verb, why string) clitest.Outcome {
	return clitest.Outcome{Status: status, Err: "lysctl capture " + verb + ": " + why + "\n"}
}

func TestCommands(t *testing.T) {
	const shot = "/p/shot.png\n"
	for _, tc := range []struct {
		args  string
		now   recorderipc.Status
		want  string
		calls []string
	}{
		{"region", idle(), shot, []string{"capture region"}},
		{"region --json", idle(), `{"file":"/p/shot.png"}` + "\n", []string{"capture region"}},
		{"screen", idle(), shot, []string{"capture screen"}},
		{"output", idle(), shot, []string{"capture output"}},
		{"output DP-1", idle(), shot, []string{"capture output DP-1"}},
		{"window", idle(), shot, []string{"capture window"}},
		{"window 42", idle(), shot, []string{"capture window lys-wm-42"}},
		{"text", idle(), "two\nlines\n", []string{"read text"}},
		{"qr --json", idle(), `{"text":"two\nlines"}` + "\n", []string{"read qr"}},
		{"color", idle(), "#102030\n", []string{"pick {Format: NoLoupe:false Copy:false}"}},
		{"color -f oklch -c --no-loupe --json", idle(), `{"color":"#102030"}` + "\n", []string{"pick {Format:oklch NoLoupe:true Copy:true}"}},

		{"start", idle(), "/v/new.mp4\n", []string{"start"}},
		{"stop --json", recording(), `{"file":"/v/a.mp4"}` + "\n", []string{"stop"}},
		{"toggle", idle(), "/v/new.mp4\n", []string{"start"}},
		{"toggle", recording(), "/v/a.mp4\n", []string{"stop"}},
		{"pause", recording(), "", []string{"pause"}},
		{"resume", recording(), "", []string{"resume"}},
		{"save-replay", recording(), "/v/replay.mp4\n", []string{"save"}},
		{"replay", recording(), "on\n", nil},
		{"replay --json", idle(), `{"replay":false}` + "\n", nil},
		{"replay on", idle(), "on\n", []string{"arm"}},
		{"replay off", recording(), "off\n", []string{"disarm"}},
		{"replay toggle", recording(), "off\n", []string{"disarm"}},

		{"status", recording(), "State\trecording\nFile\t/v/a.mp4\nRecorded\t1m30s\nReplay\tarmed\nReplay memory\t5.0 MiB\n", nil},
		{"status --json", recording(), `{"state":"recording","file":"/v/a.mp4","started":"2026-03-04T12:45:00Z","replay":"armed","seconds":90,"replay_bytes":5242880}` + "\n", nil},
		{"status --json", idle(), `{"state":"idle","file":"","started":null,"replay":"off","seconds":0,"replay_bytes":0}` + "\n", nil},
	} {
		t.Run(tc.args, func(t *testing.T) {
			fake := &fakeShell{status: tc.now}
			if got := fake.run(strings.Fields(tc.args)...); got != done(tc.want) {
				t.Errorf("got %+v, want %q", got, tc.want)
			}
			if !slices.Equal(fake.calls, tc.calls) {
				t.Errorf("called %q, want %q", fake.calls, tc.calls)
			}
		})
	}
}

func TestAScreenshotIsItsPictureAndItsFile(t *testing.T) {
	png := filepath.Join(t.TempDir(), "shot.png")
	if err := os.WriteFile(png, []byte("a picture"), 0o600); err != nil {
		t.Fatal(err)
	}
	image, beside, err := Screenshot{File{Path: png}}.Picture()
	if string(image) != "a picture" || beside != any(File{Path: png}) || err != nil {
		t.Errorf("got %q beside %+v, %v", image, beside, err)
	}
	if _, _, err := (Screenshot{File{Path: png + "gone"}}).Picture(); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("without the file: %v", err)
	}
}

func TestAMalformedArgumentReachesNothing(t *testing.T) {
	for _, args := range []string{"window foot", "window -1", "color --format lab", "replay maybe", "region DP-1", "output DP-1 DP-2"} {
		fake := &fakeShell{}
		if got := fake.run(strings.Fields(args)...); got.Status != 2 || got.Out != "" || len(fake.calls) != 0 {
			t.Errorf("%s: %+v and called %q, want status 2 and no call", args, got, fake.calls)
		}
	}
}

// everything is each command but the watch, with what it needs.
func everything() []string {
	return []string{
		"region", "screen", "output", "window", "text", "qr", "color",
		"start", "stop", "toggle", "pause", "resume", "save-replay", "replay", "replay on", "replay off", "status",
	}
}

func TestEveryCommandReportsAFailure(t *testing.T) {
	for _, args := range append(everything(), "watch") {
		fake := &fakeShell{status: idle(), failure: errors.New("no encoder")}
		verb, _, _ := strings.Cut(args, " ")
		if got, want := fake.run(strings.Fields(args)...), failed(1, verb, "the fake service: no encoder"); got != want {
			t.Errorf("%s: got %+v, want %+v", args, got, want)
		}
	}
}

func TestTheReplayIsSetTwiceWithoutAFailure(t *testing.T) {
	for args, already := range map[string]error{"replay on": dbusx.ErrBusy, "replay off": dbusx.ErrNotFound} {
		fake := &fakeShell{failure: already}
		if got := fake.run(strings.Fields(args)...); got.Status != 0 || got.Out != strings.TrimPrefix(args, "replay ")+"\n" {
			t.Errorf("%s once more: %+v, want no failure", args, got)
		}
	}
	for args, other := range map[string]error{"replay on": dbusx.ErrNotFound, "replay off": dbusx.ErrBusy} {
		fake := &fakeShell{failure: other}
		if got := fake.run(strings.Fields(args)...); got.Status != 1 || got.Out != "" {
			t.Errorf("%s failing with %q: %+v, want a failure", args, other, got)
		}
	}
}

func TestOnlyWhatWaitsForThePersonOrAFileHasNoLimit(t *testing.T) {
	waits := []string{"region", "text", "qr", "color", "start", "stop", "toggle", "save-replay"}
	for _, args := range everything() {
		fake := &fakeShell{status: idle()}
		fake.run(strings.Fields(args)...)
		if want := slices.Contains(waits, args); fake.unlimited != want {
			t.Errorf("%s has no limit: %v, want %v", args, fake.unlimited, want)
		}
	}
}

func TestAnOutputAndAWindowAreCompleted(t *testing.T) {
	for verb, want := range map[string]string{"output": "DP-1\tLeft\nDP-2\nHDMI-A-1\n:4\n", "window": "42\tfoot ~\n:4\n"} {
		if got := clitest.Run(noun((&fakeShell{}).services()), "__complete", "capture", verb, ""); got.Out != want {
			t.Errorf("%s: got %q, want %q", verb, got.Out, want)
		}
	}
}

func TestAWatchPrintsOnlyChanges(t *testing.T) {
	grown := recording()
	grown.ReplayBytes++
	fake := &fakeShell{follows: []recorderipc.Status{idle(), recording(), grown, idle()}}
	const nothing = "idle\treplay\toff\n"
	if got, want := fake.run("watch"), done(nothing+"recording\t/v/a.mp4\treplay\tarmed\n"+nothing); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestOnATerminal(t *testing.T) {
	fake := &fakeShell{status: recording(), follows: []recorderipc.Status{idle(), recording()}}
	for _, verb := range []string{"status", "watch", "replay", "region"} {
		clitest.Golden(t, verb+".golden", clitest.Terminal.Run(noun(fake.services()), "capture", verb).Out)
	}
}
