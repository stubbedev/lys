package ipc

import (
	"slices"

	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/wm/internal/wm"
)

func sameOutput(a, b wmipc.Output) bool {
	a.Workspace, a.Focused = b.Workspace, b.Focused
	return a == b
}

func focusedOutput(s Snapshot) string {
	if i := slices.IndexFunc(s.Outputs, func(o wmipc.Output) bool { return o.Focused }); i >= 0 {
		return s.Outputs[i].Name
	}
	return ""
}

func Diff(prev, next Snapshot) []wmipc.Event {
	var out []wmipc.Event
	prevOutputs := make(map[string]wmipc.Output, len(prev.Outputs))
	for _, o := range prev.Outputs {
		prevOutputs[o.Name] = o
	}
	for _, o := range prev.Outputs {
		if !slices.ContainsFunc(next.Outputs, func(n wmipc.Output) bool { return n.Name == o.Name }) {
			out = append(out, wmipc.OutputEvent{Change: wmipc.OutputRemoved, Output: o})
		}
	}
	for _, o := range next.Outputs {
		p, ok := prevOutputs[o.Name]
		switch {
		case !ok:
			out = append(out, wmipc.OutputEvent{Change: wmipc.OutputAdded, Output: o})
		case !sameOutput(p, o):
			out = append(out, wmipc.OutputEvent{Change: wmipc.OutputChanged, Output: o})
		}
		if !ok || p.Workspace != o.Workspace {
			out = append(out, wmipc.WorkspaceEvent{Output: o.Name, Workspace: o.Workspace})
		}
	}
	if f := focusedOutput(next); f != "" && f != focusedOutput(prev) {
		out = append(out, wmipc.FocusedOutputEvent{Output: f})
	}
	prevWindows := make(map[wm.WindowID]wmipc.WindowDetails, len(prev.Windows))
	for _, w := range prev.Windows {
		prevWindows[w.ID] = w
	}
	nextWindows := make(map[wm.WindowID]bool, len(next.Windows))
	for _, w := range next.Windows {
		nextWindows[w.ID] = true
	}
	for _, w := range prev.Windows {
		if !nextWindows[w.ID] {
			out = append(out, wmipc.CloseEvent{Window: w.ID})
		}
	}
	for _, w := range next.Windows {
		p, ok := prevWindows[w.ID]
		if !ok {
			out = append(out, wmipc.OpenEvent{Window: w})
			continue
		}
		if p.Workspace != w.Workspace {
			out = append(out, wmipc.MoveEvent{Window: w.ID, Workspace: w.Workspace})
		}
		if p.Title != w.Title {
			out = append(out, wmipc.TitleEvent{Window: w.ID, Title: w.Title})
		}
		if p.AppID != w.AppID {
			out = append(out, wmipc.AppIDEvent{Window: w.ID, AppID: w.AppID})
		}
		if p.Rect != w.Rect || p.Output != w.Output {
			out = append(out, wmipc.RectEvent{Window: w.ID, Output: w.Output, Rect: w.Rect})
		}
		if iconSerial(p.Icon) != iconSerial(w.Icon) {
			out = append(out, wmipc.IconEvent{Window: w.ID, Icon: w.Icon})
		}
		if p.Urgent != w.Urgent {
			out = append(out, wmipc.UrgentEvent{Window: w.ID, Urgent: w.Urgent})
		}
		if p.Floating != w.Floating || p.Fullscreen != w.Fullscreen || p.Maximized != w.Maximized || p.ClientFullscreen != w.ClientFullscreen {
			out = append(out, wmipc.ModeEvent{Window: w.ID, Floating: w.Floating, Fullscreen: w.Fullscreen, Maximized: w.Maximized, ClientFullscreen: w.ClientFullscreen})
		}
		if p.Minimized != w.Minimized {
			out = append(out, wmipc.MinimizedEvent{Window: w.ID, Minimized: w.Minimized})
		}
		if p.Asleep != w.Asleep {
			out = append(out, wmipc.AsleepEvent{Window: w.ID, Asleep: w.Asleep})
		}
		if p.Pinned != w.Pinned {
			out = append(out, wmipc.PinEvent{Window: w.ID, Pinned: w.Pinned})
		}
		if p.SwallowedBy != w.SwallowedBy {
			out = append(out, wmipc.SwallowEvent{Window: w.ID, SwallowedBy: w.SwallowedBy})
		}
		if p.Unresponsive != w.Unresponsive {
			out = append(out, wmipc.UnresponsiveEvent{Window: w.ID, Unresponsive: w.Unresponsive})
		}
		if !samePointee(p.Stack, w.Stack) {
			out = append(out, wmipc.StackEvent{Window: w.ID, Stack: w.Stack})
		}
		if !samePointee(p.Group, w.Group) {
			out = append(out, wmipc.GroupEvent{Window: w.ID, Group: w.Group})
		}
	}
	was, hadFocus := prev.active()
	is, hasFocus := next.active()
	if hadFocus != hasFocus || was.ID != is.ID {
		e := wmipc.FocusEvent{}
		if hasFocus {
			e.Window = &is.ID
		}
		out = append(out, e)
	}
	out = appendScratchpadEvents(out, prev.Scratchpads, next.Scratchpads)
	out = appendLayerEvents(out, prev.Layers, next.Layers)
	for _, o := range next.ShowDesktop {
		if !slices.Contains(prev.ShowDesktop, o) {
			out = append(out, wmipc.ShowDesktopEvent{Output: o, On: true})
		}
	}
	for _, o := range prev.ShowDesktop {
		if !slices.Contains(next.ShowDesktop, o) {
			out = append(out, wmipc.ShowDesktopEvent{Output: o})
		}
	}
	if !slices.Equal(prev.MRU, next.MRU) {
		out = append(out, wmipc.MRUEvent{Windows: nonNil(next.MRU)})
	}
	if !samePointee(prev.Switcher, next.Switcher) {
		out = append(out, switcherEvent(next.Switcher))
	}
	if !sameBinds(prev.Binds, next.Binds) {
		out = append(out, wmipc.BindsEvent{Binds: nonNil(next.Binds)})
	}
	if prev.Submap != next.Submap {
		out = append(out, wmipc.SubmapEvent{Submap: next.Submap})
	}
	if layout := next.KeyboardLayouts.Layout(); prev.KeyboardLayouts.Layout() != layout {
		out = append(out, wmipc.LayoutEvent{Layout: layout})
	}
	if prev.Locks != next.Locks {
		out = append(out, wmipc.LocksEvent{Locks: next.Locks})
	}
	if prev.ReducedMotion != next.ReducedMotion {
		out = append(out, wmipc.ReducedMotionEvent{ReducedMotion: next.ReducedMotion})
	}
	if prev.Overview != next.Overview {
		out = append(out, wmipc.OverviewEvent{Open: next.Overview})
	}
	if prev.CastTarget != next.CastTarget {
		out = append(out, wmipc.CastTargetEvent{Target: next.CastTarget})
	}
	if prev.ConfigProblems.Rejected != next.ConfigProblems.Rejected || !slices.Equal(prev.ConfigProblems.Messages, next.ConfigProblems.Messages) {
		out = append(out, wmipc.ConfigProblemsEvent{ConfigProblems: listed(next.ConfigProblems)})
	}
	return out
}

