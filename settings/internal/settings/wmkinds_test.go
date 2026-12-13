package settings

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/config"

	"github.com/stubbedev/lys/settings/internal/wmconfig"
)

func TestEveryKindOfLysWMKeyHasAnEditor(t *testing.T) {
	for _, kind := range wmconfig.Kinds() {
		v := wmKindOf(wmconfig.Field{Kind: kind})
		if v.meta == nil || v.choices == nil || v.leaf == nil || v.card == nil {
			t.Errorf("the kind %d edits as %+v", kind, v)
		}
	}
}

func TestAKindLysWMNeverNamedHasNoEditor(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("an unknown kind found an editor")
		}
	}()
	wmKindOf(wmconfig.Field{Kind: wmconfig.Kinds()[len(wmconfig.Kinds())-1] + 1})
}

func TestAKeysKindNamesItsChoicesAndItsEditorsView(t *testing.T) {
	for _, tc := range []struct {
		f       wmconfig.Field
		choices []any
		kind    config.FieldKind
		start   any
	}{
		{wmconfig.Field{Kind: wmconfig.Bool, HasDefault: true}, nil, config.FieldBool, true},
		{wmconfig.Field{Kind: wmconfig.Bool}, []any{true, false}, config.FieldBool, true},
		{wmconfig.Field{Kind: wmconfig.Enum, Variants: []any{"a", "b"}}, []any{"a", "b"}, config.FieldOther, nil},
		{wmconfig.Field{Kind: wmconfig.Int}, nil, config.FieldInt, nil},
		{wmconfig.Field{Kind: wmconfig.Float}, nil, config.FieldFloat, nil},
		{wmconfig.Field{Kind: wmconfig.Text, Format: "color"}, nil, config.FieldText, nil},
		{wmconfig.Field{Kind: wmconfig.Composite}, nil, config.FieldOther, nil},
	} {
		v := wmKindOf(tc.f)
		choices, ok := v.choices(tc.f)
		if !slices.Equal(choices, tc.choices) || ok != (tc.choices != nil) {
			t.Errorf("%+v offers %v, %v; want %v", tc.f, choices, ok, tc.choices)
		}
		if meta := v.meta(config.FieldMeta{}, tc.f, "k"); meta.Kind != tc.kind {
			t.Errorf("%+v reads as %v, want %v", tc.f, meta.Kind, tc.kind)
		}
		if v.start != tc.start {
			t.Errorf("%+v starts at %v, want %v", tc.f, v.start, tc.start)
		}
	}
	text := wmconfig.Field{Kind: wmconfig.Text, Format: "color"}
	if meta := wmKindOf(text).meta(config.FieldMeta{}, text, "k"); meta.Type != "color" {
		t.Errorf("a text key reads as type %q, want its format", meta.Type)
	}
	named := wmconfig.Field{Kind: wmconfig.NamedOrWhole, Variants: []any{"left"}}
	if meta := wmKindOf(named).meta(config.FieldMeta{}, named, "button"); meta.Kind != config.FieldOther || !slices.Equal(meta.Variants, []string{"left"}) || meta.Type != "WmButton" {
		t.Errorf("a named-or-whole key reads as %+v", meta)
	}
}
