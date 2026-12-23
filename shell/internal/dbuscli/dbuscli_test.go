package dbuscli

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

func TestFormatErrorForMethods(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want string
	}{
		{"service unknown", dbus.Error{Name: dbusx.NameServiceUnknown}, "Screenshot service not running. Start lys-shell shell first."},
		{"by pointer", &dbus.Error{Name: dbusx.NameServiceUnknown}, "Screenshot service not running. Start lys-shell shell first."},
		{"wrapped", fmt.Errorf("call: %w", dbus.Error{Name: dbusx.NameServiceUnknown}), "Screenshot service not running. Start lys-shell shell first."},
		{"no owner", dbus.Error{Name: dbusx.NameHasNoOwner}, "Screenshot service not running. Start lys-shell shell first."},
		{"no object", dbus.Error{Name: dbusx.NameUnknownObject}, "Screenshot service not available: the running lys-shell does not serve it."},
		{"no interface", dbus.Error{Name: dbusx.NameUnknownInterface}, "Screenshot service not available: the running lys-shell does not serve it."},
		{"message shown", dbus.Error{Name: dbusx.NameFailed, Body: []any{"no outputs available"}}, "Failed to capture screenshot: no outputs available"},
		{"bodiless shows its name", dbus.Error{Name: "com.example.Oops"}, "Failed to capture screenshot: com.example.Oops"},
		{"client deadline", fmt.Errorf("call: %w", context.DeadlineExceeded), "capture screenshot timed out - service not responding"},
		{"transport error", errors.New("broken pipe"), "Failed to capture screenshot: broken pipe"},
	} {
		if got := FormatError("Screenshot", "capture screenshot", tc.err).Error(); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestFormatErrorForProperties(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want string
	}{
		{"no owner", dbus.Error{Name: dbusx.NameHasNoOwner}, "Audio service not running. Start lys-shell shell first."},
		{"no object", dbus.Error{Name: dbusx.NameUnknownObject}, "Audio service not available: the running lys-shell does not serve it."},
		{"no reply", dbus.Error{Name: dbusx.NameNoReply}, "get volume timed out - service not responding"},
		{"timeout", dbus.Error{Name: dbusx.NameTimeout}, "get volume timed out - service not responding"},
		{"fdo error names itself", dbus.Error{Name: dbusx.NameUnknownProperty, Body: []any{"nope"}}, "Failed to get volume: org.freedesktop.DBus.Error.UnknownProperty: nope"},
		{"custom error", dbus.Error{Name: "com.example.Oops", Body: []any{"bad"}}, "Failed to get volume: bad"},
	} {
		if got := FormatPropertyError("Audio", "get volume", tc.err).Error(); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}