func samePointee[T comparable](a, b *T) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}

func appendScratchpadEvents(out []wmipc.Event, prev, next []wmipc.Scratchpad) []wmipc.Event {
	for _, n := range next {
		if i := slices.IndexFunc(prev, func(p wmipc.Scratchpad) bool { return p.Name == n.Name }); i < 0 || prev[i] != n {
			out = append(out, wmipc.ScratchpadEvent{Scratchpad: n})
		}
	}
	for _, p := range prev {
		if !slices.ContainsFunc(next, func(n wmipc.Scratchpad) bool { return n.Name == p.Name }) {
			out = append(out, wmipc.ScratchpadEvent{Name: p.Name})
		}
	}
	return out
}

func appendLayerEvents(out []wmipc.Event, prev, next []wmipc.Layer) []wmipc.Event {
	for _, p := range prev {
		if !slices.ContainsFunc(next, func(n wmipc.Layer) bool { return n.ID == p.ID }) {
			out = append(out, layerEvent(wmipc.LayerClosed, p))
		}
	}
	for _, n := range next {
		if !slices.ContainsFunc(prev, func(p wmipc.Layer) bool { return p.ID == n.ID }) {
			out = append(out, layerEvent(wmipc.LayerOpened, n))
		}
	}
	return out
}

func layerEvent(change wmipc.LayerChange, l wmipc.Layer) wmipc.LayerEvent {
	return wmipc.LayerEvent{Change: change, ID: l.ID, Namespace: l.Namespace, Output: l.Output, Layer: l.Layer}
}

func switcherEvent(s *Switcher) wmipc.SwitcherEvent {
	if s == nil {
		return wmipc.SwitcherEvent{}
	}
	return wmipc.SwitcherEvent{Open: true, Selected: &s.Selected, Title: s.Title}
}
