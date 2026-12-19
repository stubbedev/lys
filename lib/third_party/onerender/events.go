package onerender

import "fmt"

// DOM event dispatch (DOM Standard section 2.9, "Dispatching events"; UI
// Events). A Page owns one listener table; hit testing, focus, form controls
// and hosts all dispatch through it, so a listener sees the same capture,
// target and bubble sequence whoever caused the event.

// Event targets besides elements: the document and the window. They are
// NodeID values below zero so a target is always one NodeID.
const (
	// NodeDocument is the document as an event target.
	NodeDocument NodeID = -1
	// NodeWindow is the window as an event target; it is the last stop of
	// every path.
	NodeWindow NodeID = -2
)

// EventPhase is where an event is in its dispatch (DOM Standard
// Event.eventPhase).
type EventPhase uint8

// The event phases.
const (
	PhaseNone EventPhase = iota
	PhaseCapturing
	PhaseAtTarget
	PhaseBubbling
)

// Modifiers is the set of modifier keys held during an input, as UI Events'
// modifier state. The zero value is none held.
type Modifiers uint8

// The modifier bits of [Modifiers].
const (
	ModAlt Modifiers = 1 << iota
	ModControl
	ModMeta
	ModShift
)

// Event is a DOM event. One struct carries the fields of every kind
// (mouse, pointer, wheel, keyboard, input, composition, focus); the fields
// of other kinds are zero. Listeners get a pointer valid for the call.
type Event struct {
	// Type is the event type as the DOM spells it, such as "click" or
	// "keydown". The engine dispatches the types named by the Event constants:
	// the mouse, pointer, wheel, keyboard and focus types, the editing and form
	// types ([EventInput], [EventChange], [EventSubmit] ...), [EventScroll],
	// [EventResize] and the transition and animation types. [Event.Interface]
	// says which fields a type carries.
	Type string
	// Target is the element (or NodeDocument, NodeWindow) the event is
	// dispatched at; CurrentTarget is the node whose listener is running.
	Target, CurrentTarget NodeID
	// Phase is the dispatch phase of the running listener.
	Phase EventPhase
	// Bubbles, Cancelable and Composed are the event's flags.
	Bubbles, Cancelable, Composed bool
	// DefaultPrevented is set by PreventDefault on a cancelable event, and
	// read by the code that dispatched the event to skip its default action.
	DefaultPrevented bool
	// Trusted is true for events the page makes from input, false for ones a
	// host dispatches with DispatchEvent.
	Trusted bool
	// Time is the host time stamp in ms.
	Time float64
	// Path is the composed path, from the target out to the window.
	Path []NodeID

	// Mouse and pointer events.
	ClientX, ClientY, PageX, PageY, ScreenX, ScreenY float64
	Button, Buttons, Detail                          int
	Modifiers                                        Modifiers
	RelatedTarget                                    NodeID
	PointerID                                        int
	PointerType                                      string
	IsPrimary                                        bool
	Pressure                                         float64
	// Wheel events.
	DeltaX, DeltaY float64
	DeltaMode      int
	// Keyboard events.
	Key, Code   string
	Location    int
	Repeat      bool
	IsComposing bool
	// Input and composition events.
	InputType, Data string
	// DataNull is true when the InputEvent data is null: deletions and
	// line breaks carry none.
	DataNull bool
	// Submitter is the submit button of a submit event.
	Submitter NodeID
	// Transition and animation events: the elapsed time in seconds, the
	// property of a transition, the name of an animation and the
	// pseudo-element the event is for ("" for the element itself).
	ElapsedTime                                float64
	PropertyName, AnimationName, PseudoElement string

	iface string

	stopped, stoppedImmediate, passive bool
}

// PreventDefault cancels the event's default action when the event is
// cancelable and the running listener is not passive.
func (e *Event) PreventDefault() {
	if e.Cancelable && !e.passive {
		e.DefaultPrevented = true
	}
}

// StopPropagation keeps the event from reaching nodes after the current one.
func (e *Event) StopPropagation() { e.stopped = true }

// StopImmediatePropagation also keeps the remaining listeners of the current
// node from running.
func (e *Event) StopImmediatePropagation() { e.stopped, e.stoppedImmediate = true, true }

