package wallpaperipc_test

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/service/wallpaper/extract"
	"github.com/stubbedev/lys/desktop/service/wallpaper/wallpapermode"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/shell/service/wallpaper"
	"github.com/stubbedev/lys/shell/service/wallpaperipc"
)

type rig struct {
	bus    *dbustest.Bus
	svc    *wallpaper.Service
	client *wallpaperipc.Client
	dir    string
}

// serve is a shell with DP-1 and DP-2, and a directory of a.png and b.png.
func serve(t *testing.T) rig {
	t.Helper()
	r := rig{bus: dbustest.Start(t), dir: t.TempDir()}
	for _, name := range []string{"a.png", "b.png"} {
		if err := os.WriteFile(r.image(name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	r.svc = wallpaper.New(wallpaper.Options{Extractor: extract.Config{Tool: extract.None}})
	r.svc.AddOutput("DP-2")
	r.svc.AddOutput("DP-1")
	shellbustest.Serve(t, r.bus.Conn(t), wallpaperipc.NewDaemon(r.svc).Export)
	r.client = wallpaperipc.NewClient(r.bus.Conn(t))
	return r
}

func (r rig) image(name string) string { return filepath.Join(r.dir, name) }

func (r rig) state(t *testing.T) wallpaperipc.State {
	t.Helper()
	state, err := r.client.State(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return state
}

func filled(name, path string) wallpaperipc.OutputState {
	return wallpaperipc.OutputState{Name: name, Path: path, Fit: wallpapermode.FitFill}
}

func TestEveryChangeIsReadBackAndAnnouncedOnce(t *testing.T) {
	r := serve(t)
	a, b := r.image("a.png"), r.image("b.png")
	centered := filled("DP-1", a)
	centered.Fit = wallpapermode.FitCenter
	sequential := &wallpaperipc.Cycling{Directory: r.dir, Interval: 5 * time.Minute, Order: wallpapermode.CyclingSequential}
	announced, _ := dbusxtest.Signals(t, r.bus.Conn(t), 32, dbus.WithMatchObjectPath(wallpaperipc.Address.Path), dbus.WithMatchInterface(dbusx.PropertiesInterface))
	if got, want := r.state(t), (wallpaperipc.State{Outputs: []wallpaperipc.OutputState{filled("DP-1", ""), filled("DP-2", "")}}); !reflect.DeepEqual(got, want) {
		t.Fatalf("the state at the start = %+v, want %+v", got, want)
	}
	for _, tc := range []struct {
		what      string
		change    func(context.Context) error
		want      wallpaperipc.State
		announced []string
	}{
		{"an image on every output", func(ctx context.Context) error { return r.client.Set(ctx, "", a) }, wallpaperipc.State{Outputs: []wallpaperipc.OutputState{filled("DP-1", a), filled("DP-2", a)}}, []string{"Outputs"}},
		{"the same image", func(ctx context.Context) error { return r.client.Set(ctx, "", a) }, wallpaperipc.State{Outputs: []wallpaperipc.OutputState{filled("DP-1", a), filled("DP-2", a)}}, nil},
		{"an image on one output", func(ctx context.Context) error { return r.client.Set(ctx, "DP-2", b) }, wallpaperipc.State{Outputs: []wallpaperipc.OutputState{filled("DP-1", a), filled("DP-2", b)}}, []string{"Outputs"}},
		{"a fit", func(ctx context.Context) error { return r.client.SetFit(ctx, "DP-1", wallpapermode.FitCenter) }, wallpaperipc.State{Outputs: []wallpaperipc.OutputState{centered, filled("DP-2", b)}}, []string{"Outputs"}},
		{"the same fit", func(ctx context.Context) error { return r.client.SetFit(ctx, "DP-1", wallpapermode.FitCenter) }, wallpaperipc.State{Outputs: []wallpaperipc.OutputState{centered, filled("DP-2", b)}}, nil},
		{"every fit", func(ctx context.Context) error { return r.client.SetFit(ctx, "", wallpapermode.FitFill) }, wallpaperipc.State{Outputs: []wallpaperipc.OutputState{filled("DP-1", a), filled("DP-2", b)}}, []string{"Outputs"}},
		{"a preview", func(context.Context) error { return r.svc.Preview("", b) }, wallpaperipc.State{Outputs: []wallpaperipc.OutputState{filled("DP-1", a), filled("DP-2", b)}}, nil},
		{"a cycle", func(ctx context.Context) error {
			return r.client.StartCycling(ctx, r.dir, 5*time.Minute, wallpapermode.CyclingSequential)
		}, wallpaperipc.State{Outputs: []wallpaperipc.OutputState{filled("DP-1", a), filled("DP-2", a)}, Cycling: sequential}, []string{"Cycling", "Outputs"}},
		{"the next image", r.client.Next, wallpaperipc.State{Outputs: []wallpaperipc.OutputState{filled("DP-1", b), filled("DP-2", b)}, Cycling: sequential}, []string{"Outputs"}},
		{"the previous image", r.client.Previous, wallpaperipc.State{Outputs: []wallpaperipc.OutputState{filled("DP-1", a), filled("DP-2", a)}, Cycling: sequential}, []string{"Outputs"}},
		{"no cycle", r.client.StopCycling, wallpaperipc.State{Outputs: []wallpaperipc.OutputState{filled("DP-1", a), filled("DP-2", a)}}, []string{"Cycling"}},
		{"still no cycle", r.client.StopCycling, wallpaperipc.State{Outputs: []wallpaperipc.OutputState{filled("DP-1", a), filled("DP-2", a)}}, nil},
		{"a theming output", func(ctx context.Context) error { return r.client.SetThemingOutput(ctx, "DP-2") }, wallpaperipc.State{Outputs: []wallpaperipc.OutputState{filled("DP-1", a), filled("DP-2", a)}, ThemingOutput: "DP-2"}, []string{"ThemingOutput"}},
		{"the same theming output", func(ctx context.Context) error { return r.client.SetThemingOutput(ctx, "DP-2") }, wallpaperipc.State{Outputs: []wallpaperipc.OutputState{filled("DP-1", a), filled("DP-2", a)}, ThemingOutput: "DP-2"}, nil},
		{"the default theming output", func(ctx context.Context) error { return r.client.SetThemingOutput(ctx, "") }, wallpaperipc.State{Outputs: []wallpaperipc.OutputState{filled("DP-1", a), filled("DP-2", a)}}, []string{"ThemingOutput"}},
	} {
		if err := tc.change(t.Context()); err != nil {
			t.Fatalf("%s: %v", tc.what, err)
		}
		if got := r.state(t); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("the state after %s = %+v, want %+v", tc.what, got, tc.want)
		}
		var names []string
		for len(names) < len(tc.announced) {
			var changed dbusx.ChangedProperties
			if err := dbus.Store(waittest.For(t, announced, "the announcement of "+tc.what).Body, &changed.Interface, &changed.Changed, &changed.Invalidated); err != nil {
				t.Fatal(err)
			}
			names = append(names, slices.Collect(maps.Keys(changed.Changed))...)
		}
		if slices.Sort(names); !slices.Equal(names, tc.announced) {
			t.Errorf("%s announced %q, want %q", tc.what, names, tc.announced)
		}
	}
}

func TestOutputsComeAndGoWithTheScreens(t *testing.T) {
	r := serve(t)
	followed := dbusxtest.Following(t, r.client.Follow)
	waittest.For(t, followed, "the state at the start")
	r.svc.AddOutput("HDMI-1")
	if got := waittest.For(t, followed, "the state with a third output"); len(got.Outputs) != 3 || got.Outputs[2] != filled("HDMI-1", "") {
		t.Errorf("with a third output: %+v", got)
	}
	r.svc.RemoveOutput("DP-1")
	if got := waittest.For(t, followed, "the state without the first output"); len(got.Outputs) != 2 || got.Outputs[0] != filled("DP-2", "") {
		t.Errorf("without DP-1: %+v", got)
	}
}

func TestWhatCannotBeDoneIsRefusedAndChangesNothing(t *testing.T) {
	r := serve(t)
	a := r.image("a.png")
	before := r.state(t)
	empty := t.TempDir()
	for _, tc := range []struct {
		what string
		do   func(context.Context) error
		is   error
		why  string
	}{
		{"an unknown output", func(ctx context.Context) error { return r.client.Set(ctx, "HDMI-1", a) }, dbusx.ErrNotFound, `no output is called "HDMI-1"`},
		{"a missing file", func(ctx context.Context) error { return r.client.Set(ctx, "", "/nonexistent.png") }, dbusx.ErrNotFound, "image not found: /nonexistent.png"},
		{"a relative path", func(ctx context.Context) error { return r.client.Set(ctx, "", "a.png") }, dbusx.ErrInvalidArgs, `"a.png" is not an absolute path`},
		{"the fit of an unknown output", func(ctx context.Context) error { return r.client.SetFit(ctx, "HDMI-1", wallpapermode.FitFit) }, dbusx.ErrNotFound, `no output is called "HDMI-1"`},
		{"an unknown fit", func(ctx context.Context) error { return r.client.SetFit(ctx, "", "tile") }, dbusx.ErrInvalidArgs, `the fit mode "tile" is not one of fill, fit, center, stretch`},
		{"an unknown order", func(ctx context.Context) error { return r.client.StartCycling(ctx, r.dir, time.Minute, "random") }, dbusx.ErrInvalidArgs, `the cycling order "random" is not one of sequential, shuffle`},
		{"no interval", func(ctx context.Context) error {
			return r.client.StartCycling(ctx, r.dir, 0, wallpapermode.CyclingShuffle)
		}, dbusx.ErrInvalidArgs, "the wallpapers cannot change every 0 seconds"},
		{"half a second", func(ctx context.Context) error {
			return r.client.StartCycling(ctx, r.dir, 1500*time.Millisecond, wallpapermode.CyclingShuffle)
		}, dbusx.ErrInvalidArgs, "the interval 1.5s is not a number of whole seconds"},
		{"a relative directory", func(ctx context.Context) error {
			return r.client.StartCycling(ctx, "walls", time.Minute, wallpapermode.CyclingShuffle)
		}, dbusx.ErrInvalidArgs, `"walls" is not an absolute path`},
		{"a missing directory", func(ctx context.Context) error {
			return r.client.StartCycling(ctx, "/nonexistent", time.Minute, wallpapermode.CyclingShuffle)
		}, dbusx.ErrNotFound, "directory not found: /nonexistent"},
		{"an empty directory", func(ctx context.Context) error {
			return r.client.StartCycling(ctx, empty, time.Minute, wallpapermode.CyclingShuffle)
		}, dbusx.ErrNotFound, "no images found in directory: " + empty},
		{"next without a cycle", r.client.Next, dbusx.ErrNotFound, "no wallpapers are cycling"},
		{"previous without a cycle", r.client.Previous, dbusx.ErrNotFound, "no wallpapers are cycling"},
		{"an unknown theming output", func(ctx context.Context) error { return r.client.SetThemingOutput(ctx, "HDMI-1") }, dbusx.ErrNotFound, `no output is called "HDMI-1"`},
	} {
		if err := tc.do(t.Context()); !errors.Is(err, tc.is) || !strings.Contains(err.Error(), tc.why) {
			t.Errorf("%s = %v, want %v saying %s", tc.what, err, tc.is, tc.why)
		}
	}
	if got := r.state(t); !reflect.DeepEqual(got, before) {
		t.Errorf("the refused calls left %+v, want %+v", got, before)
	}
}

func TestEveryOutputWithNoneConnectedIsNoError(t *testing.T) {
	r := serve(t)
	r.svc.RemoveOutput("DP-1")
	r.svc.RemoveOutput("DP-2")
	if err := r.client.Set(t.Context(), "", r.image("a.png")); err != nil {
		t.Errorf("an image on no outputs = %v", err)
	}
	r.svc.AddOutput("DP-1")
	if got := r.svc.State().Outputs; !slices.Equal(got, []wallpaperipc.OutputState{filled("DP-1", "")}) {
		t.Errorf("an output plugged in later shows %+v, want nothing kept for it", got)
	}
}

func TestAnUnpluggedThemingOutputOfTheConfigurationIsTold(t *testing.T) {
	r := serve(t)
	followed := dbusxtest.Following(t, r.client.Follow)
	waittest.For(t, followed, "the state at the start")
	r.svc.SetThemingOutput("HDMI-1")
	if got := waittest.For(t, followed, "the new theming output").ThemingOutput; got != "HDMI-1" {
		t.Errorf("the theming output = %q, want HDMI-1", got)
	}
}

func TestAnExtractionIsAnnounced(t *testing.T) {
	r := serve(t)
	signals, _ := dbusxtest.Signals(t, r.bus.Conn(t), 4, dbus.WithMatchInterface(wallpaperipc.Interface), dbus.WithMatchMember("ColorsExtracted"))
	if err := r.client.ExtractColors(t.Context()); err != nil {
		t.Fatal(err)
	}
	if sig := waittest.For(t, signals, "ColorsExtracted after ExtractColors"); sig.Path != wallpaperipc.Address.Path {
		t.Errorf("signal path = %v", sig.Path)
	}
}

func TestOnlyAChangeOfTheWallpaperStartsTheShell(t *testing.T) {
	service, started := dbustest.Unstartable(t, wallpaperipc.Address.Name)
	client := wallpaperipc.NewClient(dbustest.Start(t, service).Conn(t))
	if got, err := client.State(t.Context()); !errors.Is(err, dbusx.ErrNotRunning) || !reflect.DeepEqual(got, wallpaperipc.State{}) {
		t.Errorf("the state with no shell = %+v, %v; want ErrNotRunning", got, err)
	}
	failures := make(chan error, 1)
	watch, err := client.Follow(t.Context(), func(state wallpaperipc.State) { t.Errorf("followed %+v without a shell", state) }, func(err error) { failures <- err })
	if err != nil {
		t.Fatal(err)
	}
	if err := waittest.For(t, failures, "following without a shell to fail"); !errors.Is(err, dbusx.ErrNotRunning) {
		t.Errorf("following with no shell = %v, want ErrNotRunning", err)
	}
	if err := watch.Stop(); err != nil {
		t.Error(err)
	}
	if started() {
		t.Fatal("asking what is set started the shell")
	}
	if err := client.Next(t.Context()); err == nil {
		t.Error("a change succeeded with a shell that failed to start")
	}
	if !started() {
		t.Error("a change did not start the shell")
	}
}

func TestTheInterfaceIsTheContract(t *testing.T) {
	r := serve(t)
	obj := r.bus.Conn(t).Object(wallpaperipc.Address.Name, wallpaperipc.Address.Path)
	var xml string
	if err := obj.Call(dbusx.IntrospectableInterface+".Introspect", 0).Store(&xml); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`name="Outputs" type="a(sss)" access="read"`, `name="Cycling" type="(bsus)" access="read"`, `name="ThemingOutput" type="s" access="read"`,
		`name="Set"`, `name="SetFit"`, `name="StartCycling"`, `name="StopCycling"`, `name="Next"`, `name="Previous"`, `name="SetThemingOutput"`, `name="ExtractColors"`, `name="ColorsExtracted"`,
	} {
		if !strings.Contains(xml, want) {
			t.Errorf("the introspection lacks %s:\n%s", want, xml)
		}
	}
	for _, gone := range []string{"Monitor", "GetFitMode", "GetIsCycling", "IsCycling"} {
		if strings.Contains(xml, gone) {
			t.Errorf("the introspection still has %s:\n%s", gone, xml)
		}
	}
	if err := obj.SetProperty(wallpaperipc.Interface+".ThemingOutput", dbus.MakeVariant("DP-1")); err == nil {
		t.Error("a read-only property accepted a write")
	}
}
