package wm

import (
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/stubbedev/lys/lib/wmipc"
)

type Action interface {
	fmt.Stringer
	apply(s State, settings Settings) (State, []Effect, error)
}

type Effect interface {
	isEffect()
}

type DragMode uint8

const (
	DragMove DragMode = iota + 1
	DragResize
)

type ZoomMode uint8

const (
	ZoomIn ZoomMode = iota + 1
	ZoomOut
	ZoomReset
	ZoomSet
)

var zoomModes = []string{ZoomIn: "in", ZoomOut: "out", ZoomReset: "reset", ZoomSet: "set"}

const (
	MaxZoom         = 16.0
	DefaultZoomStep = 1.5
)

type OverviewMode uint8

const (
	OverviewToggle OverviewMode = iota + 1
	OverviewShow
	OverviewHide
)

var overviewModes = []string{OverviewToggle: "toggle", OverviewShow: "show", OverviewHide: "hide"}

func (m OverviewMode) String() string {
	return enumName(overviewModes, m, "OverviewMode")
}

type OverviewScope uint8

const (
	OverviewWorkspace OverviewScope = iota
	OverviewOutput
	OverviewApp
)

var overviewScopes = []string{OverviewWorkspace: "workspace", OverviewOutput: "output", OverviewApp: "app"}

func (s OverviewScope) String() string {
	return enumName(overviewScopes, s, "OverviewScope")
}

func ParseOverviewScope(s string) (OverviewScope, bool) {
	return parseEnum[OverviewScope](overviewScopes, s)
}

func OverviewScopeNames() []string {
	return slices.Clone(overviewScopes)
}

func (CloseWindowAction) isEffect()         {}
func (ExecAction) isEffect()                {}
func (CopyPrimaryAction) isEffect()         {}
func (SubmapAction) isEffect()              {}
func (DragAction) isEffect()                {}
func (ReloadAction) isEffect()              {}
func (DismissConfigNoticeAction) isEffect() {}
func (ExitAction) isEffect()                {}
func (NextLayoutAction) isEffect()          {}
func (SwitchLayoutAction) isEffect()        {}
func (StickyKeysAction) isEffect()          {}
func (SlowKeysAction) isEffect()            {}
func (GlobalAction) isEffect()              {}
func (DPMSAction) isEffect()                {}
func (MinimizeAction) isEffect()            {}
func (RestoreAction) isEffect()             {}
func (ZoomAction) isEffect()                {}

func (OverviewAction) isEffect() {}

func emit(s State, e Effect) (State, []Effect, error) {
	return s, []Effect{e}, nil
}

type Settings struct {
	Collapse          CollapsePolicy
	Autotile          Autotile
	Gaps              Gaps
	Focus             FocusSettings
	NewOverCover      CoverPolicy
	Scratchpads       map[ScratchpadName]ScratchpadSpec
	Peek              int
	FloatStep         int
	FloatPopupWindows bool
	Scroll            Scrolling
	Layout            LayoutKind
}

type WorkspaceTarget interface {
	fmt.Stringer
	resolve(s State) (WorkspaceID, error)
}

type RelativeWorkspace int

type PreviousWorkspace struct{}

func (id WorkspaceID) String() string {
	return strconv.Itoa(int(id))
}

func (id WorkspaceID) resolve(State) (WorkspaceID, error) {
	return id, nil
}

func (r RelativeWorkspace) String() string {
	return fmt.Sprintf("e%+d", int(r))
}

func (r RelativeWorkspace) resolve(s State) (WorkspaceID, error) {
	return s.relative(int(r), anyOutput)
}

type OutputRelativeWorkspace int

func (r OutputRelativeWorkspace) String() string {
	return fmt.Sprintf("m%+d", int(r))
}

func (r OutputRelativeWorkspace) resolve(s State) (WorkspaceID, error) {
	return s.relative(int(r), onOutput)
}

type EmptyWorkspace struct{}

func (EmptyWorkspace) String() string { return "empty" }

func (EmptyWorkspace) resolve(s State) (WorkspaceID, error) {
	return s.firstUnused(), nil
}

func (PreviousWorkspace) String() string { return "previous" }

func (PreviousWorkspace) resolve(s State) (WorkspaceID, error) {
	return s.previous()
}

