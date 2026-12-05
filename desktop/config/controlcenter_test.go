package config

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestControlCenterDefaultsShowEverySectionAndOpenItsDropdown(t *testing.T) {
	c := Defaults().ControlCenter
	want := []ControlCenterSection{ControlCenterTiles, ControlCenterBrightness, ControlCenterSound, ControlCenterMicrophone, ControlCenterMedia}
	if got := c.Shown(); !slices.Equal(got, want) {
		t.Errorf("default sections = %v, want %v", got, want)
	}
	if c.LeftClick.Kind != ClickDropdown || c.LeftClick.Dropdown != "control-center" {
		t.Errorf("left-click = %+v, want dropdown:control-center", c.LeftClick)
	}
	if clicks, ok := Defaults().ModuleClicks("control-center"); !ok || clicks.LeftClick != c.LeftClick {
		t.Errorf("ModuleClicks(control-center) = %+v, %v, want the section's own bindings", clicks, ok)
	}
	if _, ok := Defaults().Dropdowns.ByName("control-center"); !ok {
		t.Error("the control-center dropdown has no size key")
	}
	if !slices.Contains(BuiltinModules, ModuleControlCenter) {
		t.Error("control-center is not a built-in module")
	}
}

func TestControlCenterSectionsLoadInTheirOrderEachOnce(t *testing.T) {
	cfg, err := LoadFile(writeConfig(t, "modules:\n  control-center:\n    sections: [media, tiles, media, sound]\n"))
	if err != nil {
		t.Fatalf("a valid sections list: %v", err)
	}
	want := []ControlCenterSection{ControlCenterMedia, ControlCenterTiles, ControlCenterSound}
	if got := cfg.ControlCenter.Shown(); !slices.Equal(got, want) {
		t.Errorf("shown = %v, want %v: the listed order, a repeat once at its first place, the rest left out", got, want)
	}
	cfg, err = LoadFile(writeConfig(t, "modules:\n  control-center:\n    sections: []\n"))
	if err != nil || len(cfg.ControlCenter.Shown()) != 0 {
		t.Errorf("an empty list: %v, %v, want no section", cfg.ControlCenter.Shown(), err)
	}
}

func TestAnUnknownControlCenterSectionIsAConfigError(t *testing.T) {
	cfg, err := LoadFile(writeConfig(t, "modules:\n  control-center:\n    sections: [tiles, wifi]\n"))
	var d Diagnostic
	const want = "unknown variant `wifi`, expected one of `tiles`, `sound`, `microphone`, `brightness`, `media`"
	if !errors.As(err, &d) || !strings.HasPrefix(d.Field("Field"), "modules.control-center.sections") || !strings.Contains(d.Field("Error"), want) {
		t.Fatalf("sections [tiles, wifi]: error %v, want %q at modules.control-center.sections", err, want)
	}
	if got := cfg.ControlCenter.Shown(); !slices.Equal(got, DefaultsControlCenter().Sections) {
		t.Errorf("sections after the error = %v, want the defaults kept", got)
	}
}
