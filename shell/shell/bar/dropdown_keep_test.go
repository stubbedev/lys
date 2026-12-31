package bar

import (
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/ui/widget"
)

func TestAReloadOfTheRecorderCaptureSettingsKeepsTheOpenDropdowns(t *testing.T) {
	cfg := config.Defaults()
	ctx := newTestContext(t, cfg)
	r := newDropdownRegistry(nil, ctx, ctx.Style)
	content := &countingContent{Box: widget.NewBox(widget.Column, 0, 0)}
	builds := 0
	build := func(ModuleContext) widget.Widget { builds++; return content }
	first := builtDropdown(t, r, config.DropdownRecorder, build)
	generation := r.ctx.gen

	capture := config.Defaults()
	capture.Recorder.Microphone = !cfg.Recorder.Microphone
	capture.Recorder.WebcamX = 40
	r.setConfig(capture)
	if builtDropdown(t, r, config.DropdownRecorder, build) != first || builds != 1 || content.closed != 0 {
		t.Fatalf("a capture-only reload rebuilt the dropdown: %d builds, %d releases", builds, content.closed)
	}
	if generation.retiredNow() {
		t.Error("a capture-only reload ended what the dropdown follows")
	}
	if r.cfg != capture || r.ctx.Config != capture {
		t.Error("the next open does not read the new snapshot")
	}

	moved := config.Defaults()
	moved.Bar.Location = config.LocationBottom
	reloadBars(r, moved)
	if content.closed != 1 || !generation.retiredNow() {
		t.Fatalf("a bar change released %d times, generation retired %v; want once, retired", content.closed, generation.retiredNow())
	}
	builtDropdown(t, r, config.DropdownRecorder, build)
	if builds != 2 {
		t.Errorf("after a bar change %d builds, want the dropdown built again", builds)
	}
}

func TestARemountKeepsTheDropdownsWhoseInputsStayed(t *testing.T) {
	r, q := prebuildingRegistry(t, clockOnly())
	r.attachHost("DP-1", fakeHost{}, widget.Size{W: 1600, H: 1000})
	r.barPresented()
	r.setAnchor(config.ModuleDashboard, "DP-1", widget.NewBox(widget.Column, 0, 0))
	q.drain()
	calendar := r.instances[config.DropdownCalendar]
	if calendar.content == nil {
		t.Fatal("the calendar was not built ahead")
	}
	instances := r.ctx.gen

	bars := r.ctx
	bars.gen = newMountGen()
	r.remount(bars)
	if len(r.hosts) != 0 || len(r.anchors) != 0 {
		t.Errorf("the old bars' %d hosts and the anchors of %d modules stayed", len(r.hosts), len(r.anchors))
	}
	if r.ctx.gen != instances {
		t.Error("the dropdowns took the bars' generation")
	}
	bars.gen.retire()
	if instances.retiredNow() {
		t.Error("retiring the bars ended the dropdowns")
	}
	r.attachHost("DP-1", fakeHost{}, widget.Size{W: 1600, H: 1000})
	q.drain()
	if r.instances[config.DropdownCalendar] != calendar {
		t.Fatal("a remount with the same config and style built the calendar again")
	}
	allocs := testbuild.AllocsPerRun(20, func() { r.instance(config.DropdownCalendar, r.builders[config.DropdownCalendar]) })
	if allocs > 1 {
		t.Errorf("a first open after a remount allocates %v", allocs)
	}
}

func TestARemountWithANewStyleBuildsTheDropdownsAgainAhead(t *testing.T) {
	r, q := prebuildingRegistry(t, clockOnly())
	r.attachHost("DP-1", fakeHost{}, widget.Size{W: 1600, H: 1000})
	r.barPresented()
	q.drain()
	calendar := r.instances[config.DropdownCalendar]
	instances := r.ctx.gen

	r.style.labelPx++
	r.remount(r.ctx)
	if !instances.retiredNow() || len(r.instances) != 0 {
		t.Fatalf("a new style kept %d instances, generation retired %v", len(r.instances), instances.retiredNow())
	}
	r.attachHost("DP-1", fakeHost{}, widget.Size{W: 1600, H: 1000})
	q.drain()
	rebuilt := r.instances[config.DropdownCalendar]
	if rebuilt.content == nil || rebuilt == calendar {
		t.Fatal("the calendar was not built again ahead in the new style")
	}
	allocs := testbuild.AllocsPerRun(20, func() {
		if inst, _ := r.instance(config.DropdownCalendar, r.builders[config.DropdownCalendar]); inst != rebuilt {
			t.Fatal("the open built the calendar again")
		}
	})
	if allocs > 1 {
		t.Errorf("a first open after a restyle allocates %v", allocs)
	}
}

// reloadBars has r follow a reload that rebuilds the bars for cfg.
func reloadBars(r *dropdownRegistry, cfg *config.Config) {
	r.release()
	ctx := r.ctx
	ctx.Config = cfg
	r.remount(ctx)
}
