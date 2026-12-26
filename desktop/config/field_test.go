package config

import (
	"math"
	"reflect"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n/settingslocale"
	"github.com/stubbedev/lys/desktop/service/wallpaper/wallpapermode"
	"github.com/stubbedev/lys/lib/testbuild"
)

// A settings page asks for its rows' fields with every build: Field
// works a type's kind and range out of its schema once, not again for
// each row of the type, which generated the whole schema of a struct
// leaf (a color, a size) per call.
func TestFieldReadsATypesSchemaOnce(t *testing.T) {
	for _, path := range []string{"bar.border-color", "bar.module-spacing", "osd.position", "osd.presets"} {
		Field(path)
		if got, limit := testbuild.AllocsPerRun(20, func() { Field(path) }), 8.0; got > limit {
			t.Errorf("Field(%s) allocates %.0f times once its type was described, want at most %.0f", path, got, limit)
		}
	}
	first, _ := Field("bar.border-color")
	again, _ := Field("bar.border-color")
	if !reflect.DeepEqual(first, again) {
		t.Errorf("Field(bar.border-color) = %+v, then %+v", first, again)
	}
}

func TestFieldPicksTheEditorFromTheType(t *testing.T) {
	for path, want := range map[string]FieldMeta{
		"osd.enabled":                         {Kind: FieldBool, Type: "boolean"},
		"osd.duration":                        {Kind: FieldInt, Type: "uint32", Min: 0, Max: math.MaxUint32},
		"bar.background-opacity":              {Kind: FieldInt, Type: "Percentage", Min: 0, Max: 100},
		"styling.scale":                       {Kind: FieldFloat, Type: "ScaleFactor", Min: 0.25, Max: 3},
		"osd.monitor":                         {Kind: FieldText, Type: "OsdMonitor", Variants: []string{"primary"}},
		"modules.weather.visual-crossing-key": {Kind: FieldText, Type: "Secret", Optional: true},
		"osd.presets":                         {Kind: FieldOther, Type: "Array_of_ToastPreset", Elem: &FieldMeta{Type: "ToastPreset"}},
	} {
		got, ok := Field(path)
		if !ok || !reflect.DeepEqual(got, want) {
			t.Errorf("Field(%s) = %+v %v, want %+v", path, got, ok, want)
		}
	}
	if m, _ := Field("modules.battery.level-icons"); m.Elem == nil || m.Elem.Kind != FieldText {
		t.Errorf("a string list's items = %+v, want text", m.Elem)
	}
	if m, _ := Field("osd.duration"); m.Elem != nil {
		t.Error("a number has items")
	}
	pos, _ := Field("osd.position")
	if pos.Kind != FieldEnum || pos.Type != "ScreenPosition" || !slices.Contains(pos.Variants, "top-left") || len(pos.Variants) != 8 {
		t.Errorf("osd.position = %+v, want the eight ScreenPosition variants", pos)
	}
	// Size is a number or a string: it needs its own editor.
	if m, _ := Field("osd.margin"); m.Kind != FieldOther {
		t.Errorf("osd.margin kind %v, want FieldOther", m.Kind)
	}
	for _, path := range []string{"osd", "nope", "osd.enabled.deeper", ""} {
		if m, ok := Field(path); ok {
			t.Errorf("Field(%s) = %+v, want none", path, m)
		}
	}
}

// enumTypes visits every enum type reachable from the config, list
// items and map values included.
func enumTypes(visit func(t reflect.Type)) {
	seen := map[reflect.Type]bool{}
	var walk func(t reflect.Type)
	walk = func(t reflect.Type) {
		for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice || t.Kind() == reflect.Map {
			t = t.Elem()
		}
		if seen[t] {
			return
		}
		seen[t] = true
		if enumVariants(t) != nil {
			visit(t)
			return
		}
		if t.Kind() == reflect.Struct && isContainer(t) && !implements(t, schemaProviderType) {
			for _, f := range fieldsOf(t) {
				walk(f.typ)
			}
		}
	}
	walk(typeOf[Config]())
}

