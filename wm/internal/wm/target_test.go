package wm

import (
	"errors"
	"image"
	"slices"
	"testing"
)

const (
	focusedWin   WindowID = 1
	tiledWin     WindowID = 2
	elsewhereWin WindowID = 4
	scratchWin   WindowID = 5
	minimizedWin WindowID = 6
	terminalWin  WindowID = 7
	swallowerWin WindowID = 9
	unknownWin   WindowID = 99
)

func desk(t *testing.T) State {
	t.Helper()
	s := twoOutputs(t)
	for _, id := range []WindowID{focusedWin, tiledWin, 3, elsewhereWin, scratchWin, minimizedWin, terminalWin} {
		s = ok(t)(s.MapWindow(id, Autotile{}))
	}
	s = ok(t)(s.MoveWindowToWorkspace(elsewhereWin, 2, Autotile{}))
	s = ok(t)(s.MoveWindowToScratchpad(scratchWin, "notes", ScratchpadSpec{}, Autotile{}))
	s = ok(t)(s.Minimize(minimizedWin, image.Rect(0, 0, 10, 10)))
	s = ok(t)(s.Open(swallowerWin, Opening{Swallow: terminalWin}))
	return ok(t)(s.FocusWindow(focusedWin, Raise))
}

func dispatchOn(t *testing.T, s State, id WindowID, text string) (State, error) {
	t.Helper()
	a, err := ParseAction(text)
	if err != nil {
		t.Fatal(err)
	}
	on, isWindowAction := a.(WindowAction)
	if !isWindowAction {
		t.Fatalf("%s acts on no window", text)
	}
	next, _, err := Dispatch(s, OnWindowAction{Window: id, Action: on}, Settings{Collapse: CollapseEmptySplits, Autotile: Autotile{}})
	return next, err
}

func TestEveryActionOnAWindowTakesOneANameCanGive(t *testing.T) {
	for _, text := range []string{
		"togglefloating", "fullscreen", "fullscreen on fake", "maximize", "pin", "swallow", "move left", "moveout", "swap left",
		"resizeactive 10 0", "place left", "movetoworkspace 3", "movetooutput right", "movetoscratchpad notes", "makegroup v",
		"changegroup tab", "locktab", "equalize", "consume left", "expel", "center", "columnwidth 50%", "columndisplay tab",
	} {
		a, err := ParseAction(text)
		if err != nil {
			t.Fatal(err)
		}
		if _, isWindowAction := a.(WindowAction); !isWindowAction {
			t.Errorf("%s takes no window", text)
		}
	}
}

func TestAnActionOnANamedWindowLeavesTheFocusWhereItIs(t *testing.T) {
	before := desk(t)
	shown := treeOf(t, before, 1)
	for _, tc := range []struct {
		action string
		on     WindowID
		did    func(State) bool
	}{
		{"togglefloating", tiledWin, func(s State) bool { return s.Floats(tiledWin) }},
		{"place left", tiledWin, func(s State) bool { return s.Floats(tiledWin) }},
		{"pin", tiledWin, func(s State) bool { return s.Pinned(tiledWin) }},
		{"move right", tiledWin, func(s State) bool { return treeOf(t, s, 1) != shown }},
		{"swap right", tiledWin, func(s State) bool { return treeOf(t, s, 1) != shown }},
		{"makegroup v", tiledWin, func(s State) bool { return treeOf(t, s, 1) != shown }},
		{"movetoworkspace 3", tiledWin, func(s State) bool { ws, _ := s.WorkspaceOf(tiledWin); return ws == 3 }},
		{"movetoworkspace 1", elsewhereWin, func(s State) bool { ws, _ := s.WorkspaceOf(elsewhereWin); return ws == 1 }},
		{"move left", elsewhereWin, func(s State) bool { ws, _ := s.WorkspaceOf(elsewhereWin); return ws == 1 }},
		{"movetoscratchpad notes", tiledWin, func(s State) bool { ws, _ := s.WorkspaceOf(tiledWin); return ws < 0 }},
		{"togglefloating", scratchWin, func(s State) bool { return s.Floats(scratchWin) }},
		{"swallow off", swallowerWin, func(s State) bool { _, hidden := s.SwallowedBy(terminalWin); return !hidden }},
	} {
		after, err := dispatchOn(t, before, tc.on, tc.action)
		if err != nil {
			t.Errorf("%s on %d: %v", tc.action, tc.on, err)
			continue
		}
		if focused, _ := after.Focused(); focused != focusedWin || after.FocusedOutput() != before.FocusedOutput() || !slices.Equal(active(after), active(before)) {
			t.Errorf("%s on %d moved the focus to window %d on %s, workspaces %v; want window %d on %s, workspaces %v",
				tc.action, tc.on, focused, after.FocusedOutput(), active(after), focusedWin, before.FocusedOutput(), active(before))
		}
		if !tc.did(after) {
			t.Errorf("%s on %d did nothing to it", tc.action, tc.on)
		}
		if after.ScratchOn("DP-1") != before.ScratchOn("DP-1") {
			t.Errorf("%s on %d showed a scratchpad", tc.action, tc.on)
		}
	}
}

