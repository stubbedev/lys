package dbusx_test

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

const (
	propsIface = "org.example.Props"
	propsPath  = dbus.ObjectPath("/org/example/Props")
)

func propsObject(t *testing.T) dbus.BusObject {
	t.Helper()
	bus := dbustest.Start(t)
	server := bus.Conn(t)
	unexport, err := dbusx.Export(server, propsPath, dbusx.Interface{Name: propsIface, Properties: dbusx.Getters{
		"Name":  func() any { return "lys" },
		"Count": func() any { return uint32(3) },
		"Pair":  func() any { return propsPair{"a", 2} },
	}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(unexport)
	return bus.Conn(t).Object(server.Names()[0], propsPath)
}

type propsPair struct {
	A string
	B uint32
}

func TestGetReadsAPropertyAsItsType(t *testing.T) {
	obj := propsObject(t)
	if pair, err := dbusx.Get[propsPair](t.Context(), obj, propsIface, "Pair"); err != nil || pair != (propsPair{"a", 2}) {
		t.Fatalf("Pair = %+v, %v", pair, err)
	}
	name, err := dbusx.Get[string](t.Context(), obj, propsIface, "Name")
	if err != nil || name != "lys" {
		t.Fatalf("Name = %q, %v", name, err)
	}
	count, err := dbusx.Get[uint32](t.Context(), obj, propsIface, "Count")
	if err != nil || count != 3 {
		t.Fatalf("Count = %d, %v", count, err)
	}
	all, err := dbusx.GetAll(t.Context(), obj, propsIface)
	if err != nil || len(all) != 3 || all["Name"].Value() != "lys" {
		t.Fatalf("GetAll = %v, %v", all, err)
	}
}

func TestGetAllAsOfOrdersTheValuesByTheReply(t *testing.T) {
	obj := propsObject(t)
	all, first, err := dbusx.GetAllAsOf(t.Context(), obj, propsIface)
	if err != nil || len(all) != 3 || first == dbus.NoSequence {
		t.Fatalf("GetAllAsOf = %v as of %d, %v", all, first, err)
	}
	if _, second, err := dbusx.GetAllAsOf(t.Context(), obj, propsIface); err != nil || second <= first {
		t.Errorf("a later read is as of %d, %v; want one after %d", second, err, first)
	}
}

func TestGetNamesThePropertyItCouldNotRead(t *testing.T) {
	obj := propsObject(t)
	for _, tc := range []struct {
		name string
		get  func() error
		want string
	}{
		{"wrong type", func() error { _, err := dbusx.Get[bool](t.Context(), obj, propsIface, "Name"); return err }, propsIface + ".Name"},
		{"a number as a string", func() error { _, err := dbusx.Get[string](t.Context(), obj, propsIface, "Count"); return err }, propsIface + ".Count"},
		{"a number as a wider number", func() error { _, err := dbusx.Get[uint64](t.Context(), obj, propsIface, "Count"); return err }, propsIface + ".Count"},
		{"unknown property", func() error { _, err := dbusx.Get[string](t.Context(), obj, propsIface, "Missing"); return err }, propsIface + ".Missing"},
		{"unknown interface", func() error { _, err := dbusx.GetAll(t.Context(), obj, "org.example.Missing"); return err }, "org.example.Missing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.get()
			if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), string(propsPath)) {
				t.Fatalf("err = %v, want one naming %s at %s", err, tc.want, propsPath)
			}
		})
	}
}
