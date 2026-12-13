package app

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/icons"
	"github.com/stubbedev/lys/lib/portalsettings"
	"github.com/stubbedev/lys/lib/render"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/xdg"

	"github.com/stubbedev/lys/ui/anim"
)

// weightPortal publishes weight as lys-shell's icon weight.
type weightPortal struct{ weight string }

func (p weightPortal) ReadAll([]string) (map[string]map[string]dbus.Variant, *dbus.Error) {
	return map[string]map[string]dbus.Variant{
		portalsettings.AppearanceNamespace: {portalsettings.IconWeightKey: dbus.MakeVariant(p.weight)},
	}, nil
}

// An app draws its icons at the weight the desktop publishes when it
// starts, follows a change, and stops following once it closes.
func TestAnAppDrawsItsIconsAtThePublishedWeight(t *testing.T) {
	bus := dbustest.Start(t)
	portalConn := bus.Conn(t)
	if err := portalConn.Export(weightPortal{weight: "bold"}, "/org/freedesktop/portal/desktop", "org.freedesktop.portal.Settings"); err != nil {
		t.Fatal(err)
	}
	if _, err := portalConn.RequestName("org.freedesktop.portal.Desktop", dbus.NameFlagDoNotQueue); err != nil {
		t.Fatal(err)
	}
	m := portalsettings.NewOn(bus.Conn(t))
	t.Cleanup(m.Close)
	a := &Application{anim: anim.NewClock(time.Now), portal: m}
	cache := icons.New(xdg.OS, "hicolor")
	a.followIconWeight(cache)
	if got := cache.StrokeWeight(); got != render.StrokeBold {
		t.Fatalf("an app started under a bold desktop draws %v icons", got)
	}
	publish := func(weight string) {
		t.Helper()
		if err := portalConn.Emit("/org/freedesktop/portal/desktop", "org.freedesktop.portal.Settings.SettingChanged", portalsettings.AppearanceNamespace, portalsettings.IconWeightKey, dbus.MakeVariant(weight)); err != nil {
			t.Fatal(err)
		}
	}
	publish("regular")
	waittest.Until(t, func() bool { return cache.StrokeWeight() == render.StrokeRegular }, "the icons to follow the regular weight")
	a.stopWeightFollow()
	gen := cache.Generation()
	publish("bold")
	waittest.Until(t, func() bool { return m.IconWeight() == render.StrokeBold }, "the portal to hear bold")
	publish("regular")
	waittest.Until(t, func() bool { return m.IconWeight() == render.StrokeRegular }, "the portal to hear the last change")
	if cache.StrokeWeight() != render.StrokeRegular || cache.Generation() != gen {
		t.Errorf("after the follow stopped the icons are %v at generation %d, were regular at %d", cache.StrokeWeight(), cache.Generation(), gen)
	}
}
