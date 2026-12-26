package dbus

import (
	"reflect"
	"testing"
)

func TestAVariantStoredAsAVariantKeepsItsSignature(t *testing.T) {
	pair := MakeVariantWithSignature([]any{"bytes", MakeVariant([]byte{1})}, ParseSignatureMust("(sv)"))
	rows := MakeVariantWithSignature([][]any{{"a", int32(1)}}, ParseSignatureMust("a(si)"))
	nested := MakeVariant(map[string]Variant{"icon": pair, "deeper": MakeVariant(map[string]Variant{"rows": rows})})
	for name, c := range map[string]struct{ sent, want Variant }{
		"a struct":             {pair, pair},
		"an array of structs":  {rows, rows},
		"structs in dicts":     {nested, nested},
		"a string":             {MakeVariant("x"), MakeVariant("x")},
		"a variant in another": {MakeVariant(pair), pair},
	} {
		t.Run(name, func(t *testing.T) {
			var dict map[string]Variant
			var list []Variant
			if err := Store([]any{map[string]Variant{"key": c.sent}, []Variant{c.sent}}, &dict, &list); err != nil {
				t.Fatal(err)
			}
			for from, got := range map[string]Variant{"a dict": dict["key"], "an array": list[0]} {
				if got.Signature() != c.want.Signature() || !reflect.DeepEqual(got.Value(), c.want.Value()) {
					t.Errorf("from %s: %v of signature %s, want %v of %s", from, got.Value(), got.Signature(), c.want.Value(), c.want.Signature())
				}
			}
		})
	}
}

func TestVariantsStoredAsAnyAreUnwrapped(t *testing.T) {
	var dict map[string]any
	var list []any
	if err := Store([]any{map[string]Variant{"key": MakeVariant("x")}, []Variant{MakeVariant("y")}}, &dict, &list); err != nil {
		t.Fatal(err)
	}
	if dict["key"] != "x" || list[0] != "y" {
		t.Errorf("stored %v and %v, want the values the variants hold", dict, list)
	}
}

func TestVariantsAreNotStoredAsAnotherType(t *testing.T) {
	sent := map[string]Variant{"key": MakeVariantWithSignature([]any{"x", int32(1)}, ParseSignatureMust("(si)"))}
	for name, into := range map[string]any{
		"a dict of strings":  new(map[string]string),
		"a dict of numbers":  new(map[string]int32),
		"variants by number": new(map[int32]Variant),
		"an array":           new([]Variant),
	} {
		if err := Store([]any{sent}, into); err == nil {
			t.Errorf("a{sv} was stored as %s: %v", name, into)
		}
	}
	var pair struct{ Text, Number int32 }
	if err := Store([]any{sent["key"]}, &pair); err == nil {
		t.Errorf("(si) was stored as (ii): %+v", pair)
	}
}
