package wm

import (
	"fmt"
	"regexp"
	"strings"
)

type SummonAction struct {
	AppID   *regexp.Regexp
	Command string
}

func (SummonAction) isEffect() {}

func (a SummonAction) String() string { return "summon " + a.AppID.String() + " " + a.Command }

func (a SummonAction) apply(s State, _ Settings) (State, []Effect, error) {
	return emit(s, a)
}

func parseSummon(spec ActionSpec, args []string, rest string) (Action, error) {
	if len(args) < 2 {
		return nil, badArgs(spec, "needs an app_id pattern and a command")
	}
	re, err := regexp.Compile(args[0])
	if err != nil {
		return nil, badArgs(spec, "app_id pattern %q: %v", args[0], err)
	}
	return SummonAction{AppID: re, Command: strings.TrimSpace(strings.TrimPrefix(rest, args[0]))}, nil
}

func (s State) Summon(id WindowID, at Autotile, st Stacking) (State, error) {
	ws, ok := s.ActiveOn(s.focused)
	if !ok {
		return State{}, fmt.Errorf("summon window %d: %w", id, ErrUnknownOutput)
	}
	pinned := s.Pinned(id)
	next, err := s.Restore(id, at)
	if err != nil {
		return State{}, err
	}
	if next, err = next.MoveWindowToWorkspace(id, ws, at); err != nil {
		return State{}, err
	}
	if pinned {
		if next, err = next.SetPinned(id, true); err != nil {
			return State{}, err
		}
	}
	return next.FocusWindow(id, st)
}
