package wmipc

import (
	"iter"
	"slices"
)

// Event is one event of the watch stream: the fields its line carries
// beside its kind.
type Event interface {
	kind() EventKind
}

// KindOf is the kind of an Event or a CaptureEvent.
func KindOf[K ~string](e interface{ kind() K }) K { return e.kind() }

// OutputChange is what an output event says happened to its output.
type OutputChange string

// The output changes.
const (
	OutputAdded   OutputChange = "added"
	OutputRemoved OutputChange = "removed"
	OutputChanged OutputChange = "changed"
)

// EventKind names one event of the watch stream.
type EventKind string

// The watch events.
const (
	EventOutput         EventKind = "output"
	EventWorkspace      EventKind = "workspace"
	EventFocusedOutput  EventKind = "focused_output"
	EventOpen           EventKind = "open"
	EventClose          EventKind = "close"
	EventMove           EventKind = "move"
	EventTitle          EventKind = "title"
	EventAppID          EventKind = "app_id"
	EventRect           EventKind = "rect"
	EventIcon           EventKind = "icon"
	EventUrgent         EventKind = "urgent"
	EventMinimized      EventKind = "minimized"
	EventAsleep         EventKind = "asleep"
	EventMode           EventKind = "mode"
	EventUnresponsive   EventKind = "unresponsive"
	EventPin            EventKind = "pin"
	EventSwallow        EventKind = "swallow"
	EventStack          EventKind = "stack"
	EventFocus          EventKind = "focus"
	EventSubmap         EventKind = "submap"
	EventLayout         EventKind = "layout"
	EventLocks          EventKind = "locks"
	EventReducedMotion  EventKind = "reduced_motion"
	EventDispatch       EventKind = "dispatch"
	EventOverview       EventKind = "overview"
	EventConfigProblems EventKind = "config_problems"
	EventWindowMenu     EventKind = "window_menu"
	EventShowDesktop    EventKind = "show_desktop"
	EventScratchpad     EventKind = "scratchpad"
	EventLayer          EventKind = "layer"
	EventGroup          EventKind = "group"
	EventBell           EventKind = "bell"
	EventCastTarget     EventKind = "cast_target"
	EventBinds          EventKind = "binds"
	EventMRU            EventKind = "mru"
	EventSwitcher       EventKind = "switcher"
)

// Kinds is a choice of events of the watch stream: every one when it
// names none.
type Kinds []EventKind

// Include reports whether kind is among the chosen.
func (k Kinds) Include(kind EventKind) bool { return len(k) == 0 || slices.Contains(k, kind) }

// Union is every event that one of the choices includes, each kind once
// and in the order of their names.
func Union(choices iter.Seq[Kinds]) Kinds {
	var all Kinds
	for kinds := range choices {
		if len(kinds) == 0 {
			return nil
		}
		all = append(all, kinds...)
	}
	slices.Sort(all)
	return slices.Compact(all)
}

// LayerChange is what a layer event says happened to its surface.
type LayerChange string

// The layer changes.
const (
	LayerOpened LayerChange = "open"
	LayerClosed LayerChange = "close"
)