type (
	FocusAction           struct{ Dir Direction }
	MoveAction            struct{ Dir Direction }
	WorkspaceAction       struct{ Target WorkspaceTarget }
	MoveToWorkspaceAction struct {
		Target WorkspaceTarget
		Follow bool
	}
	KillAction        struct{}
	FocusWindowAction struct{ ID WindowID }
	CloseWindowAction struct{ ID WindowID }
	ExecAction        struct{ Command string }
	CopyPrimaryAction struct{}
	MakeGroupAction   struct {
		Layout    Layout
		Ephemeral bool
	}
	SubmapAction     struct{ Name string }
	FloatAction      struct{}
	FullscreenAction struct {
		Switch Switch
		Fake   bool
	}
	MaximizeAction            struct{ Switch Switch }
	DragAction                struct{ Mode DragMode }
	ResizeAction              struct{ DX, DY int }
	ReloadAction              struct{}
	DismissConfigNoticeAction struct{}
	ExitAction                struct{}
	NextLayoutAction          struct{}
	SwitchLayoutAction        struct{ Index uint32 }
	StickyKeysAction          struct{ On bool }
	SlowKeysAction            struct{ Delay time.Duration }
	GlobalAction              struct{ AppID, ID string }
	DPMSAction                struct {
		Mode   Switch
		Output string
	}
	MinimizeAction struct{ ID WindowID }
	RestoreAction  struct{ ID WindowID }
	ZoomAction     struct {
		Mode   ZoomMode
		Factor float64
	}

	OverviewAction struct {
		Mode  OverviewMode
		Scope OverviewScope
	}
)

func optionalWindow(name string, id WindowID) string {
	if id == 0 {
		return name
	}
	return name + " " + strconv.FormatUint(uint64(id), 10)
}

func (a OverviewAction) String() string {
	if a.Scope == OverviewWorkspace {
		return "overview " + a.Mode.String()
	}
	return "overview " + a.Mode.String() + " " + a.Scope.String()
}

func (a OverviewAction) apply(s State, _ Settings) (State, []Effect, error) {
	return emit(s, a)
}

func (a MinimizeAction) String() string { return optionalWindow("minimize", a.ID) }
func (a RestoreAction) String() string  { return optionalWindow("restore", a.ID) }

func (a MinimizeAction) apply(s State, _ Settings) (State, []Effect, error) {
	id := a.ID
	if id == 0 {
		focused, ok := s.Focused()
		if !ok {
			return s, nil, nil
		}
		id = focused
	}
	if _, ok := s.WorkspaceOf(id); !ok {
		return State{}, nil, fmt.Errorf("minimize window %d: %w", id, ErrUnknownWindow)
	}
	return emit(s, MinimizeAction{ID: id})
}

func (a RestoreAction) apply(s State, _ Settings) (State, []Effect, error) {
	id := a.ID
	if id == 0 {
		last, ok := s.LastMinimized()
		if !ok {
			return s, nil, nil
		}
		id = last
	}
	if _, ok := s.WorkspaceOf(id); !ok {
		return State{}, nil, fmt.Errorf("restore window %d: %w", id, ErrUnknownWindow)
	}
	return emit(s, RestoreAction{ID: id})
}

func (a DPMSAction) String() string {
	if a.Output == "" {
		return "dpms " + a.Mode.String()
	}
	return "dpms " + a.Mode.String() + " " + a.Output
}

func (a DPMSAction) apply(s State, _ Settings) (State, []Effect, error) {
	return emit(s, a)
}

func (a ZoomAction) String() string {
	if a.Mode == ZoomReset || (a.Mode != ZoomSet && a.Factor == DefaultZoomStep) {
		return "zoom " + zoomModes[a.Mode]
	}
	return "zoom " + zoomModes[a.Mode] + " " + strconv.FormatFloat(a.Factor, 'g', -1, 64)
}

func (a ZoomAction) apply(s State, _ Settings) (State, []Effect, error) {
	return emit(s, a)
}

func (a ZoomAction) Next(current float64) float64 {
	next := 1.0
	switch a.Mode {
	case ZoomIn:
		next = current * a.Factor
	case ZoomOut:
		next = current / a.Factor
	case ZoomSet:
		next = a.Factor
	}
	return min(max(next, 1), MaxZoom)
}

func (a GlobalAction) String() string { return "global " + a.AppID + ":" + a.ID }

func (a GlobalAction) apply(s State, _ Settings) (State, []Effect, error) {
	return emit(s, a)
}

func (ReloadAction) String() string { return wmipc.ActionReload }

func (ExitAction) String() string { return "exit" }

