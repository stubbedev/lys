package ipc

import (
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/wm/internal/wm"
)

type WatchState struct {
	Outputs         []wmipc.Output
	Scratchpads     []wmipc.Scratchpad
	ShowDesktop     []string
	Windows         []wmipc.WindowDetails
	Layers          []wmipc.Layer
	CastTarget      wmipc.CastTarget
	Binds           []wmipc.BindDetails
	MRU             []wm.WindowID
	Switcher        Switcher
	Submap          string
	KeyboardLayouts wmipc.KeyboardLayouts
	Locks           wmipc.Locks
	ReducedMotion   bool
	Overview        bool
	ConfigProblems  wmipc.ConfigProblems

	stacks []int
	groups []wmipc.Group
}

type Switcher struct {
	Selected wm.WindowID
	Title    string
}

func (s Switcher) open() bool { return s.Selected != 0 }

func (s *WatchState) AddWindow(w wmipc.WindowDetails, stack *int, group *wmipc.Group) {
	w.Stack, s.stacks = kept(s.stacks, stack)
	w.Group, s.groups = kept(s.groups, group)
	s.Windows = append(s.Windows, w)
}

func kept[T any](in []T, v *T) (*T, []T) {
	if v == nil {
		return nil, in
	}
	in = append(in, *v)
	return &in[len(in)-1], in
}

func (s *WatchState) reset() {
	*s = WatchState{
		Outputs:         emptied(s.Outputs),
		Scratchpads:     emptied(s.Scratchpads),
		ShowDesktop:     emptied(s.ShowDesktop),
		Windows:         emptied(s.Windows),
		Layers:          emptied(s.Layers),
		MRU:             emptied(s.MRU),
		KeyboardLayouts: wmipc.KeyboardLayouts{Names: emptied(s.KeyboardLayouts.Names)},
		stacks:          emptied(s.stacks),
		groups:          emptied(s.groups),
	}
}

func emptied[T any](s []T) []T {
	clear(s)
	return s[:0]
}

func (s *WatchState) active() *wmipc.WindowDetails {
	for i := range s.Windows {
		if s.Windows[i].Focused {
			return &s.Windows[i]
		}
	}
	return nil
}

func (s *WatchState) window(id wm.WindowID, near int) *wmipc.WindowDetails {
	if near < len(s.Windows) && s.Windows[near].ID == id {
		return &s.Windows[near]
	}
	for i := range s.Windows {
		if s.Windows[i].ID == id {
			return &s.Windows[i]
		}
	}
	return nil
}

func (s *WatchState) output(name string) *wmipc.Output {
	for i := range s.Outputs {
		if s.Outputs[i].Name == name {
			return &s.Outputs[i]
		}
	}
	return nil
}

func (s *WatchState) focusedOutput() string {
	for i := range s.Outputs {
		if s.Outputs[i].Focused {
			return s.Outputs[i].Name
		}
	}
	return ""
}

type Watched interface {
	FillWatchState(empty *WatchState)
}

type Follower struct {
	source Watched
	told   *WatchState
	spare  *WatchState
}

func NewFollower(source Watched) *Follower {
	return &Follower{source: source, told: &WatchState{}, spare: &WatchState{}}
}

func (f *Follower) CatchUp() {
	f.told.reset()
	f.source.FillWatchState(f.told)
}

func (f *Follower) State() []wmipc.Event {
	return appendDiff(nil, &WatchState{}, f.told)
}

func (f *Follower) AppendChanges(events []wmipc.Event) []wmipc.Event {
	f.spare.reset()
	f.source.FillWatchState(f.spare)
	events = appendDiff(events, f.told, f.spare)
	f.told, f.spare = f.spare, f.told
	return events
}