// Every enum value has its label in the settings FTL, and no override
// is dead.
func TestEveryEnumValueHasItsLabel(t *testing.T) {
	loader := settingslocale.Desktop()
	used := map[string]bool{}
	enums := 0
	enumTypes(func(et reflect.Type) {
		enums++
		name := schemaName(et)
		for _, v := range enumVariants(et) {
			key := EnumLabelKey(name, v)
			if _, ok := enumIdents[name+"."+v]; ok {
				used[name+"."+v] = true
				if loader.Has("enum-" + pascalToKebab(name) + "-" + v) {
					t.Errorf("%s.%s: the override is not needed", name, v)
				}
			}
			if !loader.Has(key) {
				t.Errorf("%s.%s: no %s in the FTL", name, v, key)
			}
		}
	})
	if enums < 50 {
		t.Errorf("only %d enums; the walk missed the schema", enums)
	}
	for k := range enumIdents {
		if !used[k] {
			t.Errorf("override %s names no variant", k)
		}
	}
}

func TestEnumLabelKey(t *testing.T) {
	for _, c := range [][3]string{
		{"ScreenPosition", "top-left", "enum-screen-position-top-left"},
		{"TimeFormat", "12h", "enum-time-format-twelve-hour"},
		{"SessionAction", "log-out", "enum-session-action-logout"},
		{"SessionAction", "lock", "enum-session-action-lock"},
	} {
		if got := EnumLabelKey(c[0], c[1]); got != c[2] {
			t.Errorf("EnumLabelKey(%s, %s) = %q, want %q", c[0], c[1], got, c[2])
		}
	}
}

func TestLeafPathSplitsAtTheValueStruct(t *testing.T) {
	for path, want := range map[string][2]string{
		"osd.enabled":                           {"osd.enabled", ""},
		"animations.osd":                        {"animations.osd", ""},
		"animations.osd.enter":                  {"animations.osd", "enter"},
		"animations.share-picker.exit-duration": {"animations.share-picker", "exit-duration"},
		"modules.notification.icon-name":        {"modules.notifications.icon-name", ""},
	} {
		leaf, sub, ok := LeafPath(path)
		if !ok || leaf != want[0] || sub != want[1] {
			t.Errorf("LeafPath(%s) = %q %q %v, want %q %q", path, leaf, sub, ok, want[0], want[1])
		}
	}
	for _, path := range []string{"animations.osd.nope", "osd.enabled.deeper", "osd.margin.value", "nope", "osd"} {
		if leaf, sub, ok := LeafPath(path); ok {
			t.Errorf("LeafPath(%s) = %q %q, want none", path, leaf, sub)
		}
	}
	m, ok := Field("animations.osd.enter-duration")
	if !ok || m.Kind != FieldInt || !m.Optional || m.Max != float64(AnimationMSMax) {
		t.Errorf("Field(animations.osd.enter-duration) = %+v %v, want an optional AnimationMS", m, ok)
	}
	if e, ok := Field("animations.osd.enter"); !ok || e.Kind != FieldEnum || e.Type != "AnimationType" || !e.Optional {
		t.Errorf("Field(animations.osd.enter) = %+v %v, want an optional AnimationType", e, ok)
	}
}

func TestMetaOfDescribesAType(t *testing.T) {
	m := MetaOf[wallpapermode.FitMode]()
	if m.Kind != FieldEnum || m.Type != "FitMode" || len(m.Variants) == 0 || m.Variants[0] != string(wallpapermode.FitFill) {
		t.Errorf("MetaOf[wallpapermode.FitMode] = %+v, want the enum and its variants", m)
	}
	if got, _ := Field("wallpaper.fit-mode"); !reflect.DeepEqual(got, m) {
		t.Errorf("MetaOf[wallpapermode.FitMode] = %+v, Field of a FitMode field = %+v", m, got)
	}
	if m := MetaOf[bool](); m.Kind != FieldBool || m.Variants != nil {
		t.Errorf("MetaOf[bool] = %+v, want a bool without variants", m)
	}
	if m := MetaOf[*uint32](); !m.Optional || m.Kind != FieldInt {
		t.Errorf("MetaOf[*uint32] = %+v, want an optional int", m)
	}
}

func TestEverySettingIsDescribed(t *testing.T) {
	for _, path := range LeafPaths() {
		if m, ok := Field(path); !ok || m.Type == "" {
			t.Errorf("%s is described as %+v, %v", path, m, ok)
		}
	}
}