func (a ExitAction) apply(s State, _ Settings) (State, []Effect, error) {
	return emit(s, a)
}

func (NextLayoutAction) String() string { return "nextlayout" }

func (a NextLayoutAction) apply(s State, _ Settings) (State, []Effect, error) {
	return emit(s, a)
}

func (a SwitchLayoutAction) String() string {
	return "switchlayout " + strconv.FormatUint(uint64(a.Index), 10)
}

func (a SwitchLayoutAction) apply(s State, _ Settings) (State, []Effect, error) {
	return emit(s, a)
}

func (a StickyKeysAction) String() string {
	return "stickykeys " + switchTo(a.On).String()
}

func (a StickyKeysAction) apply(s State, _ Settings) (State, []Effect, error) {
	return emit(s, a)
}

func (a SlowKeysAction) String() string {
	return "slowkeys " + strconv.FormatInt(a.Delay.Milliseconds(), 10)
}

func (a SlowKeysAction) apply(s State, _ Settings) (State, []Effect, error) {
	return emit(s, a)
}

func (a ReloadAction) apply(s State, _ Settings) (State, []Effect, error) {
	return emit(s, a)
}

func (DismissConfigNoticeAction) String() string { return "dismissconfignotice" }

func (a DismissConfigNoticeAction) apply(s State, _ Settings) (State, []Effect, error) {
	return emit(s, a)
}

func (a ResizeAction) String() string { return fmt.Sprintf("resizeactive %d %d", a.DX, a.DY) }

func (a ResizeAction) apply(s State, settings Settings) (State, []Effect, error) {
	return a.applyOn(s, Focus, settings)
}

func (a ResizeAction) applyOn(s State, on Target, _ Settings) (State, []Effect, error) {
	next, err := s.Resize(on, a.DX, a.DY)
	return next, nil, err
}

func (FloatAction) String() string { return "togglefloating" }
func switched(name string, sw Switch) string {
	if sw == SwitchToggle {
		return name
	}
	return name + " " + sw.String()
}

func (a FullscreenAction) String() string {
	text := switched("fullscreen", a.Switch)
	if a.Fake {
		text += " fake"
	}
	return text
}

func (a MaximizeAction) String() string { return switched("maximize", a.Switch) }
func (a DragAction) String() string {
	if a.Mode == DragResize {
		return "resizewindow"
	}
	return "movewindow"
}

func (a FloatAction) apply(s State, settings Settings) (State, []Effect, error) {
	return a.applyOn(s, Focus, settings)
}

func (FloatAction) applyOn(s State, on Target, settings Settings) (State, []Effect, error) {
	next, err := s.ToggleFloating(on, settings.Autotile)
	return next, nil, err
}

func (a FullscreenAction) apply(s State, settings Settings) (State, []Effect, error) {
	return a.applyOn(s, Focus, settings)
}

func (a FullscreenAction) applyOn(s State, on Target, _ Settings) (State, []Effect, error) {
	if a.Fake {
		next, err := s.SwitchFakeFullscreen(on, a.Switch)
		return next, nil, err
	}
	next, err := s.SwitchMode(on, ModeFullscreen, a.Switch)
	return next, nil, err
}

func (a MaximizeAction) apply(s State, settings Settings) (State, []Effect, error) {
	return a.applyOn(s, Focus, settings)
}

func (a MaximizeAction) applyOn(s State, on Target, _ Settings) (State, []Effect, error) {
	next, err := s.SwitchMode(on, ModeMaximized, a.Switch)
	return next, nil, err
}

func (a DragAction) apply(s State, _ Settings) (State, []Effect, error) {
	return emit(s, a)
}

func (a FocusAction) String() string     { return "focus " + a.Dir.String() }
func (a MoveAction) String() string      { return "move " + a.Dir.String() }
func (a WorkspaceAction) String() string { return "workspace " + a.Target.String() }
func (a MoveToWorkspaceAction) String() string {
	if a.Follow {
		return "movetoworkspace " + a.Target.String() + " follow"
	}
	return "movetoworkspace " + a.Target.String()
}
func (KillAction) String() string { return "kill" }
func (a FocusWindowAction) String() string {
	return "focuswindow " + strconv.FormatUint(uint64(a.ID), 10)
}

