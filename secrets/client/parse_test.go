package client

import (
	"strings"
	"testing"

	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

func itemProps() map[string]dbus.Variant {
	return map[string]dbus.Variant{
		"Label":      dbus.MakeVariant("Token"),
		"Attributes": dbus.MakeVariant(map[string]string{"service": "git"}),
		"Created":    dbus.MakeVariant(uint64(1)),
		"Modified":   dbus.MakeVariant(uint64(2)),
		"Locked":     dbus.MakeVariant(false),
	}
}

func TestAnItemDescribesItselfFromItsProperties(t *testing.T) {
	t.Parallel()
	it, err := parseItem("/i/1", itemProps())
	if err != nil || it.Path != "/i/1" || it.Label != "Token" || it.Attributes["service"] != "git" || it.Created != 1 || it.Modified != 2 || it.Locked {
		t.Errorf("parseItem = %+v, %v", it, err)
	}
}

func TestAnItemPropertyOfTheWrongTypeOrMissingIsAnError(t *testing.T) {
	t.Parallel()
	for name, wrong := range map[string]dbus.Variant{
		"Label":      dbus.MakeVariant(uint32(7)),
		"Attributes": dbus.MakeVariant([]string{"service"}),
		"Created":    dbus.MakeVariant(int64(1)),
		"Modified":   dbus.MakeVariant("2"),
		"Locked":     dbus.MakeVariant(uint32(0)),
	} {
		props := itemProps()
		props[name] = wrong
		if it, err := parseItem("/i/1", props); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("an item whose %s is %s = %+v, %v; want an error naming it", name, wrong.Signature(), it, err)
		}
		delete(props, name)
		if it, err := parseItem("/i/1", props); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("an item without %s = %+v, %v; want an error naming it", name, it, err)
		}
	}
}

func TestACollectionPropertyOfTheWrongTypeIsAnError(t *testing.T) {
	t.Parallel()
	props := map[string]dbus.Variant{
		"Label":  dbus.MakeVariant("Login"),
		"Locked": dbus.MakeVariant(true),
		"Items":  dbus.MakeVariant([]dbus.ObjectPath{"/i/1", "/i/2"}),
	}
	if c, err := parseCollection("/c/login", props); err != nil || c.Label != "Login" || !c.Locked || c.Items != 2 {
		t.Errorf("parseCollection = %+v, %v", c, err)
	}
	props["Items"] = dbus.MakeVariant([]string{"/i/1"})
	if c, err := parseCollection("/c/login", props); err == nil || !strings.Contains(err.Error(), "Items") {
		t.Errorf("a collection whose Items are strings = %+v, %v; want an error", c, err)
	}
}
