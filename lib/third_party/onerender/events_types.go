package onerender

// The event types the engine dispatches, spelled as the DOM spells them. They
// are the strings [Page.AddEventListener] matches against [Event.Type]. A
// listener may also be added for a type the engine never dispatches, and
// [Page.DispatchEvent] sends any type a host names.
const (
	// UI Events: mouse. Pointer events carry the same fields.
	EventClick       = "click"
	EventAuxClick    = "auxclick"
	EventDblClick    = "dblclick"
	EventContextMenu = "contextmenu"
	EventMouseDown   = "mousedown"
	EventMouseUp     = "mouseup"
	EventMouseMove   = "mousemove"
	EventMouseOver   = "mouseover"
	EventMouseOut    = "mouseout"
	EventMouseEnter  = "mouseenter"
	EventMouseLeave  = "mouseleave"

	// Pointer Events.
	EventPointerDown   = "pointerdown"
	EventPointerUp     = "pointerup"
	EventPointerMove   = "pointermove"
	EventPointerOver   = "pointerover"
	EventPointerOut    = "pointerout"
	EventPointerEnter  = "pointerenter"
	EventPointerLeave  = "pointerleave"
	EventPointerCancel = "pointercancel"

	// UI Events: wheel, keyboard, focus.
	EventWheel    = "wheel"
	EventKeyDown  = "keydown"
	EventKeyUp    = "keyup"
	EventKeyPress = "keypress"
	EventFocus    = "focus"
	EventBlur     = "blur"
	EventFocusIn  = "focusin"
	EventFocusOut = "focusout"

	// Editing, forms and selection.
	EventBeforeInput       = "beforeinput"
	EventInput             = "input"
	EventChange            = "change"
	EventSelect            = "select"
	EventSelectStart       = "selectstart"
	EventSelectionChange   = "selectionchange"
	EventSubmit            = "submit"
	EventReset             = "reset"
	EventInvalid           = "invalid"
	EventCopy              = "copy"
	EventCut               = "cut"
	EventPaste             = "paste"
	EventCompositionStart  = "compositionstart"
	EventCompositionUpdate = "compositionupdate"
	EventCompositionEnd    = "compositionend"

	// Viewport and scrolling.
	EventScroll = "scroll"
	EventResize = "resize"

	// CSS Transitions and Animations.
	EventTransitionRun      = "transitionrun"
	EventTransitionStart    = "transitionstart"
	EventTransitionEnd      = "transitionend"
	EventTransitionCancel   = "transitioncancel"
	EventAnimationStart     = "animationstart"
	EventAnimationIteration = "animationiteration"
	EventAnimationEnd       = "animationend"
	EventAnimationCancel    = "animationcancel"
)
