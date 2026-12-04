package wm

import (
	"errors"
	"image"
	"testing"
)

func summoned(t *testing.T, s State, id WindowID) {
	t.Helper()
	want, _ := s.ActiveOn(s.FocusedOutput())
	if ws, ok := s.WorkspaceOf(id); !ok || ws != want {
		t.Fatalf("window %d is on workspace %d, want the shown %d", id, ws, want)
	}
	if focused, ok := s.Focused(); !ok || focused != id {
		t.Fatalf("focus is on %d, want the summoned %d", focused, id)
	}
}

func TestSummonBringsAWindowToTheShownWorkspaceAndFocusesIt(t *testing.T) {
	s := ok(t)(State{}.AddOutput("DP-1", left, left))
	s = ok(t)(s.MapWindow(1, Autotile{}))
	s = ok(t)(s.SwitchWorkspace(2))
	s = ok(t)(s.MapWindow(2, Autotile{}))
	s = ok(t)(s.Summon(1, Autotile{}, Raise))
	summoned(t, s, 1)
	if _, ok := s.Workspace(1); ok {
		t.Fatal("the workspace the window left empty stayed")
	}
}

func TestSummonOfAWindowAlreadyShownOnlyFocusesIt(t *testing.T) {
	s := ok(t)(State{}.AddOutput("DP-1", left, left))
	s = ok(t)(s.MapWindow(1, Autotile{}))
	s = ok(t)(s.MapWindow(2, Autotile{}))
	before := s.Workspaces()
	s = ok(t)(s.Summon(1, Autotile{}, Raise))
	summoned(t, s, 1)
	if after := s.Workspaces(); len(after) != len(before) || len(after[0].Tree.Windows()) != 2 {
		t.Fatalf("workspaces %+v, want the one with both windows", after)
	}
}

func TestSummonBringsAMinimizedWindowBack(t *testing.T) {
	s := ok(t)(State{}.AddOutput("DP-1", left, left))
	s = ok(t)(s.MapWindow(1, Autotile{}))
	s = ok(t)(s.Minimize(1, image.Rect(0, 0, 100, 100)))
	s = ok(t)(s.SwitchWorkspace(3))
	s = ok(t)(s.Summon(1, Autotile{}, Raise))
	summoned(t, s, 1)
	if s.Minimized(1) {
		t.Fatal("the summoned window stayed minimized")
	}
}

func TestSummonKeepsAPinnedWindowPinned(t *testing.T) {
	s := ok(t)(State{}.AddOutput("DP-1", left, left))
	s = ok(t)(s.AddOutput("DP-2", right, right))
	s = ok(t)(s.FocusOutput("DP-1"))
	s = ok(t)(s.MapWindow(1, Autotile{}))
	s = ok(t)(s.SetPinned(1, true))
	s = ok(t)(s.FocusOutput("DP-2"))
	s = ok(t)(s.Summon(1, Autotile{}, Raise))
	summoned(t, s, 1)
	if !s.Pinned(1) {
		t.Fatal("the summoned window lost its pin")
	}
}

func TestSummonFailsForAnUnknownWindowOrWithoutAnOutput(t *testing.T) {
	s := ok(t)(State{}.AddOutput("DP-1", left, left))
	if _, err := s.Summon(9, Autotile{}, Raise); !errors.Is(err, ErrUnknownWindow) {
		t.Fatalf("summoning an unknown window: %v, want ErrUnknownWindow", err)
	}
	if _, err := (State{}).Summon(1, Autotile{}, Raise); !errors.Is(err, ErrUnknownOutput) {
		t.Fatalf("summoning without an output: %v, want ErrUnknownOutput", err)
	}
}
