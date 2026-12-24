package config

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/wmipc/wmschema"
	"github.com/stubbedev/lys/wm/internal/compositor"
	"github.com/stubbedev/lys/wm/internal/render"
	"github.com/stubbedev/lys/wm/internal/wm"
)

func nested(path string, value any) map[string]any {
	keys := strings.Split(path, ".")
	v := value
	for i, key := range slices.Backward(keys) {
		for {
			inner, ok := strings.CutSuffix(key, "[]")
			if !ok {
				break
			}
			key, v = inner, []any{v}
		}
		if key == "*" {
			key = cmp.Or(wildcardKeys[strings.Join(keys[:i], ".")], "name")
		}
		v = map[string]any{key: v}
	}
	m, ok := v.(map[string]any)
	if !ok {
		panic("a path has at least one key")
	}
	return m
}

var wildcardKeys = map[string]string{"animations.events": "windows"}

var requires = withAccelCurves(map[string]map[string]any{
	"binds[].flags[]":                        {"binds[].chord": "SUPER + Q", "binds[].action": "kill"},
	"submaps.*[].flags[]":                    {"submaps.*[].chord": "SUPER + Q", "submaps.*[].action": "kill"},
	"rules[].blur_look.tint":                 {"rules[].app_id": "foot"},
	"rules[].on_activate":                    {"rules[].app_id": "foot"},
	"rules[].content":                        {"rules[].app_id": "foot"},
	"rules[].enabled":                        {"rules[].app_id": "foot"},
	"layer_rules[].enabled":                  {"layer_rules[].namespace": "^bar$"},
	"outputs[].vrr":                          {"outputs[].match": "DP-1"},
	"gestures.swipe[].scope":                 {"gestures.swipe[].fingers": 4, "gestures.swipe[].direction": "down", "gestures.swipe[].drive": "overview"},
	"gestures.touch[].edge":                  {"gestures.touch[].action": "kill"},
	"gestures.touch[].direction":             {"gestures.touch[].fingers": 3, "gestures.touch[].action": "kill"},
	"gestures.touch[].drive":                 {"gestures.touch[].fingers": 3, "gestures.touch[].direction": "horizontal"},
	"gestures.touch[].fingers":               {"gestures.touch[].direction": "left", "gestures.touch[].action": "kill"},
	"outputs[].hdr":                          {"outputs[].match": "DP-1"},
	"outputs[].transform":                    {"outputs[].match": "DP-1"},
	"tabs.active.background":                 {"tabs.active.text": "text"},
	"tabs.active.text":                       {"tabs.active.background": "base"},
	"tabs.inactive.background":               {"tabs.inactive.text": "text"},
	"tabs.inactive.text":                     {"tabs.inactive.background": "base"},
	"tabs.urgent.background":                 {"tabs.urgent.text": "text"},
	"tabs.urgent.text":                       {"tabs.urgent.background": "base"},
	"titlebars.active.background":            {"titlebars.active.text": "text"},
	"titlebars.active.text":                  {"titlebars.active.background": "base"},
	"titlebars.inactive.background":          {"titlebars.inactive.text": "text"},
	"titlebars.inactive.text":                {"titlebars.inactive.background": "base"},
	"titlebars.urgent.background":            {"titlebars.urgent.text": "text"},
	"titlebars.urgent.text":                  {"titlebars.urgent.background": "base"},
	"decoration.blur.refraction.bezel":       {"decoration.blur.refraction.amount": 3},
	"decoration.blur.refraction.amount":      {"decoration.blur.refraction.bezel": 5},
	"decoration.blur.specular.strength":      {"decoration.blur.specular.width": 2},
	"decoration.blur.specular.width":         {"decoration.blur.specular.strength": 0.4},
	"workspaces[].layout":                    {"workspaces[].id": 2},
	"workspaces[].default":                   {"workspaces[].id": 2},
	"workspaces[].persistent":                {"workspaces[].id": 2},
	"workspaces[].on_created_empty":          {"workspaces[].id": 2},
	"scratchpads.*.hide_on_workspace_switch": {"scratchpads.*.exec": "foot"},
})

var accelCurvePrefixes = []string{"input.pointer", "input.touchpad", "input.trackpoint", "input.devices.*"}

