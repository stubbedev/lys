package vardict

import (
	"errors"
	"slices"
	"strings"
	"testing"

	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

func TestAMistypedEntryIsReportedOnceAndReadsAsAbsent(t *testing.T) {
	var reports []string
	d := New(map[string]dbus.Variant{
		"title":     dbus.MakeVariant("Mail"),
		"empty":     dbus.MakeVariant(""),
		"transient": dbus.MakeVariant(int32(1)),
	}, func(err error) { reports = append(reports, err.Error()) })
	if title, ok := Lookup[string](d, "title"); !ok || title != "Mail" {
		t.Errorf("title = %q, %v", title, ok)
	}
	if empty := Or(d, "empty", "fallback"); empty != "" {
		t.Errorf("an entry holding its zero value reads as %q", empty)
	}
	if absent := Or(d, "absent", "fallback"); absent != "fallback" {
		t.Errorf("an absent entry reads as %q", absent)
	}
	if len(reports) != 0 {
		t.Fatalf("well-typed and absent entries were reported: %q", reports)
	}
	for range 2 {
		if transient, ok := Lookup[bool](d, "transient"); ok || transient {
			t.Errorf("a mistyped entry reads as %v, %v", transient, ok)
		}
	}
	if !Or(d, "transient", true) || Value[bool](d, "transient") {
		t.Error("a mistyped entry does not read as absent")
	}
	if len(reports) != 1 || !strings.Contains(reports[0], "transient") {
		t.Errorf("reports = %q, want the mistyped entry named once", reports)
	}
	if other := Value[[]string](New(nil, nil), "title"); !slices.Equal(other, nil) {
		t.Errorf("an entry of no dict = %q", other)
	}
}

func TestANestedDictReportsUnderItsKey(t *testing.T) {
	var reports []string
	d := New(map[string]dbus.Variant{
		"properties": dbus.MakeVariant(map[string]dbus.Variant{"vendor": dbus.MakeVariant("Acme"), "model": dbus.MakeVariant(int32(7))}),
	}, func(err error) { reports = append(reports, err.Error()) })
	props := d.Under("properties")
	if vendor, model := Value[string](props, "vendor"), Value[string](props, "model"); vendor != "Acme" || model != "" {
		t.Errorf("vendor %q, model %q", vendor, model)
	}
	if absent := Value[string](d.Under("absent"), "vendor"); absent != "" {
		t.Errorf("an entry of an absent dict = %q", absent)
	}
	if len(reports) != 1 || !strings.HasPrefix(reports[0], "properties: model: ") {
		t.Errorf("reports = %q, want the nested entry with its path", reports)
	}
}

func TestTheDictsOfAListKeepTheirVariants(t *testing.T) {
	point := struct{ X, Y int32 }{1, 2}
	var reports []string
	d := New(map[string]dbus.Variant{
		"buttons": dbus.MakeVariant([]map[string]dbus.Variant{
			{"label": dbus.MakeVariant("Reply"), "target": dbus.MakeVariant(dbus.MakeVariant(point))},
			{"label": dbus.MakeVariant(true)},
		}),
		"title": dbus.MakeVariant("Mail"),
	}, func(err error) { reports = append(reports, err.Error()) })
	buttons := d.List("buttons")
	if len(buttons) != 2 || Value[string](buttons[0], "label") != "Reply" || Value[string](buttons[1], "label") != "" {
		t.Fatalf("buttons = %v, want the two, the second without a label", buttons)
	}
	if target := Value[dbus.Variant](buttons[0], "target"); target.Signature().String() != "(ii)" {
		t.Errorf("target = %v of signature %s, want the struct it was sent as", target, target.Signature())
	}
	if none := d.List("title"); len(none) != 0 {
		t.Errorf("a title read as the dicts %v", none)
	}
	if len(reports) != 2 || !strings.HasPrefix(reports[0], "buttons[1]: label: ") || !strings.HasPrefix(reports[1], "title: ") {
		t.Errorf("reports = %q, want the mistyped label and the title that is no list", reports)
	}
}

func TestARefusedEntryIsReportedOnceUnderItsKey(t *testing.T) {
	var reports []string
	d := New(map[string]dbus.Variant{"value": dbus.MakeVariant("40")}, func(err error) { reports = append(reports, err.Error()) })
	d.Refuse("value", errors.New("not a number"))
	d.Refuse("value", errors.New("not a number"))
	if !slices.Equal(reports, []string{"value: not a number"}) {
		t.Errorf("reports = %q", reports)
	}
}
