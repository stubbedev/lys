package atspi

import (
	"encoding/xml"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/ui/internal/atspi/proto"
)

// A reader reads an answer by the type that the interface gives it and drops
// one of another type, an empty list too.
func TestEveryMethodTakesAndAnswersTheTypesOfItsInterface(t *testing.T) {
	b := &Bridge{}
	tables := []struct {
		name, xml string
		table     any
	}{
		{proto.IfaceAccessible, xmlAccessible, &accessibleIface{b: b}},
		{proto.IfaceComponent, xmlComponent, &componentIface{b: b}},
		{ifaceCache, xmlCache, &cacheIface{b: b}},
		{dbusx.PropertiesInterface, xmlProperties, &propertiesIface{b: b}},
		{dbusx.IntrospectableInterface, xmlIntrospectable, &introspectIface{}},
	}
	for _, o := range optionalIfaces {
		tables = append(tables, struct {
			name, xml string
			table     any
		}{o.name, o.xml, o.table(b, 0)})
	}
	for _, tc := range tables {
		t.Run(tc.name, func(t *testing.T) {
			var doc struct {
				Methods []struct {
					Name string `xml:"name,attr"`
					Args []struct {
						Type      string `xml:"type,attr"`
						Direction string `xml:"direction,attr"`
					} `xml:"arg"`
				} `xml:"method"`
			}
			if err := xml.Unmarshal([]byte(tc.xml), &doc); err != nil {
				t.Fatal(err)
			}
			if len(doc.Methods) == 0 {
				t.Fatal("the interface has no methods")
			}
			for _, m := range doc.Methods {
				method := reflect.ValueOf(tc.table).MethodByName(m.Name)
				if !method.IsValid() {
					t.Errorf("%s is not served", m.Name)
					continue
				}
				var in, out strings.Builder
				for _, a := range m.Args {
					if a.Direction == "out" {
						out.WriteString(a.Type)
					} else {
						in.WriteString(a.Type)
					}
				}
				f := method.Type()
				if got, want := signature(slices.Collect(f.Ins())), in.String(); got != want {
					t.Errorf("%s takes %q, want %q", m.Name, got, want)
				}
				if got, want := signature(slices.Collect(f.Outs())), out.String(); got != want {
					t.Errorf("%s answers %q, want %q", m.Name, got, want)
				}
			}
		})
	}
}

// signature is the wire type of the arguments or answers types, without the
// error that a method can end with.
func signature(types []reflect.Type) string {
	var out strings.Builder
	for _, t := range types {
		if t != reflect.TypeFor[*dbus.Error]() {
			out.WriteString(dbus.SignatureOfType(t).String())
		}
	}
	return out.String()
}
