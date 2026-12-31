package bar

import (
	"errors"
	"maps"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/service/bluetooth"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

func lateServiceNamed(t *testing.T, name string) lateService {
	t.Helper()
	i := slices.IndexFunc(lateServiceTable, func(s lateService) bool { return s.name == name })
	if i < 0 {
		t.Fatalf("%s is no late service", name)
	}
	return lateServiceTable[i]
}

// moduleBuilds counts the modules built, by name, and keeps the last of
// each with the generation it runs in.
type moduleBuilds struct {
	count  map[config.BarModule]int
	button map[config.BarModule]*barButton
	gen    map[config.BarModule]*mountGen
}

// factories build a plain button for each module, and none for one that
// absent holds.
func (b *moduleBuilds) factories(absent map[config.BarModule]bool, modules ...config.BarModule) map[config.BarModule]Factory {
	b.count, b.button, b.gen = map[config.BarModule]int{}, map[config.BarModule]*barButton{}, map[config.BarModule]*mountGen{}
	out := map[config.BarModule]Factory{}
	for _, module := range modules {
		out[module] = func(ctx ModuleContext) (Module, error) {
			b.count[module]++
			if absent[module] {
				return nil, errors.New("its service is not running")
			}
			b.button[module] = newBarButtonAround(ctx, widget.NewBox(widget.Row, 0, 0))
			b.gen[module] = ctx.gen
			return buttonModule{btn: b.button[module]}, nil
		}
	}
	return out
}

// shownModules names the modules of a row by the class of their boxes.
func shownModules(row *widget.Box, modules []config.BarModule) []config.BarModule {
	var out []config.BarModule
	for _, w := range row.Children() {
		for _, module := range modules {
			if widget.HasClass(w, string(module)) {
				out = append(out, module)
			}
		}
	}
	return out
}

// A late service builds its own module again, in its place in the bar;
// every other module stays the widget it was.
func TestALateServiceBuildsOnlyItsModulesAgain(t *testing.T) {
	group := []config.BarModule{config.ModuleNetwork, config.ModuleAudio, config.ModuleBluetooth, config.ModuleBattery, config.ModulePowerProfiles}
	for _, tc := range []struct {
		name   string
		absent bool
	}{{"started with the shell", false}, {"absent when the bar was built", true}} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := newTestContext(t, config.Defaults())
			absent := map[config.BarModule]bool{config.ModuleNetwork: tc.absent, config.ModuleBluetooth: tc.absent}
			builds := &moduleBuilds{}
			ctx.factories = builds.factories(absent, group...)
			rt := &barRuntime{ctx: ctx}
			host := &barHost{rt: rt}
			output := &app.Output{Name: "DP-1"}
			barCtx := host.context(output)
			items := make([]config.BarItem, len(group))
			for i, module := range group {
				items[i] = config.BarItem{Module: module}
			}
			row := widget.NewBox(widget.Row, 0, 0)
			appender := moduleAppender(barCtx)
			for _, item := range items {
				appender(row, item)
			}
			w := &barWindow{host: host, output: output, gen: barCtx.gen, late: barCtx.Late}
			was := maps.Clone(builds.button)
			wasGen := builds.gen[config.ModuleBluetooth]

			clear(absent)
			w.Renew(lateServiceNamed(t, bluetooth.BusName).modules)

			for _, module := range group {
				want := 1
				if module == config.ModuleBluetooth {
					want = 2
				} else if builds.button[module] != was[module] {
					t.Errorf("%s was replaced", module)
				}
				if got := builds.count[module]; got != want {
					t.Errorf("%s was built %d times, want %d", module, got, want)
				}
			}
			if !tc.absent && !wasGen.retiredNow() {
				t.Error("the replaced module still runs")
			}
			want := slices.Clone(group)
			if tc.absent {
				want = want[1:]
			}
			if got := shownModules(row, group); !slices.Equal(got, want) {
				t.Errorf("the row shows %v, want %v", got, want)
			}
			if !row.Visible() {
				t.Error("the row is hidden")
			}
			if tc.absent {
				w.Renew([]config.BarModule{config.ModuleNetwork})
				if got := shownModules(row, group); !slices.Equal(got, group) {
					t.Errorf("once the network came too the row shows %v, want %v", got, group)
				}
			}
			w.gen.retire()
			for _, module := range []config.BarModule{config.ModuleNetwork, config.ModuleBluetooth, config.ModuleAudio} {
				if !builds.gen[module].retiredNow() {
					t.Errorf("%s outlived its bar", module)
				}
			}
		})
	}
}

// A late client builds the dropdowns made around it again; the others
// keep their content and what it follows.
func TestALateClientBuildsOnlyItsDropdownsAgain(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	r := newDropdownRegistry(nil, ctx, ctx.Style)
	names := []config.Dropdown{config.DropdownBluetooth, config.DropdownDashboard, config.DropdownNetwork, config.DropdownCalendar}
	builds := map[config.Dropdown]int{}
	contents := map[config.Dropdown]*countingContent{}
	gens := map[config.Dropdown]*mountGen{}
	open := func() {
		for _, name := range names {
			builtDropdown(t, r, name, func(ctx ModuleContext) widget.Widget {
				builds[name]++
				contents[name] = &countingContent{Box: widget.NewBox(widget.Column, 0, 0)}
				gens[name] = ctx.gen
				return contents[name]
			})
		}
	}
	open()
	was, wasGens := maps.Clone(contents), maps.Clone(gens)
	service := lateServiceNamed(t, bluetooth.BusName)
	r.renew(ctx, service.dropdowns)
	open()
	for _, name := range names {
		again := slices.Contains(service.dropdowns, name)
		want := 1
		if again {
			want = 2
		}
		if builds[name] != want {
			t.Errorf("%s was built %d times, want %d", name, builds[name], want)
		}
		if closed := was[name].closed == 1; closed != again {
			t.Errorf("%s was released: %v, want %v", name, closed, again)
		}
		if ended := wasGens[name].retiredNow(); ended != again {
			t.Errorf("what %s follows ended: %v, want %v", name, ended, again)
		}
	}
	r.release()
	for _, name := range names {
		if !gens[name].retiredNow() {
			t.Errorf("%s follows on after the registry's release", name)
		}
	}
}