// ListenerOptions are the options of AddEventListener.
type ListenerOptions struct {
	// Capture runs the listener in the capture phase (and at the target
	// before the non-capture listeners).
	Capture bool
	// Once removes the listener before it first runs.
	Once bool
	// Passive makes PreventDefault in the listener do nothing.
	Passive bool
	// Blocking keeps a wheel or touch listener on the window, the document,
	// the root element or the body from being passive. Browsers make those
	// listeners passive unless the script asks otherwise (observed in
	// browsers); Blocking is that explicit request. It has no other effect.
	Blocking bool
}

// ListenerID names a registered listener for RemoveEventListener.
type ListenerID int

type listener struct {
	id   ListenerID
	typ  string
	fn   func(*Event)
	opt  ListenerOptions
	dead bool
}

type eventTable struct {
	byTarget map[NodeID][]*listener
	snap     []*listener // the listener copies of the dispatches under way
	next     ListenerID
	observer func(*Event)
}

func (p *Page) events() *eventTable {
	if p.evt == nil {
		p.evt = &eventTable{byTarget: map[NodeID][]*listener{}}
	}
	return p.evt
}

// AddEventListener registers fn for events of type typ at target (an
// element, NodeDocument or NodeWindow). Listeners at one node run in the
// order they were added. Adding a listener while an event is being
// dispatched takes effect for later events only.
func (p *Page) AddEventListener(target NodeID, typ string, fn func(*Event), opt ListenerOptions) ListenerID {
	t := p.events()
	t.next++
	if !opt.Passive && !opt.Blocking && passiveByDefault(typ) && p.isPassiveRoot(target) {
		opt.Passive = true
	}
	l := &listener{id: t.next, typ: typ, fn: fn, opt: opt}
	t.byTarget[target] = append(t.byTarget[target], l)
	return l.id
}

// HasListeners reports whether target has a live listener for events of type
// typ, in either phase. A host uses it to skip building events nobody hears.
func (p *Page) HasListeners(target NodeID, typ string) bool {
	if p.evt == nil {
		return false
	}
	for _, l := range p.evt.byTarget[target] {
		if !l.dead && l.typ == typ {
			return true
		}
	}
	return false
}

// RemoveEventListener removes a listener; it does not run again, not even
// for an event already being dispatched.
func (p *Page) RemoveEventListener(id ListenerID) {
	t := p.events()
	for k, ls := range t.byTarget {
		for i, l := range ls {
			if l.id == id {
				l.dead = true
				t.byTarget[k] = append(ls[:i:i], ls[i+1:]...)
				return
			}
		}
	}
}

// SetEventObserver installs a function called for every dispatched event as
// it enters the window's capture phase, before any listener. It is for
// recording; a nil function removes it.
func (p *Page) SetEventObserver(fn func(*Event)) { p.events().observer = fn }

// eventPath returns the composed path of a target: the target, its element
// ancestors, the document and the window.
func (p *Page) eventPath(target NodeID) []NodeID {
	var path []NodeID
	switch {
	case target == NodeWindow:
		return []NodeID{NodeWindow}
	case target == NodeDocument:
		return []NodeID{NodeDocument, NodeWindow}
	}
	t := p.tree
	for n := target; n != NoNode && t.valid(n); n = t.nodes[n].parent {
		if t.nodes[n].synth {
			continue // a control's inner parts are inside it: events go to the control
		}
		path = append(path, n)
		if len(path) > 4096 {
			break
		}
	}
	return append(path, NodeDocument, NodeWindow)
}

