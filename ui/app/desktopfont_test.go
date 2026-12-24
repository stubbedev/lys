package app

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/portalrequest"
	"github.com/stubbedev/lys/lib/portalsettings"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/ui/anim"
)

// fontPortal answers the two interface keys DesktopFontSize reads.
type fontPortal struct{ font, scale *dbus.Variant }

func (p fontPortal) ReadAll(namespaces []string) (map[string]map[string]dbus.Variant, *dbus.Error) {
	keys := map[string]dbus.Variant{}
	if p.font != nil {
		keys[portalsettings.FontNameKey] = *p.font
	}
	if p.scale != nil {
		keys[portalsettings.TextScaleKey] = *p.scale
	}
	return map[string]map[string]dbus.Variant{portalsettings.GNOMEInterfaceNamespace: keys}, nil
}

// desktopFontApp is an Application whose portal is p on a private bus,
// with settings.ini holding ini.
func desktopFontApp(t *testing.T, p fontPortal, ini string) *Application {
	t.Helper()
	home := t.TempDir()
	env := mapEnv(map[string]string{xdg.ConfigDirsEnv: t.TempDir(), xdg.ConfigHomeEnv: home})
	if ini != "" {
		path := filepath.Join(home, "gtk-4.0", "settings.ini")
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(ini), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	bus := dbustest.Start(t)
	portalConn := bus.Conn(t)
	if err := portalConn.Export(p, portalrequest.Path, portalsettings.Interface); err != nil {
		t.Fatal(err)
	}
	if _, err := portalConn.RequestName(portalrequest.Name, dbus.NameFlagDoNotQueue); err != nil {
		t.Fatal(err)
	}
	m := portalsettings.NewOn(bus.Conn(t))
	t.Cleanup(m.Close)
	return &Application{anim: anim.NewClock(time.Now), portal: m, env: env}
}

func variant(v any) *dbus.Variant {
	out := dbus.MakeVariant(v)
	return &out
}

func TestDesktopFontSizeIsGTKsRem(t *testing.T) {
	for _, tc := range []struct {
		name   string
		portal fontPortal
		ini    string
		want   float64
	}{
		{"the portal's font at its text scale", fontPortal{font: variant("Adwaita Sans 11"), scale: variant(1.5)}, "[Settings]\ngtk-font-name=Cantarell 20\n", 11 * 144.0 / 72},
		{"settings.ini when the portal has no font", fontPortal{}, "[Settings]\ngtk-font-name=Cantarell 12\ngtk-xft-dpi=122880\n", 12 * 120.0 / 72},
		{"GTK's Sans 10 when nothing sets one", fontPortal{}, "", 10 * 96.0 / 72},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := desktopFontApp(t, tc.portal, tc.ini)
			if got := a.DesktopFontSize(); math.Abs(got-tc.want) > 1e-9 {
				t.Errorf("DesktopFontSize = %v, want %v", got, tc.want)
			}
		})
	}
}