func withAccelCurves(out map[string]map[string]any) map[string]map[string]any {
	for _, prefix := range accelCurvePrefixes {
		out[prefix+accelStep] = map[string]any{prefix + accelPoints: []any{0.0, 1.0}}
		out[prefix+accelPoints] = map[string]any{prefix + accelStep: 1.0}
		out[prefix+accelPoints+"[]"] = map[string]any{prefix + accelStep: 1.0, prefix + accelPoints + "[]": 0.0}
	}
	return out
}

var requiresFor = map[string]map[string]map[string]any{
	"gestures.touch[].direction": {"any": {"gestures.touch[].fingers": 3, "gestures.touch[].drive": "move"}},
	"gestures.touch[].drive": {
		"overview": {"gestures.touch[].fingers": 3, "gestures.touch[].direction": "vertical"},
		"move":     {"gestures.touch[].fingers": 3, "gestures.touch[].direction": "any"},
		"resize":   {"gestures.touch[].fingers": 3, "gestures.touch[].direction": "any"},
	},
}

func document(t *testing.T, path string, value any) []byte {
	t.Helper()
	doc := required(path)
	if keys, ok := requiresFor[path][fmt.Sprint(value)]; ok {
		doc = map[string]any{}
		for _, other := range slices.Sorted(maps.Keys(keys)) {
			merge(doc, nested(other, keys[other]))
		}
	}
	merge(doc, nested(path, value))
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func parses(t *testing.T, path string, value any) (Config, error) {
	t.Helper()
	return Parse("schema.yaml", document(t, path, value))
}

func TestTheCommittedSchemaIsWhatTheConfigGenerates(t *testing.T) {
	committed, err := os.ReadFile("../../schema/lys-wm-config.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(committed, Schema()) {
		t.Fatal("schema/lys-wm-config.schema.json is stale: run `just schema`")
	}
}

func schemaAt(t *testing.T, root map[string]any, path string) map[string]any {
	t.Helper()
	node := root
	descend := func(key, field string) {
		if branches, ok := node["oneOf"].([]any); ok && field == "properties" {
			for _, b := range branches {
				if m, ok := b.(map[string]any); ok && m["properties"] != nil {
					node = m
				}
			}
		}
		next, ok := node[field].(map[string]any)
		if !ok {
			t.Fatalf("%s: %q has no %s", path, key, field)
		}
		node = next
	}
	for key := range strings.SplitSeq(path, ".") {
		name, lists := key, 0
		for {
			inner, ok := strings.CutSuffix(name, "[]")
			if !ok {
				break
			}
			name, lists = inner, lists+1
		}
		if name == "*" {
			descend(key, "additionalProperties")
		} else {
			descend(key, "properties")
			next, ok := node[name].(map[string]any)
			if !ok {
				t.Fatalf("%s: the schema has no %q", path, name)
			}
			node = next
		}
		for range lists {
			descend(key, "items")
		}
	}
	return node
}

func TestEveryAnnotationNamesAKeyTheSchemaHas(t *testing.T) {
	var root map[string]any
	if err := json.Unmarshal(Schema(), &root); err != nil {
		t.Fatal(err)
	}
	for _, path := range slices.Sorted(maps.Keys(annotations())) {
		node := schemaAt(t, root, path)
		if want := annotations()[path].format; want != "" && node["format"] != want {
			t.Errorf("%s: format %v, want %s", path, node["format"], want)
		}
	}
}

func TestTheStringKeysFromASetTheSystemListsCarryTheirFormat(t *testing.T) {
	var root map[string]any
	if err := json.Unmarshal(Schema(), &root); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		"tabs.font":              wmschema.FontFile,
		"tabs.icon_theme":        wmschema.IconTheme,
		"input.keyboard.layout":  wmschema.Layout,
		"input.keyboard.variant": wmschema.Variant,
		"input.keyboard.options": wmschema.Options,
		"input.keyboard.model":   wmschema.Model,
		"input.keyboard.rules":   wmschema.Rules,
		"gpu":                    wmschema.DRMDevice,
		"tabs.urgent.text":       wmschema.Color,
		"rules[].app_id":         regexFormat,
	} {
		if got := schemaAt(t, root, path)["format"]; got != want {
			t.Errorf("%s: format %v, want %s", path, got, want)
		}
	}
}

