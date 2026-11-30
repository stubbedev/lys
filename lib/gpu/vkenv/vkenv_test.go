package vkenv

import (
	"slices"
	"testing"
)

func TestChosenNamesEachDriverPickingVariableSet(t *testing.T) {
	env := map[string]string{
		"VK_DRIVER_FILES":          "/lvp_icd.json",
		"VK_LOADER_DRIVERS_SELECT": "nvidia_*",
		"VK_ADD_LAYER_PATH":        "/layers",
		"LIBGL_ALWAYS_SOFTWARE":    "1",
	}
	got := Chosen(func(k string) string { return env[k] })
	want := []string{"VK_LOADER_DRIVERS_SELECT=nvidia_*", "VK_DRIVER_FILES=/lvp_icd.json"}
	if !slices.Equal(got, want) {
		t.Errorf("Chosen = %q, want %q", got, want)
	}
	if got := Chosen(func(string) string { return "" }); len(got) != 0 {
		t.Errorf("Chosen with nothing set = %q, want none", got)
	}
}
