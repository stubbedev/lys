package wm

import (
	"errors"
	"fmt"
)

type Target struct{ window WindowID }

var Focus Target

func OnWindow(id WindowID) Target { return Target{window: id} }

func (on Target) named() bool { return on.window != 0 }

var (
	ErrSwallowedWindow = errors.New("wm: the window is swallowed")
	ErrMinimizedWindow = errors.New("wm: the window is minimized")
)

type WindowAction interface {
	Action
	applyOn(s State, on Target, settings Settings) (State, []Effect, error)
}

type OnWindowAction struct {
	Window WindowID
	Action WindowAction
}

func (a OnWindowAction) String() string { return a.Action.String() }

func (a OnWindowAction) apply(s State, settings Settings) (State, []Effect, error) {
	return a.Action.applyOn(s, s.targetOf(a.Window), settings)
}

func (s State) targetOf(id WindowID) Target {
	if focused, ok := s.Focused(); ok && focused == id {
		if _, g := s.lifted(); g == nil {
			return Focus
		}
	}
	return OnWindow(id)
}

func (s *State) holder(id WindowID) (*Workspace, error) {
	if _, hidden := s.hiddenBy(id); hidden {
		return nil, fmt.Errorf("window %d: %w", id, ErrSwallowedWindow)
	}
	w := s.workspaceHolding(id)
	switch {
	case w == nil:
		return nil, fmt.Errorf("window %d: %w", id, ErrUnknownWindow)
	case w.minimizedIndex(id) >= 0:
		return nil, fmt.Errorf("window %d: %w", id, ErrMinimizedWindow)
	}
	return w, nil
}

func (s *State) workspaceOf(on Target) (*Workspace, error) {
	if !on.named() {
		return s.activeWorkspace(), nil
	}
	return s.holder(on.window)
}

func (s State) windowOf(on Target) (WindowID, bool, error) {
	if !on.named() {
		id, ok := s.Focused()
		return id, ok, nil
	}
	if _, err := s.holder(on.window); err != nil {
		return 0, false, err
	}
	return on.window, true, nil
}

func (s State) liftedOf(on Target) (*Workspace, *Group) {
	if on.named() {
		return nil, nil
	}
	return s.lifted()
}

func (w *Workspace) keepFocus(on Target, had WindowID, hadOne bool) error {
	if !on.named() || !hadOne || !w.contains(had) {
		return nil
	}
	if now, ok := w.focused(); ok && now == had {
		return nil
	}
	return w.focus(had, KeepStacking)
}

func (t Tree) at(on Target) ([]*Group, []int, bool) {
	if on.named() {
		return t.path(on.window)
	}
	if _, ok := t.Focused(); !ok {
		return nil, nil, false
	}
	groups, idx := t.focusPath()
	return groups, idx, true
}

func (t Tree) focusedNode() Node { return t.nodeAt(t.focusPath()) }

func (t *Tree) keepFocus(on Target, had Node) {
	if !on.named() || !t.holds(had) {
		return
	}
	t.focusNode(had)
}

func (t Tree) holds(n Node) bool {
	switch n := n.(type) {
	case Window:
		return t.Contains(n.ID)
	case *Group:
		groups, _ := t.groupPath(n)
		return groups != nil
	}
	return false
}

func (s State) keepingFocusOf(on Target, ws WorkspaceID, act func(State) (State, error)) (State, error) {
	var had WindowID
	hadOne := false
	if w := s.workspace(ws); w != nil {
		had, hadOne = w.focused()
	}
	next, err := act(s)
	if err != nil || !on.named() {
		return next, err
	}
	next = next.clone()
	w := next.workspace(ws)
	if w == nil {
		return next, nil
	}
	return next, w.keepFocus(on, had, hadOne)
}

func (s State) carryToOutput(on Target, id WindowID, output string) (State, error) {
	if !on.named() {
		return s.MoveWindowToOutput(id, output, Autotile{})
	}
	o := s.output(output)
	if o == nil {
		return State{}, fmt.Errorf("move window %d to %s: %w", id, output, ErrUnknownOutput)
	}
	return s.keepingFocusOf(on, o.Active, func(s State) (State, error) { return s.MoveWindowToWorkspace(id, o.Active, Autotile{}) })
}