var formatValues = map[string]struct{ accepted, refused []string }{
	wmschema.FontFile:  {accepted: []string{"", "/usr/share/fonts/TTF/DejaVuSans.ttf", "fonts/Inter.otf"}},
	wmschema.IconTheme: {accepted: []string{"", "Papirus-Dark", "hicolor"}, refused: []string{"themes/Papirus", ".."}},
	wmschema.Layout:    {accepted: []string{"", "us", "us,dk,es"}, refused: []string{"us, dk", "us,,dk", "us,"}},
	wmschema.Variant:   {accepted: []string{"", "dvorak", ",nodeadkeys"}, refused: []string{"intl, dvorak"}},
	wmschema.Options:   {accepted: []string{"", "grp:alt_shift_toggle", "grp:alt_shift_toggle,caps:escape"}, refused: []string{"grp:toggle, caps:escape", "caps:escape,"}},
	wmschema.Model:     {accepted: []string{"", "pc105"}, refused: []string{"pc105,pc104", "pc 105"}},
	wmschema.Rules:     {accepted: []string{"", "evdev"}, refused: []string{"evdev,base", "ev dev"}},
	wmschema.DRMDevice: {accepted: []string{"card0", "card1", "/dev/dri/card1"}, refused: []string{"renderD128", "/dev/dri/renderD128", ""}},
	regexFormat:        {accepted: []string{"^foot$", "fire.*"}, refused: []string{"(", "[a-"}},
	wmschema.Command:   {accepted: []string{"foot", "firefox --new-window 'https://example.org'"}},
}

func TestEveryPublishedFormatIsWhatTheParserAccepts(t *testing.T) {
	for _, path := range slices.Sorted(maps.Keys(annotations())) {
		format := annotations()[path].format
		if format == "" || format == wmschema.Color || format == wmschema.Action || format == wmschema.Chord {
			continue
		}
		values, ok := formatValues[format]
		if !ok {
			t.Errorf("%s: the format %s has no values to test", path, format)
			continue
		}
		for _, v := range values.accepted {
			if _, err := parses(t, path, v); err != nil {
				t.Errorf("%s: %q is %s but refused: %v", path, v, format, err)
			}
		}
		for _, v := range values.refused {
			if _, err := parses(t, path, v); err == nil {
				t.Errorf("%s: %q is not %s but was accepted", path, v, format)
			}
		}
	}
}

func TestMoreVariantsThanLayoutsAreRefused(t *testing.T) {
	if _, err := Parse("t.yaml", []byte("input:\n  keyboard:\n    layout: us,dk\n    variant: dvorak,,intl\n")); err == nil || !strings.Contains(err.Error(), "t.yaml:4: input.keyboard.variant:") {
		t.Fatalf("three variants for two layouts: %v", err)
	}
	if _, err := Parse("t.yaml", []byte("input:\n  keyboard:\n    layout: us,dk\n    variant: dvorak,\n")); err != nil {
		t.Fatal(err)
	}
}

func TestEveryPublishedEnumIsWhatTheParserAccepts(t *testing.T) {
	for _, path := range slices.Sorted(maps.Keys(annotations())) {
		note := annotations()[path]
		if note.enum == nil {
			continue
		}
		for _, v := range note.enum {
			if _, err := parses(t, path, v); err != nil {
				t.Errorf("%s: %q is published but refused: %v", path, v, err)
			}
		}
		if _, err := parses(t, path, "no-such-choice"); err == nil {
			t.Errorf("%s: a value outside the enum was accepted", path)
		}
	}
}

func TestEveryPublishedBoundIsWhatTheParserEnforces(t *testing.T) {
	for _, path := range slices.Sorted(maps.Keys(annotations())) {
		note := annotations()[path]
		if note.minimum != nil {
			if _, err := parses(t, path, *note.minimum); err != nil {
				t.Errorf("%s: the minimum %v is refused: %v", path, *note.minimum, err)
			}
			if _, err := parses(t, path, *note.minimum-1); err == nil {
				t.Errorf("%s: below the minimum %v was accepted", path, *note.minimum)
			}
		}
		if note.exclusiveMinimum != nil {
			if _, err := parses(t, path, *note.exclusiveMinimum); err == nil {
				t.Errorf("%s: the exclusive minimum %v was accepted", path, *note.exclusiveMinimum)
			}
		}
		if note.maximum != nil {
			if _, err := parses(t, path, *note.maximum); err != nil {
				t.Errorf("%s: the maximum %v is refused: %v", path, *note.maximum, err)
			}
			if _, err := parses(t, path, *note.maximum+1); err == nil {
				t.Errorf("%s: above the maximum %v was accepted", path, *note.maximum)
			}
		}
	}
}

