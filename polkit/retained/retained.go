// Package retained is lys-polkit's session-bus contract for the admin
// authorizations polkitd retains after an auth_admin_keep action: the
// TemporaryAuthorizations property of dev.stubbe.lys.Polkit1, its
// PropertiesChanged, and RevokeAll and Revoke.
package retained

import (
	"cmp"
	"slices"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Program is the executable that serves it.
const Program = "lys-polkit"

const (
	ServiceName = "dev.stubbe.lys.Polkit1"
	ServicePath = dbus.ObjectPath("/dev/stubbe/lys/Polkit")
	Interface   = ServiceName
	Property    = "TemporaryAuthorizations"
)

type Authorization struct {
	ID       string
	ActionID string
	Obtained time.Time
	Expires  time.Time
}

func Sort(list []Authorization) {
	slices.SortFunc(list, func(a, b Authorization) int {
		return cmp.Or(a.Expires.Compare(b.Expires), cmp.Compare(a.ID, b.ID))
	})
}

type wire struct {
	ID       string
	ActionID string
	Obtained int64
	Expires  int64
}

var (
	address        = dbusx.Address{Name: ServiceName, Path: ServicePath, Interface: Interface}
	authorizations = dbusx.Property[[]Authorization, []wire]{Name: Property, Encode: toWire, Decode: fromWire}
)

func toWire(list []Authorization) []wire {
	out := make([]wire, len(list))
	for i, a := range list {
		out[i] = wire{ID: a.ID, ActionID: a.ActionID, Obtained: a.Obtained.Unix(), Expires: a.Expires.Unix()}
	}
	return out
}

func fromWire(list []wire) ([]Authorization, error) {
	out := make([]Authorization, len(list))
	for i, w := range list {
		out[i] = Authorization{ID: w.ID, ActionID: w.ActionID, Obtained: time.Unix(w.Obtained, 0).UTC(), Expires: time.Unix(w.Expires, 0).UTC()}
	}
	return out, nil
}
