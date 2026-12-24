package bar

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/service/bluetooth"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/desktop/styling"
)

func TestBluetoothLabel(t *testing.T) {
	// Disabled, none, one alias, count.
	if got := bluetoothLabel(bluetooth.Snapshot{Available: true}); got != shelllocale.T("bar-bluetooth-disabled") {
		t.Errorf("unpowered = %q, want Off", got)
	}
	if got := bluetoothLabel(bluetooth.Snapshot{}); got != shelllocale.T("bar-bluetooth-disabled") {
		t.Errorf("no adapter = %q, want Off", got)
	}
	if got := bluetoothLabel(bluetooth.Snapshot{Available: true, Enabled: true}); got != shelllocale.T("bar-bluetooth-disconnected") {
		t.Errorf("idle = %q, want Disconnected", got)
	}
	one := bluetooth.Snapshot{Available: true, Enabled: true, Connected: []string{"WH-1000XM5"}}
	if got := bluetoothLabel(one); got != "WH-1000XM5" {
		t.Errorf("one device = %q, want the alias", got)
	}
	many := bluetooth.Snapshot{Available: true, Enabled: true, Connected: []string{"a", "b"}}
	if got := bluetoothLabel(many); got != shelllocale.T("bar-bluetooth-connected-count", i18n.Int("count", 2)) {
		t.Errorf("two devices = %q, want the count", got)
	}
}

// btState builds a powered single-adapter state with the given
// connected aliases.
func btState(connected ...string) bluetooth.State {
	st := bluetooth.State{Available: true, Enabled: true, Primary: &bluetooth.Adapter{Powered: true}}
	for _, alias := range connected {
		st.Devices = append(st.Devices, bluetooth.Device{Alias: alias, Connected: true, Paired: true})
	}
	return st
}

// The label reads the alias or disconnected in label-color, idle or
// not.
func TestBluetoothModuleLabel(t *testing.T) {
	cfg := config.Defaults()
	style := computeStyle(cfg, styling.Default()).forModules()
	source := newFakeBluetooth(btState("Headset"))
	m := &bluetoothModule{
		ctx:    headless(t, ModuleContext{Config: cfg, Font: testFont(t), Clock: testWall(t), Style: &style}),
		source: source,
	}
	m.btn = newBarButton(m.ctx, m.icon, "")
	m.refresh()
	if got := m.btn.Label().Text(); got != "Headset" {
		t.Errorf("label = %q, want the alias", got)
	}
	if m.btn.Label().Color() != 0 {
		t.Errorf("connected ink = %#08x, want the stylesheet's", m.btn.Label().Color())
	}

	source.setState(btState())
	m.refresh()
	if got := m.btn.Label().Text(); got != shelllocale.T("bar-bluetooth-disconnected") {
		t.Errorf("idle label = %q", got)
	}
	if m.btn.Label().Color() != 0 {
		t.Errorf("idle ink = %#08x, want the stylesheet's", m.btn.Label().Color())
	}
}

// bluetoothIconNames drives a bluetooth module on cfg through connected,
// idle, searching and powered off, and returns the name its one icon
// widget shows at each.
func bluetoothIconNames(t *testing.T, cfg *config.Config) []string {
	t.Helper()
	style := computeStyle(cfg, styling.Default())
	source := newFakeBluetooth(btState("Headset"))
	m := &bluetoothModule{ctx: headless(t, ModuleContext{Config: cfg, Font: testFont(t), Clock: testWall(t), Style: &style}), source: source}
	m.icon = barview.Icon(cfg.Bluetooth.Icon())
	m.btn = newBarButton(m.ctx, m.icon, "")
	if m.icon == nil {
		t.Fatal("the bluetooth icon defaults on")
	}
	icon := m.icon
	searching := btState()
	searching.Primary.Discovering = true
	var names []string
	for _, st := range []bluetooth.State{btState("Headset"), btState(), searching, {Available: true, Primary: &bluetooth.Adapter{}}} {
		source.setState(st)
		m.refresh()
		if m.icon != icon {
			t.Fatal("the bluetooth module rebuilt its icon")
		}
		names = append(names, icon.Name())
	}
	return names
}

// Plain icons swap by state; the default animated icon stays the one
// name while its state follows.
func TestBluetoothStateIcon(t *testing.T) {
	b := plainIcons().Bluetooth
	want := []string{b.ConnectedIcon, b.DisconnectedIcon, b.SearchingIcon, b.DisabledIcon}
	if got := bluetoothIconNames(t, plainIcons()); !slices.Equal(got, want) {
		t.Errorf("plain icons show %q, want %q", got, want)
	}
	if got := bluetoothIconNames(t, config.Defaults()); slices.ContainsFunc(got, func(n string) bool { return n != config.BluetoothAnimatedIcon }) {
		t.Errorf("the default icon shows %q, want %s throughout", got, config.BluetoothAnimatedIcon)
	}
}

func TestNewBluetoothRequiresSource(t *testing.T) {
	cfg := config.Defaults()
	ctx := newTestContext(t, cfg)
	ctx.Bluetooth = nil
	if _, err := createOnHeadlessLoop(config.ModuleBluetooth, ctx); err == nil {
		t.Fatal("nil bluetooth source: want an error, got a module")
	}
}

func TestLoadFileAppliesBluetooth(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	content := "modules:\n  bluetooth:\n    label: never\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := config.LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if c.Bluetooth.Label != config.LabelNever {
		t.Errorf("config = %+v", c.Bluetooth)
	}
}