type (
	// OutputEvent is an output that appeared, went or changed.
	OutputEvent struct {
		Change OutputChange `json:"change"`
		Output Output       `json:"output"`
	}
	// WorkspaceEvent is an output that shows another workspace.
	WorkspaceEvent struct {
		Output    string `json:"output"`
		Workspace int    `json:"workspace"`
	}
	// FocusedOutputEvent is the focus moving to another output.
	FocusedOutputEvent struct {
		Output string `json:"output"`
	}
	// OpenEvent is a window that mapped.
	OpenEvent struct {
		Window WindowDetails `json:"window"`
	}
	// CloseEvent is a window that unmapped.
	CloseEvent struct {
		Window WindowID `json:"window"`
	}
	// MoveEvent is a window that moved to another workspace.
	MoveEvent struct {
		Window    WindowID `json:"window"`
		Workspace int      `json:"workspace"`
	}
	// TitleEvent is a window whose title changed.
	TitleEvent struct {
		Window WindowID `json:"window"`
		Title  string   `json:"title"`
	}
	// AppIDEvent is a window whose app ID changed.
	AppIDEvent struct {
		Window WindowID `json:"window"`
		AppID  string   `json:"app_id"`
	}
	// RectEvent is a window that moved, was resized or changed output.
	RectEvent struct {
		Window WindowID `json:"window"`
		Output string   `json:"output"`
		Rect   Rect     `json:"rect"`
	}
	// IconEvent is a window whose icon was set or, at nil, cleared.
	IconEvent struct {
		Window WindowID `json:"window"`
		Icon   *Icon    `json:"icon"`
	}
	// UrgentEvent is a window that asked for attention, or got it.
	UrgentEvent struct {
		Window WindowID `json:"window"`
		Urgent bool     `json:"urgent"`
	}
	// ModeEvent is a window whose floating, fullscreen or maximized state changed.
	ModeEvent struct {
		Window           WindowID `json:"window"`
		Floating         bool     `json:"floating"`
		Fullscreen       bool     `json:"fullscreen"`
		Maximized        bool     `json:"maximized"`
		ClientFullscreen bool     `json:"client_fullscreen"`
	}
	// MinimizedEvent is a window that was minimized or restored.
	MinimizedEvent struct {
		Window    WindowID `json:"window"`
		Minimized bool     `json:"minimized"`
	}
	// AsleepEvent is a window that fell asleep hidden, or woke.
	AsleepEvent struct {
		Window WindowID `json:"window"`
		Asleep bool     `json:"asleep"`
	}
	// PinEvent is a window that was pinned or unpinned.
	PinEvent struct {
		Window WindowID `json:"window"`
		Pinned bool     `json:"pinned"`
	}
	// SwallowEvent is a window that another swallowed, or that shows again at 0.
	SwallowEvent struct {
		Window      WindowID `json:"window"`
		SwallowedBy WindowID `json:"swallowed_by"`
	}
	// UnresponsiveEvent is a window that stopped or resumed answering pings.
	UnresponsiveEvent struct {
		Window       WindowID `json:"window"`
		Unresponsive bool     `json:"unresponsive"`
	}
	// StackEvent is a window whose place front to back changed, nil when it is hidden.
	StackEvent struct {
		Window WindowID `json:"window"`
		Stack  *int     `json:"stack"`
	}
	// FocusEvent is the keyboard focus moving, to no window at nil.
	FocusEvent struct {
		Window *WindowID `json:"window"`
	}
	// SubmapEvent is the bind submap that is now active.
	SubmapEvent struct {
		Submap string `json:"submap"`
	}
	// LayoutEvent is the keyboard layout that is now active.
	LayoutEvent struct {
		Layout Layout `json:"layout"`
	}
	// LocksEvent is the lock keys after one toggled.
	LocksEvent struct {
		Locks Locks `json:"locks"`
	}
	// ReducedMotionEvent is animations.reduced_motion after a reload toggled it.
	ReducedMotionEvent struct {
		ReducedMotion bool `json:"reduced_motion"`
	}
	// DispatchEvent is an action that ran, from a bind or a request.
	DispatchEvent struct {
		Action string `json:"action"`
	}
	// OverviewEvent is the overview opening or closing.
	OverviewEvent struct {
		Open bool `json:"open"`
	}
	// ConfigProblemsEvent is what the last load of the config did not apply.
	ConfigProblemsEvent struct {
		ConfigProblems
	}
	// ScratchpadEvent is a scratchpad that appeared, changed or went away.
	ScratchpadEvent struct {
		Scratchpad
	}
	// ShowDesktopEvent is an output whose windows slid aside, or back.
	ShowDesktopEvent struct {
		Output string `json:"output"`
		On     bool   `json:"on"`
	}
	// LayerEvent is a layer surface that mapped or went.
	LayerEvent struct {
		Change    LayerChange `json:"change"`
		ID        uint64      `json:"id"`
		Namespace string      `json:"namespace"`
		Output    string      `json:"output"`
		Layer     LayerLevel  `json:"layer"`
	}
	// GroupEvent is a window that entered, left or moved within a container.
	GroupEvent struct {
		Window WindowID `json:"window"`
		Group  *Group   `json:"group"`
	}
	// BellEvent is a client ringing the bell, for no window at nil.
	BellEvent struct {
		Window *WindowID `json:"window"`
	}
	// CastTargetEvent is what the dynamic screencast source now shows.
	CastTargetEvent struct {
		Target CastTarget `json:"target"`
	}
	// MRUEvent is the windows in their new order, the last focused first.
	MRUEvent struct {
		Windows []WindowID `json:"windows"`
	}
	// SwitcherEvent is the window switcher opening, closing or selecting.
	SwitcherEvent struct {
		Open     bool      `json:"open"`
		Selected *WindowID `json:"selected"`
		Title    string    `json:"title"`
	}
	// BindsEvent is the binds a reload changed.
	BindsEvent struct {
		Binds []BindDetails `json:"binds"`
	}
	// WindowMenuEvent is a client asking for the menu of its window at a point of the layout.
	WindowMenuEvent struct {
		Window WindowID `json:"window"`
		X      int      `json:"x"`
		Y      int      `json:"y"`
	}
)

