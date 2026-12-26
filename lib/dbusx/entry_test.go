package dbusx

import (
	"strings"
	"testing"

	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

func TestEntryTellsAnAbsentKeyFromAWrongType(t *testing.T) {
	dict := map[string]dbus.Variant{
		"transient": dbus.MakeVariant(true),
		"mistyped":  dbus.MakeVariant(int32(1)),
	}
	for _, tc := range []struct {
		key            string
		value, present bool
		fails          bool
	}{
		{key: "transient", value: true, present: true},
		{key: "absent"},
		{key: "mistyped", present: true, fails: true},
	} {
		value, present, err := Entry[bool](dict, tc.key)
		if value != tc.value || present != tc.present || (err != nil) != tc.fails {
			t.Errorf("Entry(%s) = %v, %v, %v; want %v, %v, failing %v", tc.key, value, present, err, tc.value, tc.present, tc.fails)
		}
		if tc.fails && !strings.Contains(err.Error(), tc.key) {
			t.Errorf("Entry(%s) fails with %v, want the key named", tc.key, err)
		}
	}
}
