package wmipc

import (
	"slices"
	"testing"
)

func TestKeyboardLayoutsNameTheActiveLayout(t *testing.T) {
	names := []string{"English (US)", "Danish"}
	for _, tc := range []struct {
		layouts KeyboardLayouts
		want    Layout
	}{
		{KeyboardLayouts{Names: names}, Layout{Name: "English (US)"}},
		{KeyboardLayouts{Names: names, Active: 1}, Layout{Index: 1, Name: "Danish"}},
		{KeyboardLayouts{Names: names, Active: 2}, Layout{Index: 2}},
		{KeyboardLayouts{}, Layout{}},
	} {
		if got := tc.layouts.Layout(); got != tc.want {
			t.Errorf("%+v names the active layout %+v, want %+v", tc.layouts, got, tc.want)
		}
	}
}

func TestAWorkspaceLayoutNamesItsTreeDepthFirstThenItsFloatingWindows(t *testing.T) {
	l := WorkspaceLayout{
		Tiled: &TreeGroup{Layout: "h", Children: []TreeChild{
			{Ratio: 1, Group: &TreeGroup{Layout: "v", Children: []TreeChild{{Ratio: 1, Window: 3}, {Ratio: 1, Window: 1}}}},
			{Ratio: 1, Window: 2},
		}},
		Floating: []FloatingWindow{{Window: 9}},
	}
	if got := l.Windows(); !slices.Equal(got, []WindowID{3, 1, 2, 9}) {
		t.Fatalf("Windows = %v", got)
	}
	if got := (WorkspaceLayout{}).Windows(); len(got) != 0 {
		t.Fatalf("an empty layout names %v", got)
	}
}

func TestAVirtualOutputTakesTheLowestFreeName(t *testing.T) {
	for want, taken := range map[string][]string{
		"VIRT-1": nil,
		"VIRT-2": {"VIRT-1", "VIRT-3", "DP-1"},
		"VIRT-3": {"VIRT-2", "VIRT-1"},
	} {
		if got := FreeOutputName(func(name string) bool { return slices.Contains(taken, name) }); got != want {
			t.Errorf("with %q taken: %s, want %s", taken, got, want)
		}
	}
}
