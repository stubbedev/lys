package bar

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

// published is a config a test publishes changes of.
type published struct {
	journal config.Journal
	cfg     *config.Config
}

func (p *published) Config() *config.Config { return p.cfg }
func (p *published) Changes() config.Cursor { return p.journal.Cursor() }

func (p *published) publish(paths ...string) {
	p.cfg = config.Defaults()
	p.journal.Add(config.ChangesOf(paths...))
}

func TestReloadQueueAppliesABurstOnceWithAllThatChanged(t *testing.T) {
	source := &published{cfg: config.Defaults()}
	var queued []func()
	var next *config.Config
	var changed config.Changes
	applies := 0
	q := newReloadQueue(source.cfg, source, func(fn func()) { queued = append(queued, fn) }, func(cfg *config.Config, c config.Changes) {
		next, changed = cfg, c
		applies++
	})
	flush := func(wantApplies int, touched, untouched []string) {
		t.Helper()
		for _, fn := range queued {
			fn()
		}
		if len(queued) != 1 || applies != wantApplies || next != source.cfg {
			t.Fatalf("%d flushes queued and %d applies, the latest %v; want one and %d", len(queued), applies, next == source.cfg, wantApplies)
		}
		queued = nil
		for _, path := range touched {
			if !changed.Touch(path) {
				t.Errorf("the apply does not know that %s changed", path)
			}
		}
		for _, path := range untouched {
			if changed.Touch(path) {
				t.Errorf("the apply has %s changed", path)
			}
		}
	}
	for _, path := range []string{"dock.edge", "bar.scale", "osd.enabled"} {
		source.publish(path)
		q.push()
	}
	flush(1, []string{"dock", "bar.scale", "osd"}, []string{"styling", "bar.padding"})
	source.publish("styling.scale")
	q.push()
	flush(2, []string{"styling"}, []string{"dock", "bar", "osd"})
	q.push()
	flush(2, nil, nil)
}

// What was published before the queue was there touches everything.
func TestReloadQueueCatchesUpWithWhatItDidNotSee(t *testing.T) {
	source := &published{cfg: config.Defaults()}
	source.publish("dock.edge")
	var changed config.Changes
	q := newReloadQueue(config.Defaults(), source, func(fn func()) { fn() }, func(_ *config.Config, c config.Changes) { changed = c })
	q.push()
	if !changed.Touch("dock.edge") || !changed.Touch("styling") {
		t.Error("the first apply leaves out what changed before it")
	}
	source.publish("bar.scale")
	q.push()
	if changed.Touch("styling") {
		t.Error("the second apply has everything changed again")
	}
}

// otherValue gives v, a setting, another value than it has, whatever its type
// takes: zero, or for what is that already something else.
func otherValue(v reflect.Value) {
	if written, ok := reflect.TypeAssert[interface{ UnmarshalConfig(v any) error }](v.Addr()); ok {
		was := reflect.New(v.Type()).Elem()
		was.Set(v)
		for _, other := range []any{"10s", int64(5), "Europe/Copenhagen", "https://other.example", map[string]any{"name": "Other", "latitude": 55.6, "longitude": 12.5}} {
			if written.UnmarshalConfig(other) == nil && !reflect.DeepEqual(was.Interface(), v.Interface()) {
				return
			}
			v.Set(was)
		}
	}
	switch {
	case !v.IsZero():
		v.SetZero()
	case v.Kind() == reflect.Bool:
		v.SetBool(true)
	case v.CanInt():
		v.SetInt(1)
	case v.CanUint():
		v.SetUint(1)
	case v.CanFloat():
		v.SetFloat(0.5)
	case v.Kind() == reflect.String:
		v.SetString("other")
	case v.Kind() == reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 1, 1))
	case v.Kind() == reflect.Map:
		v.Set(reflect.MakeMap(v.Type()))
	case v.Kind() == reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
	case v.Kind() == reflect.Struct:
		for i := range v.NumField() {
			if v.Type().Field(i).IsExported() {
				otherValue(v.Field(i))
				return
			}
		}
	}
}