var itemFillers = withAccelFillers(map[string]any{"input.devices.*.calibration": 1.0, "input.devices.*.region": 0.25, "decoration.shadow.offset": 3, "scroll.presets": 0.5})

func withAccelFillers(out map[string]any) map[string]any {
	for _, prefix := range accelCurvePrefixes {
		out[prefix+accelPoints] = 1.0
	}
	return out
}

func TestEveryPublishedItemCountIsWhatTheParserEnforces(t *testing.T) {
	for _, path := range slices.Sorted(maps.Keys(annotations())) {
		note := annotations()[path]
		filler, ok := itemFillers[path]
		if !ok {
			filler = "#112233"
		}
		colours := func(n int) []any { return slices.Repeat([]any{filler}, n) }
		if note.minItems != nil {
			if _, err := parses(t, path, colours(*note.minItems)); err != nil {
				t.Errorf("%s: the fewest, %d, are refused: %v", path, *note.minItems, err)
			}
			if _, err := parses(t, path, colours(*note.minItems-1)); err == nil {
				t.Errorf("%s: fewer than %d were accepted", path, *note.minItems)
			}
		}
		if note.maxItems != nil {
			if _, err := parses(t, path, colours(*note.maxItems)); err != nil {
				t.Errorf("%s: the most, %d, are refused: %v", path, *note.maxItems, err)
			}
			if _, err := parses(t, path, colours(*note.maxItems+1)); err == nil {
				t.Errorf("%s: more than %d were accepted", path, *note.maxItems)
			}
		}
	}
}

func TestEveryPublishedColourFieldTakesAColourAndRefusesAnythingElse(t *testing.T) {
	for _, path := range slices.Sorted(maps.Keys(annotations())) {
		if annotations()[path].format != wmschema.Color {
			continue
		}
		for _, v := range []string{"#112233", "#11223344", "mauve"} {
			if _, err := parses(t, path, v); err != nil {
				t.Errorf("%s: %q is refused: %v", path, v, err)
			}
		}
		if _, err := parses(t, path, "not a colour"); err == nil {
			t.Errorf("%s: a non-colour was accepted", path)
		}
	}
}

func comparable(c Config) string {
	c.File = ""
	c.Slower = nil
	return fmt.Sprintf("%+v", c)
}

var writtenTogether = map[string]string{"decoration.shadow.color": "decoration.shadow.color_inactive"}

func required(path string) map[string]any {
	doc := map[string]any{}
	for _, other := range slices.Sorted(maps.Keys(requires[path])) {
		merge(doc, nested(other, requires[path][other]))
	}
	return doc
}

func withDefaults(paths ...string) map[string]any {
	doc := required(paths[0])
	for _, path := range paths {
		merge(doc, nested(path, annotations()[path].def))
	}
	return doc
}

func merge(into, from map[string]any) {
	for key, v := range from {
		have, isMap := into[key].(map[string]any)
		next, nextIsMap := v.(map[string]any)
		if isMap && nextIsMap {
			merge(have, next)
			continue
		}
		haveList, isList := into[key].([]any)
		nextList, nextIsList := v.([]any)
		if isList && nextIsList && len(haveList) == 1 && len(nextList) == 1 {
			haveItem, ok := haveList[0].(map[string]any)
			nextItem, nextOK := nextList[0].(map[string]any)
			if ok && nextOK {
				merge(haveItem, nextItem)
				continue
			}
			if !ok && !nextOK {
				into[key] = append(slices.Clone(haveList), nextList...)
				continue
			}
		}
		into[key] = v
	}
}

func TestSettingTheShadowColourAloneAlsoMovesTheInactiveOne(t *testing.T) {
	cfg, err := parses(t, "decoration.shadow.color", "#112233")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Decor.Shadow.Inactive != cfg.Decor.Shadow.Active {
		t.Fatalf("inactive %v, active %v", cfg.Decor.Shadow.Inactive, cfg.Decor.Shadow.Active)
	}
}

