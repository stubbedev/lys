package bar

import (
	"errors"
	"reflect"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/shell/service/widgetipc"
)

func TestCustomUpdatesDispatch(t *testing.T) {
	cfg := config.Defaults()
	// A custom module with no command: it exists purely for pushes.
	def := config.CustomModuleDefinition{Id: "pushed", LabelShow: true, Format: "{{ text }}"}
	cfg.Custom = append(cfg.Custom, def)
	ctx := newTestContext(t, cfg)
	ctx.CustomUpdates = newCustomUpdates()
	upd := ctx.CustomUpdates

	// Build the module the way newCustom would, minus the loop.
	m := newCustomModule(ctx, def)
	m.btn = newBarButton(ctx, nil, "")
	upd.register(m)

	upd.dispatch("pushed", `{"text":"pushed-payload"}`)
	if got := m.btn.Label().Text(); got != "pushed-payload" {
		t.Errorf("label = %q, want pushed-payload", got)
	}
	// Plain output replaces the whole label through {{ output }}.
	def2 := def
	def2.Id = "raw"
	def2.Format = "{{ output }}"
	m2 := newCustomModule(ctx, def2)
	m2.btn = newBarButton(ctx, nil, "")
	upd.register(m2)
	upd.dispatch("raw", "plain text")
	if got := m2.btn.Label().Text(); got != "plain text" {
		t.Errorf("label = %q", got)
	}
	// Stop unregisters.
	m.Stop()
	upd.dispatch("pushed", `{"text":"after-stop"}`)
	if got := m.btn.Label().Text(); got != "pushed-payload" {
		t.Errorf("a stopped module still received pushes: %q", got)
	}
}

func TestWidget1UpdatesOnlyConfiguredWidgets(t *testing.T) {
	cfg := config.Defaults()
	def := config.CustomModuleDefinition{Id: "gpu", LabelShow: true, Format: "{{ output }}"}
	cfg.Custom = append(cfg.Custom, def)
	ctx := newTestContext(t, cfg)
	ctx.CustomUpdates = newCustomUpdates()
	control := widgetControl{updates: ctx.CustomUpdates, config: func() *config.Config { return cfg }}
	if err := control.Update("ghost", "1"); !errors.Is(err, dbusx.ErrNotFound) {
		t.Errorf("an unknown widget: %v, want %v", err, dbusx.ErrNotFound)
	}
	if err := control.Update("gpu", "72"); err != nil {
		t.Fatal(err)
	}
	m := newCustomModule(ctx, def)
	m.btn = newBarButton(ctx, nil, "")
	if last, ok := ctx.CustomUpdates.register(m); !ok || last != "72" {
		t.Errorf("a widget built after its update starts from %q, %v", last, ok)
	}
	if err := control.Update("gpu", "80"); err != nil {
		t.Fatal(err)
	}
	if got := m.btn.Label().Text(); got != "80" {
		t.Errorf("the widget shows %q, want 80", got)
	}
}

func TestWidget1TellsWhatTheSettingsHave(t *testing.T) {
	cfg := config.Defaults()
	if got := widgetsConfigured(cfg); len(got.Widgets)+len(got.Presets) != 0 {
		t.Errorf("the defaults have %+v", got)
	}
	cfg.Custom = []config.CustomModuleDefinition{{Id: "gpu"}, {Id: "load"}}
	cfg.Osd.Presets = []config.ToastPreset{{ID: "saved", Label: new("Saved"), Icon: new(symbolic.Check)}, {ID: "bare"}}
	want := widgetipc.Configured{
		Widgets: []string{"gpu", "load"},
		Presets: []widgetipc.Preset{{ID: "saved", Label: "Saved", Icon: symbolic.Check}, {ID: "bare"}},
	}
	if got := widgetsConfigured(cfg); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestWidget1RefusesAToastOfAnUnknownPreset(t *testing.T) {
	control := widgetControl{config: config.Defaults}
	if err := control.ShowToast(widgetipc.Toast{Preset: "nope", Label: "x"}); !errors.Is(err, dbusx.ErrNotFound) {
		t.Errorf("an unknown preset: %v, want %v", err, dbusx.ErrNotFound)
	}
}