// otherConfig is the defaults with another value at each of paths.
func otherConfig(t *testing.T, paths []string) *config.Config {
	t.Helper()
	cfg := config.Defaults()
	left := map[string]bool{}
	for _, path := range paths {
		left[path] = true
	}
	var walk func(v reflect.Value, prefix string)
	walk = func(v reflect.Value, prefix string) {
		for i := range v.NumField() {
			key, options, _ := strings.Cut(v.Type().Field(i).Tag.Get("cfg"), ",")
			field, path := v.Field(i), strings.TrimPrefix(prefix+"."+key, ".")
			below := func(leaf string) bool { return strings.HasPrefix(leaf, path+".") }
			switch {
			case options == "inline":
				walk(field, prefix)
			case left[path]:
				was := reflect.New(field.Type()).Elem()
				was.Set(field)
				if otherValue(field); !reflect.DeepEqual(was.Interface(), field.Interface()) {
					delete(left, path)
				}
			case field.Kind() == reflect.Struct && slices.ContainsFunc(paths, below):
				walk(field, path)
			}
		}
	}
	walk(reflect.ValueOf(cfg).Elem(), "")
	if len(left) > 0 {
		t.Fatalf("no other value for %v", slices.Sorted(maps.Keys(left)))
	}
	return cfg
}

// builtLook is what root shows: its widgets with their classes, words and
// icons, where they lie, and what they paint.
func builtLook(root widget.Widget) string {
	const w, h = 1200, 900
	widget.SizeWithin(root, widget.Size{W: w, H: h})
	root.Arrange(render.Rect{W: w, H: h})
	var b strings.Builder
	b.WriteString(widget.DumpTree(root, nil))
	treetest.Walk(root, func(w widget.Widget) {
		switch w := w.(type) {
		case *widget.Label:
			fmt.Fprintln(&b, w.Text())
		case *widget.Icon:
			fmt.Fprintln(&b, w.Name())
		}
		if classed, ok := w.(interface{ Classes() []string }); ok {
			fmt.Fprintln(&b, classed.Classes())
		}
	})
	data := make([]byte, render.Stride(w)*h)
	root.Paint(render.New(data, render.Stride(w), w, h))
	b.Write(data)
	return b.String()
}

// Another value of a setting that a surface is not rebuilt for leaves it as
// it is.
func TestEverySettingASurfaceShowsRebuildsIt(t *testing.T) {
	for _, surface := range []struct {
		name  string
		from  settings
		build func(t *testing.T, cfg *config.Config) string
	}{
		{"dock", dockSettings, func(t *testing.T, cfg *config.Config) string {
			ctx := newTestContext(t, cfg)
			layout, shows := dockFor(cfg, "DP-1")
			r := newDockRigIn(t, ctx, layout, &fakeWindow{appID: "firefox", outputs: []string{"DP-1"}}, &fakeWindow{appID: "foot", outputs: []string{"DP-1"}})
			return fmt.Sprint(shows, r.d.zoom, builtLook(r.d.surface))
		}},
		{"widgets on the wallpaper", dayWidgetsSettings, func(t *testing.T, cfg *config.Config) string {
			ctx := calendarContext(t, marchStore(t))
			ctx.Config, ctx.Clock = cfg, fakeWallAt(march10)
			layout, shows := dayWidgetsFor(cfg, "DP-1")
			w := newDayWidgets(ctx, []config.WallpaperWidget{config.WallpaperAgenda, config.WallpaperTodos}, func() today { return todayOf(ctx) })
			w.show(w.read())
			return fmt.Sprint(shows, layout, placeOf(cfg, layout), builtLook(w))
		}},
	} {
		t.Run(surface.name, func(t *testing.T) {
			unread := slices.DeleteFunc(config.LeafPaths(), func(path string) bool { return surface.from.touchedBy(config.ChangesOf(path)) })
			want := surface.build(t, config.Defaults())
			if surface.build(t, otherConfig(t, unread)) == want {
				return
			}
			for _, path := range unread {
				if surface.build(t, otherConfig(t, []string{path})) != want {
					t.Errorf("%s changes how it looks, and does not rebuild it", path)
				}
			}
		})
	}
}