func (OutputEvent) kind() EventKind         { return EventOutput }
func (WorkspaceEvent) kind() EventKind      { return EventWorkspace }
func (FocusedOutputEvent) kind() EventKind  { return EventFocusedOutput }
func (OpenEvent) kind() EventKind           { return EventOpen }
func (CloseEvent) kind() EventKind          { return EventClose }
func (MoveEvent) kind() EventKind           { return EventMove }
func (TitleEvent) kind() EventKind          { return EventTitle }
func (AppIDEvent) kind() EventKind          { return EventAppID }
func (RectEvent) kind() EventKind           { return EventRect }
func (IconEvent) kind() EventKind           { return EventIcon }
func (UrgentEvent) kind() EventKind         { return EventUrgent }
func (MinimizedEvent) kind() EventKind      { return EventMinimized }
func (AsleepEvent) kind() EventKind         { return EventAsleep }
func (ModeEvent) kind() EventKind           { return EventMode }
func (UnresponsiveEvent) kind() EventKind   { return EventUnresponsive }
func (PinEvent) kind() EventKind            { return EventPin }
func (SwallowEvent) kind() EventKind        { return EventSwallow }
func (StackEvent) kind() EventKind          { return EventStack }
func (FocusEvent) kind() EventKind          { return EventFocus }
func (SubmapEvent) kind() EventKind         { return EventSubmap }
func (LayoutEvent) kind() EventKind         { return EventLayout }
func (LocksEvent) kind() EventKind          { return EventLocks }
func (ReducedMotionEvent) kind() EventKind  { return EventReducedMotion }
func (DispatchEvent) kind() EventKind       { return EventDispatch }
func (OverviewEvent) kind() EventKind       { return EventOverview }
func (ConfigProblemsEvent) kind() EventKind { return EventConfigProblems }
func (WindowMenuEvent) kind() EventKind     { return EventWindowMenu }
func (ShowDesktopEvent) kind() EventKind    { return EventShowDesktop }
func (ScratchpadEvent) kind() EventKind     { return EventScratchpad }
func (LayerEvent) kind() EventKind          { return EventLayer }
func (GroupEvent) kind() EventKind          { return EventGroup }
func (BellEvent) kind() EventKind           { return EventBell }
func (CastTargetEvent) kind() EventKind     { return EventCastTarget }
func (BindsEvent) kind() EventKind          { return EventBinds }
func (MRUEvent) kind() EventKind            { return EventMRU }
func (SwitcherEvent) kind() EventKind       { return EventSwitcher }
