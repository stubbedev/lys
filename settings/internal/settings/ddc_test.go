package settings

import (
	"testing"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

func TestI2CAccessCountsTheBusesThisUserMayOpen(t *testing.T) {
	files := newMemFiles(map[string]string{"/dev/i2c-0": "", "/dev/i2c-1": "", "/dev/tty0": ""})
	files.m["dev/i2c-1"].Mode = 0o400
	if got := (host{root: "/", files: files}).i2cAccess(); got != (i2cAccess{buses: 2, usable: 1}) {
		t.Errorf("access %+v, want 2 buses with 1 usable", got)
	}
	if got := (host{root: "/", files: newMemFiles(map[string]string{"/dev/tty0": ""})}).i2cAccess(); got != (i2cAccess{}) {
		t.Errorf("a system without /dev/i2c-* reads %+v", got)
	}
}

func TestTheExternalBrightnessSwitchSaysWhatItLacks(t *testing.T) {
	tr := locale.T()
	for _, tc := range []struct {
		access  i2cAccess
		on      bool
		words   string
		enabled bool
	}{
		{i2cAccess{}, false, tr.Get("settings-ddc-no-buses"), false},
		{i2cAccess{buses: 3}, false, tr.Get("settings-ddc-no-access"), false},
		{i2cAccess{buses: 3}, true, tr.Get("settings-ddc-no-access"), true},
		{i2cAccess{buses: 3, usable: 2}, false, tr.Get("settings-ddc-access", i18n.Int("n", 2)), true},
	} {
		yaml := "modules:\n  brightness:\n    enable-external: false\n"
		if tc.on {
			yaml = "modules:\n  brightness:\n    enable-external: true\n"
		}
		k := testKit(t, yaml)
		k.i2c = func() i2cAccess { return tc.access }
		c, ok := partAt[*ddcSwitch](fieldControl(k, k.store, pageRow(t, displaysID, "modules.brightness.enable-external")).widget())
		if !ok {
			t.Fatal("enable-external is a plain switch")
		}
		if c.status.Text() != tc.words {
			t.Errorf("%+v: the status reads %q, want %q", tc.access, c.status.Text(), tc.words)
		}
		if widget.IsEnabled(c.widget()) != tc.enabled {
			t.Errorf("%+v, on %v: the switch is enabled %v", tc.access, tc.on, widget.IsEnabled(c.widget()))
		}
	}
}

// The sentence saying what the I2C buses allow sat under the switch in
// the card's control column, as wide as it reads, so it squeezed the
// descriptions of External Monitors and Minimum Brightness to a cut two
// lines. It is the row's detail, under its text, and the control is a
// switch as wide as the page's others.
func TestTheI2CSentenceIsTheRowsDetail(t *testing.T) {
	win := laidOutPage(t, "", displaysID, 1664)
	ddc := partsIn[*ddcSwitch](win.page)
	if len(ddc) != 1 || !shown(ddc[0].status) {
		t.Fatalf("%d external brightness switches on Displays, the status shown %v", len(ddc), len(ddc) == 1 && shown(ddc[0].status))
	}
	if treetest.Contains(ddc[0].widget(), ddc[0].status) {
		t.Error("the status sits in the switch's control")
	}
	var other *widget.Switch
	for _, sw := range treetest.All[*widget.Switch](win.page) {
		if !treetest.Contains(ddc[0].widget(), sw) && shownIn(win.page, sw) {
			other = sw
			break
		}
	}
	if other == nil {
		t.Fatal("Displays shows no other switch")
	}
	if c, o := ddc[0].root.Bounds(), other.Bounds(); c.W != o.W || c.X != o.X {
		t.Errorf("the external brightness control spans %d..%d, a switch %d..%d", c.X, c.X+c.W, o.X, o.X+o.W)
	}
}