func TestTheSettingsOfTheSurfacesAreSettings(t *testing.T) {
	leaves := config.LeafPaths()
	for name, from := range map[string]settings{"besideBars": besideBars, "dockSettings": dockSettings, "dayWidgetsSettings": dayWidgetsSettings} {
		for _, path := range from {
			if !slices.ContainsFunc(leaves, config.ChangesOf(path).Touch) {
				t.Errorf("%s names %s, which the config does not have", name, path)
			}
		}
	}
}

// A bar and a dropdown keep the config they were built from, so what they read
// of it is to rebuild them.
func TestTheBarsReadNothingTheyAreNotRebuiltFor(t *testing.T) {
	sections := map[string]string{}
	for field := range reflect.TypeFor[config.Config]().Fields() {
		key, _, _ := strings.Cut(field.Tag.Get("cfg"), ",")
		if slices.Contains(besideBars, key) {
			sections[field.Name] = key
		}
	}
	// followed are the reads of what is no bar's, or is followed in place.
	followed := map[string][]string{"dock.go": {"launcher"}, "dropdown_size.go": {"dropdowns"}}
	files, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if !strings.HasSuffix(f.Name(), ".go") || strings.HasSuffix(f.Name(), "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), f.Name(), nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(parsed, func(n ast.Node) bool {
			read, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			of, ok := read.X.(*ast.SelectorExpr)
			section := sections[read.Sel.Name]
			if ok && of.Sel.Name == "Config" && section != "" && !slices.Contains(followed[f.Name()], section) {
				t.Errorf("%s reads %s of the config a surface keeps, and besideBars has it that no bar does", f.Name(), section)
			}
			return true
		})
	}
}

func TestTheBarsAreRebuiltForWhatTheyShow(t *testing.T) {
	for _, c := range []struct {
		path                    string
		bars, dock, day, styled bool
	}{
		{"modules.recorder.microphone", false, false, false, false},
		{"modules.recorder.webcam-x", false, false, false, false},
		{"modules.recorder.icon-idle", true, false, false, false},
		{"launcher.emoji.skin-tone", false, false, false, false},
		{"launcher.terminal", false, true, false, false},
		{"modules.nightlight.temperature", false, false, false, false},
		{"modules.nightlight.gamma", true, false, false, false},
		{"dropdowns.audio", false, false, false, false},
		{"dock.pinned", false, true, false, false},
		{"wallpaper.widgets.show", false, false, true, false},
		{"modules.clock.format", true, false, true, false},
		{"bar.location", true, false, false, false},
		{"bar.scale", true, true, false, false},
		{"osd.enabled", false, false, false, false},
		{"idle.lock", false, false, false, false},
		{"styling.high-contrast", false, true, true, true},
		{"styling.reduce-transparency", false, true, true, true},
		{"styling.scale", true, true, true, false},
	} {
		if !slices.ContainsFunc(config.LeafPaths(), config.ChangesOf(c.path).Touch) {
			t.Errorf("the config has no %s", c.path)
		}
		changed := config.ChangesOf(c.path)
		got := [...]bool{barSettings().touchedBy(changed), dockSettings.touchedBy(changed), dayWidgetsSettings.touchedBy(changed), accessibilitySettings.touchedBy(changed)}
		if want := [...]bool{c.bars, c.dock, c.day, c.styled}; got != want {
			t.Errorf("%s rebuilds the bars, the dock and the widgets on the wallpaper, or restyles the bars: %v, want %v", c.path, got, want)
		}
	}
}

// What a surface runs ends with it alone: the bars mounted again leave the dock
// its own.
func TestASurfaceOutlivesTheMountOfTheBars(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	rt := &barRuntime{ctx: ctx}
	output := &app.Output{Name: "DP-1"}
	dock, bar := rt.on(output), rt.on(output)
	t.Cleanup(dock.gen.retire)
	rt.ctx.gen.retire()
	bar.gen.retire()
	ran := map[string]bool{}
	dock.Invoke(func() { ran["dock"] = true })
	bar.Invoke(func() { ran["bar"] = true })
	doOnLoopOf(ctx, func() {})
	if !ran["dock"] || ran["bar"] || dock.Connector != "DP-1" {
		t.Errorf("after the bars went %v ran", ran)
	}
}
