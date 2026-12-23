package wmipc

import (
	"bytes"
	"encoding/json"
	"fmt"
)

type decoder[K ~string, E any] struct {
	kind   K
	decode func(line []byte) (E, error)
}

var eventDecoders = [...]decoder[EventKind, Event]{
	{EventOutput, decodeEvent[OutputEvent]},
	{EventWorkspace, decodeEvent[WorkspaceEvent]},
	{EventFocusedOutput, decodeEvent[FocusedOutputEvent]},
	{EventOpen, decodeEvent[OpenEvent]},
	{EventClose, decodeEvent[CloseEvent]},
	{EventMove, decodeEvent[MoveEvent]},
	{EventTitle, decodeEvent[TitleEvent]},
	{EventAppID, decodeEvent[AppIDEvent]},
	{EventRect, decodeEvent[RectEvent]},
	{EventIcon, decodeEvent[IconEvent]},
	{EventUrgent, decodeEvent[UrgentEvent]},
	{EventMinimized, decodeEvent[MinimizedEvent]},
	{EventAsleep, decodeEvent[AsleepEvent]},
	{EventMode, decodeEvent[ModeEvent]},
	{EventUnresponsive, decodeEvent[UnresponsiveEvent]},
	{EventPin, decodeEvent[PinEvent]},
	{EventSwallow, decodeEvent[SwallowEvent]},
	{EventStack, decodeEvent[StackEvent]},
	{EventFocus, decodeEvent[FocusEvent]},
	{EventSubmap, decodeEvent[SubmapEvent]},
	{EventLayout, decodeEvent[LayoutEvent]},
	{EventLocks, decodeEvent[LocksEvent]},
	{EventReducedMotion, decodeEvent[ReducedMotionEvent]},
	{EventDispatch, decodeEvent[DispatchEvent]},
	{EventOverview, decodeEvent[OverviewEvent]},
	{EventConfigProblems, decodeEvent[ConfigProblemsEvent]},
	{EventWindowMenu, decodeEvent[WindowMenuEvent]},
	{EventShowDesktop, decodeEvent[ShowDesktopEvent]},
	{EventScratchpad, decodeEvent[ScratchpadEvent]},
	{EventLayer, decodeEvent[LayerEvent]},
	{EventGroup, decodeEvent[GroupEvent]},
	{EventBell, decodeEvent[BellEvent]},
	{EventCastTarget, decodeEvent[CastTargetEvent]},
	{EventBinds, decodeEvent[BindsEvent]},
	{EventMRU, decodeEvent[MRUEvent]},
	{EventSwitcher, decodeEvent[SwitcherEvent]},
}

// EventKinds is every event of the watch stream.
func EventKinds() []EventKind {
	kinds := make([]EventKind, len(eventDecoders))
	for i := range eventDecoders {
		kinds[i] = eventDecoders[i].kind
	}
	return kinds
}

// Declared reports whether k is one of EventKinds.
func (k EventKind) Declared() bool {
	for i := range eventDecoders {
		if k == eventDecoders[i].kind {
			return true
		}
	}
	return false
}

var captureEventDecoders = [...]decoder[CaptureEventKind, CaptureEvent]{
	{CaptureKeymap, decodeCaptureEvent[CaptureKeymapEvent]},
	{CaptureActivated, decodeCaptureEvent[CaptureActivatedEvent]},
	{CaptureDeactivated, decodeCaptureEvent[CaptureDeactivatedEvent]},
	{CaptureDisabled, decodeCaptureEvent[CaptureDisabledEvent]},
	{CaptureMotion, decodeCaptureEvent[CaptureMotionEvent]},
	{CaptureButton, decodeCaptureEvent[CaptureButtonEvent]},
	{CaptureScroll, decodeCaptureEvent[CaptureScrollEvent]},
	{CaptureScrollDiscrete, decodeCaptureEvent[CaptureScrollDiscreteEvent]},
	{CaptureScrollStop, decodeCaptureEvent[CaptureScrollStopEvent]},
	{CaptureFrame, decodeCaptureEvent[CaptureFrameEvent]},
	{CaptureKey, decodeCaptureEvent[CaptureKeyEvent]},
	{CaptureModifiers, decodeCaptureEvent[CaptureModifiersEvent]},
	{CaptureError, decodeCaptureEvent[CaptureErrorEvent]},
	{CaptureApplied, decodeCaptureEvent[CaptureAppliedEvent]},
}

func decodeEvent[E Event](line []byte) (Event, error) {
	return decodeFields[E](line)
}

func decodeCaptureEvent[E CaptureEvent](line []byte) (CaptureEvent, error) {
	return decodeFields[E](line)
}

func decodeFields[E any](line []byte) (E, error) {
	var e E
	if err := json.Unmarshal(line, &e); err != nil {
		return e, fmt.Errorf("wmipc: decode the event %.200q: %w", line, err)
	}
	return e, nil
}

func kindOf[K ~string, E any](decoders []decoder[K, E], line []byte) (K, error) {
	rest, starts := bytes.CutPrefix(line, []byte(eventPrefix))
	kind, _, ends := bytes.Cut(rest, []byte{'"'})
	if !starts || !ends {
		return "", fmt.Errorf("wmipc: %.200q is not an event line", line)
	}
	for i := range decoders {
		if string(kind) == string(decoders[i].kind) {
			return decoders[i].kind, nil
		}
	}
	return K(kind), nil
}

func decodeKind[K ~string, E any](decoders []decoder[K, E], kind K, line []byte) (e E, known bool, err error) {
	for i := range decoders {
		if kind == decoders[i].kind {
			e, err = decoders[i].decode(line)
			return e, true, err
		}
	}
	return e, false, nil
}

// EventKindOf reads which event a line of the watch stream is, without
// decoding the rest of it.
func EventKindOf(line []byte) (EventKind, error) {
	return kindOf(eventDecoders[:], line)
}

// DecodeEvent decodes a line of the watch stream whose kind EventKindOf
// read. known is false for a kind that is not declared here, which a
// later lys-wm may send.
func DecodeEvent(kind EventKind, line []byte) (e Event, known bool, err error) {
	return decodeKind(eventDecoders[:], kind, line)
}

// DecodeCaptureEvent decodes a line of a capture stream. known is false
// for a kind that is not declared here.
func DecodeCaptureEvent(line []byte) (e CaptureEvent, known bool, err error) {
	kind, err := kindOf(captureEventDecoders[:], line)
	if err != nil {
		return nil, false, err
	}
	return decodeKind(captureEventDecoders[:], kind, line)
}
