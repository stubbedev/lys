package wmchord

import (
	"strings"
	"testing"
)

func TestAModifierIsNamedInAnyCase(t *testing.T) {
	names := map[Modifier][]string{
		Super:   {"SUPER", "Super", "mod4", "WIN", "logo"},
		Control: {"CTRL", "control"},
		Alt:     {"alt", "MOD1"},
		Shift:   {"SHIFT", "shift"},
	}
	for _, m := range Modifiers() {
		for _, name := range names[m] {
			if got, ok := Named(name); !ok || got != m {
				t.Errorf("Named(%q) = %v, %v, want %v", name, got, ok, m)
			}
			if got, ok := Tapped(name); !ok || got != m {
				t.Errorf("Tapped(%q) = %v, %v, want %v", name, got, ok, m)
			}
		}
	}
	for _, name := range []string{"", "HYPER", "Super_L", "Q", "SUPER "} {
		if got, ok := Named(name); ok {
			t.Errorf("Named(%q) = %v, want none", name, got)
		}
	}
}

func TestATapIsAlsoNamedByTheModifiersKeys(t *testing.T) {
	for name, want := range map[string]Modifier{
		"Super_L": Super, "Super_R": Super, "Control_L": Control, "Control_R": Control,
		"Alt_L": Alt, "Alt_R": Alt, "Shift_L": Shift, "Shift_R": Shift,
	} {
		for _, spelled := range []string{name, strings.ToUpper(name), strings.ToLower(name)} {
			if got, ok := Tapped(spelled); !ok || got != want {
				t.Errorf("Tapped(%q) = %v, %v, want %v", spelled, got, ok, want)
			}
		}
	}
	for _, name := range []string{"", "Return", "Meta_L", "Hyper_L", "mouse_up"} {
		if got, ok := Tapped(name); ok {
			t.Errorf("Tapped(%q) = %v, want none", name, got)
		}
	}
}