func TestAnActionOnTheFocusedWindowByNameIsTheActionOnTheFocus(t *testing.T) {
	s := twoOutputs(t)
	s = ok(t)(s.MapWindow(1, Autotile{}))
	s = ok(t)(s.MapWindow(2, Autotile{}))
	byName, err := dispatchOn(t, s, 2, "move right")
	if err != nil {
		t.Fatal(err)
	}
	focusedIs(t, byName, "DP-2", 2)
	if want := treeOf(t, run(t, s, "move right"), 1); treeOf(t, byName, 1) != want {
		t.Fatalf("by name the workspace is %s, want %s", treeOf(t, byName, 1), want)
	}
}

func TestAWindowThatCoversItsWorkspaceHasItsFocus(t *testing.T) {
	after, err := dispatchOn(t, desk(t), tiledWin, "fullscreen on")
	if err != nil {
		t.Fatal(err)
	}
	if focused, _ := after.Focused(); !after.Fullscreen(tiledWin) || focused != tiledWin {
		t.Fatalf("fullscreen of window %d: fullscreen %t, focus on %d", tiledWin, after.Fullscreen(tiledWin), focused)
	}
}

func TestAnActionOnAWindowItCannotApplyToFailsAndChangesNothing(t *testing.T) {
	for _, tc := range []struct {
		action string
		on     WindowID
		want   error
	}{
		{"togglefloating", unknownWin, ErrUnknownWindow},
		{"move left", unknownWin, ErrUnknownWindow},
		{"makegroup v", unknownWin, ErrUnknownWindow},
		{"movetoworkspace 3", unknownWin, ErrUnknownWindow},
		{"columnwidth 50%", unknownWin, ErrUnknownWindow},
		{"togglefloating", terminalWin, ErrSwallowedWindow},
		{"move left", terminalWin, ErrSwallowedWindow},
		{"pin", terminalWin, ErrSwallowedWindow},
		{"move left", minimizedWin, ErrMinimizedWindow},
		{"makegroup v", minimizedWin, ErrMinimizedWindow},
		{"togglefloating", minimizedWin, ErrMinimizedWindow},
		{"resizeactive 10 0", minimizedWin, ErrMinimizedWindow},
		{"fullscreen on", minimizedWin, ErrMinimizedWindow},
	} {
		if next, err := dispatchOn(t, desk(t), tc.on, tc.action); !errors.Is(err, tc.want) || next.outputs != nil {
			t.Errorf("%s on %d: %v and a state with %d outputs, want %v and none", tc.action, tc.on, err, len(next.outputs), tc.want)
		}
	}
}
