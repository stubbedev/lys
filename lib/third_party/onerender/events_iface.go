package onerender

import "strings"

// eventInterfaceOf names the DOM interface UI Events gives an event type.
func eventInterfaceOf(typ string) string {
	switch {
	case strings.HasPrefix(typ, "pointer"):
		return "PointerEvent"
	case typ == "click" || typ == "auxclick" || typ == "contextmenu":
		// Browsers make these PointerEvents; every PointerEvent is a MouseEvent.
		return "PointerEvent"
	case typ == "dblclick" || strings.HasPrefix(typ, "mouse"):
		return "MouseEvent"
	case typ == "wheel":
		return "WheelEvent"
	case typ == "keydown" || typ == "keyup" || typ == "keypress":
		return "KeyboardEvent"
	case typ == "focus" || typ == "blur" || typ == "focusin" || typ == "focusout":
		return "FocusEvent"
	case typ == "input" || typ == "beforeinput":
		return "InputEvent"
	case strings.HasPrefix(typ, "composition"):
		return "CompositionEvent"
	case typ == "submit":
		return "SubmitEvent"
	}
	return "Event"
}

// Interface returns the name of the DOM interface the event implements:
// "PointerEvent", "MouseEvent", "WheelEvent", "KeyboardEvent", "FocusEvent",
// "InputEvent", "CompositionEvent", "SubmitEvent" or plain "Event". It says
// which of the fields of Event are meaningful. An event a host
// builds itself and dispatches is a plain "Event".
func (e *Event) Interface() string {
	if e.iface == "" {
		return "Event"
	}
	return e.iface
}

// PropagationStopped reports whether a listener called StopPropagation or
// StopImmediatePropagation (the DOM's cancelBubble).
func (e *Event) PropagationStopped() bool { return e.stopped }
