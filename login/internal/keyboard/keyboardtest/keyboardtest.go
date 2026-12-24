package keyboardtest

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/locale1"
	"github.com/stubbedev/lys/lib/posixlocale"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/xkb"
)

type localed struct{ names xkb.Names }

func (l localed) GetAll(iface string) (map[string]dbus.Variant, *dbus.Error) {
	if iface != locale1.Interface {
		return nil, dbus.NewError(dbusx.NameUnknownInterface, []any{iface})
	}
	return map[string]dbus.Variant{
		"X11Model":   dbus.MakeVariant(l.names.Model),
		"X11Layout":  dbus.MakeVariant(l.names.Layout),
		"X11Variant": dbus.MakeVariant(l.names.Variant),
		"X11Options": dbus.MakeVariant(l.names.Options),
		"Locale":     dbus.MakeVariant([]string{posixlocale.LangEnv + "=de_DE.UTF-8"}),
	}, nil
}

func ServeLocale1(t *testing.T, names xkb.Names) {
	t.Helper()
	bus := dbustest.Start(t)
	bus.UseAsSystemBus(t)
	conn := bus.Conn(t)
	if err := conn.Export(localed{names}, locale1.Path, dbusx.PropertiesInterface); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.RequestName(locale1.BusName, dbus.NameFlagDoNotQueue); err != nil {
		t.Fatal(err)
	}
}

func Localed(names xkb.Names) func() (xkb.Names, error) {
	return func() (xkb.Names, error) { return names, nil }
}

func NoLocaled() (xkb.Names, error) {
	return xkb.Names{}, errors.New("keyboardtest: localed is not running")
}

func NoSystemBus(t *testing.T) {
	t.Helper()
	t.Setenv(dbusx.SystemBusEnv, "unix:path="+filepath.Join(t.TempDir(), "absent"))
}

func XKBData(t *testing.T) {
	t.Helper()
	root := os.Getenv(xkb.ConfigRootEnv)
	if root == "" {
		matches, _ := filepath.Glob("/nix/store/*xkeyboard-config*/share/X11/xkb")
		if len(matches) == 0 {
			matches, _ = filepath.Glob(xkb.LegacyRoot)
		}
		if len(matches) == 0 {
			t.Fatal("no xkeyboard-config data: set XKB_CONFIG_ROOT")
		}
		root = matches[0]
	}
	t.Setenv(xkb.ConfigRootEnv, root)
}