func TestEveryPublishedDefaultIsWhatTheConfigGetsWithoutTheKey(t *testing.T) {
	for _, accent := range []render.Straight{compositor.DefaultAccent, {R: 0x12, G: 0x34, B: 0x56, A: 0xff}} {
		parse := func(data []byte) (Config, error) {
			return ParseLayers(accent, noFiles, Layer{Source: SourceConfig, File: "schema.yaml", Data: data})
		}
		for _, path := range slices.Sorted(maps.Keys(annotations())) {
			def := annotations()[path].def
			if def == nil {
				continue
			}
			base, err := json.Marshal(required(path))
			if err != nil {
				t.Fatal(err)
			}
			without, err := parse(base)
			if err != nil {
				t.Fatalf("%s: the keys it needs are refused: %v", path, err)
			}
			want := comparable(without)
			paths := []string{path}
			if other, ok := writtenTogether[path]; ok {
				paths = append(paths, other)
			}
			data, err := json.Marshal(withDefaults(paths...))
			if err != nil {
				t.Fatal(err)
			}
			cfg, err := parse(data)
			if err != nil {
				t.Errorf("%s: the default %v is refused: %v", path, def, err)
				continue
			}
			if got := comparable(cfg); got != want {
				t.Errorf("%s: under the accent %v, writing the published default %v changes the config", path, accent, def)
			}
		}
	}
}

func TestADefaultThatDiffersWouldBeCaught(t *testing.T) {
	empty, err := Parse("schema.yaml", nil)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := parses(t, "gaps.inner", annotations()["gaps.inner"].def.(int)+1)
	if err != nil {
		t.Fatal(err)
	}
	if comparable(cfg) == comparable(empty) {
		t.Fatal("the comparison does not see a changed key")
	}
}

func TestTheSchemaCoversEveryKeyTheParserKnows(t *testing.T) {
	var root map[string]any
	if err := json.Unmarshal(Schema(), &root); err != nil {
		t.Fatal(err)
	}
	props, ok := root["properties"].(map[string]any)
	if !ok {
		t.Fatal("the schema's root has no properties")
	}
	if root["additionalProperties"] != false {
		t.Fatal("the schema's root accepts unknown keys, and the parser warns about them")
	}
	got := slices.Sorted(maps.Keys(props))
	want := slices.Sorted(maps.Keys(fieldNames(reflect.TypeFor[rawConfig]())))
	if !slices.Equal(got, want) {
		t.Fatalf("root keys %v, want %v", got, want)
	}
	if !strings.HasSuffix(root["$id"].(string), "schema/lys-wm-config.schema.json") {
		t.Fatalf("$id = %v", root["$id"])
	}
}

func TestTheActionFormatListsEveryActionTheParserKnows(t *testing.T) {
	var root map[string]any
	if err := json.Unmarshal(Schema(), &root); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"binds[].action", "submaps.*[].action", "gestures.swipe[].action", "gestures.pinch[].action", "gestures.hold[].action"} {
		node := schemaAt(t, root, path)
		listed, _ := node["x-lys-wm-actions"].([]any)
		if node["format"] != wmschema.Action || len(listed) != len(wm.Actions) {
			t.Fatalf("%s: format %v with %d actions, want %s with %d", path, node["format"], len(listed), wmschema.Action, len(wm.Actions))
		}
	}
	for _, a := range schemaActions() {
		if a.Args != "" {
			continue
		}
		bind := fmt.Sprintf("binds:\n  - {chord: SUPER + Q, action: %s}\n", a.Name)
		if _, err := Parse("t.yaml", []byte(bind)); err != nil && !strings.Contains(err.Error(), "mouse binds only") {
			t.Errorf("%s takes no arguments but a bind with it was refused: %v", a.Name, err)
		}
	}
	if _, err := Parse("t.yaml", []byte("binds:\n  - {chord: SUPER + Q, action: frobnicate}\n")); err == nil {
		t.Error("an action the list does not hold was accepted")
	}
}