func (a CloseWindowAction) String() string {
	return "closewindow " + strconv.FormatUint(uint64(a.ID), 10)
}
func (a ExecAction) String() string      { return "exec " + a.Command }
func (CopyPrimaryAction) String() string { return "copyprimary" }
func (a MakeGroupAction) String() string {
	if a.Ephemeral {
		return "makegroup " + a.Layout.String() + " ephemeral"
	}
	return "makegroup " + a.Layout.String()
}

func (a SubmapAction) String() string {
	if a.Name == "" {
		return wmipc.ActionSubmap + " " + wmipc.SubmapReset
	}
	return wmipc.ActionSubmap + " " + a.Name
}

func (a SubmapAction) apply(s State, _ Settings) (State, []Effect, error) {
	return emit(s, a)
}

func (a FocusAction) apply(s State, _ Settings) (State, []Effect, error) {
	next, err := s.FocusDirection(a.Dir)
	return next, nil, err
}

func (a MoveAction) apply(s State, settings Settings) (State, []Effect, error) {
	return a.applyOn(s, Focus, settings)
}

func (a MoveAction) applyOn(s State, on Target, settings Settings) (State, []Effect, error) {
	next, err := s.MoveDirection(on, a.Dir, settings.Collapse, settings.FloatStep)
	return next, nil, err
}

func (a WorkspaceAction) apply(s State, _ Settings) (State, []Effect, error) {
	id, err := a.Target.resolve(s)
	if err != nil {
		return State{}, nil, err
	}
	next, err := s.SwitchWorkspace(id)
	return next, nil, err
}

func (a MoveToWorkspaceAction) apply(s State, settings Settings) (State, []Effect, error) {
	return a.applyOn(s, Focus, settings)
}

func (a MoveToWorkspaceAction) applyOn(s State, on Target, settings Settings) (State, []Effect, error) {
	id, err := a.Target.resolve(s)
	if err != nil {
		return State{}, nil, err
	}
	win, ok, err := s.windowOf(on)
	if err != nil || !ok {
		return s, nil, err
	}
	var next State
	if _, g := s.liftedOf(on); g != nil {
		next, err = s.moveFocusedNode(id)
	} else if a.Follow {
		next, err = s.MoveWindowToWorkspace(win, id, settings.Autotile)
	} else {
		next, err = s.keepingFocusOf(on, id, func(s State) (State, error) { return s.MoveWindowToWorkspace(win, id, settings.Autotile) })
	}
	if err != nil || !a.Follow {
		return next, nil, err
	}
	next, err = next.SwitchWorkspace(id)
	return next, nil, err
}

func (KillAction) apply(s State, _ Settings) (State, []Effect, error) {
	if _, g := s.lifted(); g != nil {
		ids := appendWindows(nil, g)
		effects := make([]Effect, len(ids))
		for i, id := range ids {
			effects[i] = CloseWindowAction{ID: id}
		}
		return s, effects, nil
	}
	id, ok := s.Focused()
	if !ok {
		return s, nil, nil
	}
	return s, []Effect{CloseWindowAction{ID: id}}, nil
}

func (a FocusWindowAction) apply(s State, _ Settings) (State, []Effect, error) {
	if s.Minimized(a.ID) {
		return emit(s, RestoreAction(a))
	}
	next, err := s.FocusWindow(a.ID, Raise)
	return next, nil, err
}

func (a CloseWindowAction) apply(s State, _ Settings) (State, []Effect, error) {
	if _, ok := s.WorkspaceOf(a.ID); !ok {
		return State{}, nil, fmt.Errorf("close window %d: %w", a.ID, ErrUnknownWindow)
	}
	return emit(s, a)
}

func (a ExecAction) apply(s State, _ Settings) (State, []Effect, error) {
	return emit(s, a)
}

func (a CopyPrimaryAction) apply(s State, _ Settings) (State, []Effect, error) {
	return emit(s, a)
}

func (a MakeGroupAction) apply(s State, settings Settings) (State, []Effect, error) {
	return a.applyOn(s, Focus, settings)
}

func (a MakeGroupAction) applyOn(s State, on Target, _ Settings) (State, []Effect, error) {
	next, err := s.withTree(on, func(t Tree) (Tree, bool) { return t.WrapNode(on, a.Layout, a.Ephemeral) })
	return next, nil, err
}

func Dispatch(s State, a Action, settings Settings) (State, []Effect, error) {
	next, effects, err := a.apply(s, settings)
	if err != nil {
		return State{}, nil, fmt.Errorf("wm: %s: %w", a, err)
	}
	return next, effects, nil
}
