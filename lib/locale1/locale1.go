// Package locale1 names systemd-localed's D-Bus API,
// org.freedesktop.locale1, once for the greeter that reads the system's
// keyboard and for the settings that write it.
package locale1

import dbus "github.com/stubbedev/lys/lib/third_party/godbus"

// localed's well-known name, object and interface.
const (
	BusName   = "org.freedesktop.locale1"
	Path      = dbus.ObjectPath("/org/freedesktop/locale1")
	Interface = BusName
)