// DispatchEvent runs the dispatch algorithm for ev at target and reports
// whether the event's default action should run (false when a listener
// called PreventDefault on a cancelable event). A host may call it with any
// event; Trusted is left as the caller set it. Panics in listeners are
// recovered and recorded in Diagnostics so one listener cannot stop the
// rest.
func (p *Page) DispatchEvent(target NodeID, ev *Event) bool {
	if target != NodeDocument && target != NodeWindow && !p.tree.valid(target) {
		return true
	}
	ev.Target = target
	ev.Path = p.eventPath(target)
	shadow := p.shadowEvents() && target != NodeDocument && target != NodeWindow
	if shadow && !ev.Composed {
		ev.Path = p.trimNotComposed(ev.Path)
	}
	ev.DefaultPrevented, ev.stopped, ev.stoppedImmediate = false, false, false
	tab := p.events()
	if tab.observer != nil {
		ev.CurrentTarget, ev.Phase = NodeWindow, PhaseCapturing
		tab.observer(ev)
	}
	path := ev.Path
	// In a page with shadow trees a listener sees the target retargeted to
	// its own tree, and a node the retargeted target is runs it at target
	// (DOM Standard section 2.9, dispatch).
	atTarget := func(i int) bool {
		if !shadow {
			return false
		}
		rt := p.retargetFor(target, path[i])
		ev.Target = rt
		return rt == path[i]
	}
	run := func(node NodeID, phase EventPhase, capture bool) {
		if ev.stopped {
			return
		}
		ls := tab.byTarget[node]
		if len(ls) == 0 {
			return
		}
		ev.CurrentTarget, ev.Phase = node, phase
		// Listeners added or removed while this node's run goes on take effect
		// at the next node (DOM Standard section 2.9, "inner invoke" clones
		// the list). The copy lives on a stack shared by nested dispatches.
		base := len(tab.snap)
		tab.snap = append(tab.snap, ls...)
		snapshot := tab.snap[base:len(tab.snap):len(tab.snap)]
		defer func() {
			clear(snapshot)
			tab.snap = tab.snap[:base]
		}()
		for _, l := range snapshot {
			if l.dead || l.typ != ev.Type {
				continue
			}
			if phase != PhaseAtTarget && l.opt.Capture != capture {
				continue
			}
			if phase == PhaseAtTarget && l.opt.Capture != capture {
				continue
			}
			if l.opt.Once {
				p.RemoveEventListener(l.id)
			}
			ev.passive = l.opt.Passive
			p.callListener(l, ev)
			ev.passive = false
			if ev.stoppedImmediate {
				return
			}
		}
	}
	// capture phase: window down to the target's parent
	for i := len(path) - 1; i >= 1; i-- {
		if atTarget(i) {
			run(path[i], PhaseAtTarget, true)
		} else {
			run(path[i], PhaseCapturing, true)
		}
	}
	// at the target: capture listeners first, then the others
	ev.Target = target
	run(path[0], PhaseAtTarget, true)
	run(path[0], PhaseAtTarget, false)
	for i := 1; i < len(path); i++ {
		if atTarget(i) {
			run(path[i], PhaseAtTarget, false)
		} else if ev.Bubbles {
			run(path[i], PhaseBubbling, false)
		}
	}
	ev.Target = target
	ev.CurrentTarget, ev.Phase = NoNode, PhaseNone
	return !ev.DefaultPrevented
}

func (p *Page) callListener(l *listener, ev *Event) {
	defer func() {
		if r := recover(); r != nil {
			// A listener is host code: its panic must not end the dispatch of
			// the others, so it is noted and the event goes on.
			p.note(DiagUnsupported, fmt.Sprint("a listener panicked: ", r))
		}
	}()
	l.fn(ev)
}

// passiveByDefault says whether listeners for an event type on the page's
// root objects are passive unless made blocking.
func passiveByDefault(typ string) bool {
	switch typ {
	case "wheel", "mousewheel", "touchstart", "touchmove":
		return true
	}
	return false
}

// isPassiveRoot reports whether a target is the window, the document, the
// root element or the body.
func (p *Page) isPassiveRoot(target NodeID) bool {
	if target == NodeWindow || target == NodeDocument {
		return true
	}
	if !p.tree.valid(target) {
		return false
	}
	return target == p.tree.root || p.tree.nodes[target].tag == "body"
}

// hasBlockingListener reports whether a non-passive listener for typ is
// registered on any node of a path.
func (p *Page) hasBlockingListener(typ string, path []NodeID) bool {
	for _, n := range path {
		for _, l := range p.events().byTarget[n] {
			if l.typ == typ && !l.opt.Passive && !l.dead {
				return true
			}
		}
	}
	return false
}