func TestTheChordFormatIsWhatABindsChordTakes(t *testing.T) {
	var root map[string]any
	if err := json.Unmarshal(Schema(), &root); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"binds[].chord", "submaps.*[].chord"} {
		if got := schemaAt(t, root, path)["format"]; got != wmschema.Chord {
			t.Errorf("%s: format %v, want %s", path, got, wmschema.Chord)
		}
	}
	for _, chord := range []string{"SUPER + SHIFT + K", "CTRL + ALT + Delete", "SUPER + mouse:272", "XF86AudioRaiseVolume"} {
		if _, err := Parse("t.yaml", fmt.Appendf(nil, "binds:\n  - {chord: %q, action: kill}\n", chord)); err != nil {
			t.Errorf("%q: %v", chord, err)
		}
	}
}

func TestThePublishedEventsAndTheirStylesAreWhatTheParserTakes(t *testing.T) {
	var root map[string]any
	if err := json.Unmarshal(Schema(), &root); err != nil {
		t.Fatal(err)
	}
	listed, _ := schemaAt(t, root, "animations.events")["x-lys-wm-events"].([]any)
	if len(listed) != len(schemaEvents()) {
		t.Fatalf("the schema lists %d events, want %d", len(listed), len(schemaEvents()))
	}
	allStyles := map[string]bool{}
	for _, e := range schemaEvents() {
		for _, s := range e.Styles {
			allStyles[s] = true
		}
	}
	for _, e := range schemaEvents() {
		for _, s := range e.Styles {
			if _, err := Parse("t.yaml", fmt.Appendf(nil, "animations:\n  events:\n    %s:\n      style: %s\n", e.Name, s)); err != nil {
				t.Errorf("%s: the published style %s is refused: %v", e.Name, s, err)
			}
		}
		for _, s := range slices.Sorted(maps.Keys(allStyles)) {
			if slices.Contains(e.Styles, s) {
				continue
			}
			if _, err := Parse("t.yaml", fmt.Appendf(nil, "animations:\n  events:\n    %s:\n      style: %s\n", e.Name, s)); err == nil {
				t.Errorf("%s: the style %s it does not list was accepted", e.Name, s)
			}
		}
		if e.Parent != "" && !slices.ContainsFunc(schemaEvents(), func(p schemaEvent) bool { return p.Name == e.Parent }) {
			t.Errorf("%s: the parent %s is no event", e.Name, e.Parent)
		}
	}
}

func TestThePublishedBuiltInCurvesAreWhatTheParserKnows(t *testing.T) {
	var root map[string]any
	if err := json.Unmarshal(Schema(), &root); err != nil {
		t.Fatal(err)
	}
	listed, _ := schemaAt(t, root, "animations.curves")["x-lys-wm-curves"].([]any)
	if len(listed) == 0 || len(listed) != len(schemaCurves()) {
		t.Fatalf("the schema lists %d curves, want %d", len(listed), len(schemaCurves()))
	}
	for _, c := range schemaCurves() {
		if _, err := Parse("t.yaml", fmt.Appendf(nil, "animations:\n  events:\n    windows:\n      curve: %s\n", c.Name)); err != nil {
			t.Errorf("the built-in curve %s is refused: %v", c.Name, err)
		}
		var shape string
		switch {
		case c.Bezier != nil:
			shape = fmt.Sprintf("bezier: [%v, %v, %v, %v]", c.Bezier[0], c.Bezier[1], c.Bezier[2], c.Bezier[3])
		case c.Spring != nil:
			shape = fmt.Sprintf("spring: {stiffness: %v, damping: %v, mass: %v}", c.Spring.Stiffness, c.Spring.Damping, c.Spring.Mass)
		default:
			t.Fatalf("%s is published with no shape", c.Name)
		}
		if _, err := Parse("t.yaml", fmt.Appendf(nil, "animations:\n  curves:\n    own:\n      %s\n", shape)); err != nil {
			t.Errorf("%s's published shape %s is refused as a curve of its own: %v", c.Name, shape, err)
		}
		if _, err := Parse("t.yaml", fmt.Appendf(nil, "animations:\n  curves:\n    %s:\n      %s\n", c.Name, shape)); err == nil {
			t.Errorf("a curve of the user's named %s, a built-in name, was accepted", c.Name)
		}
	}
	if _, err := Parse("t.yaml", []byte("animations:\n  events:\n    windows:\n      curve: no_such_curve\n")); err == nil {
		t.Error("a curve neither built in nor defined was accepted")
	}
}
