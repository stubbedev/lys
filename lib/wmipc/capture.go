package wmipc

// CapturePoint is a point of the layout in logical pixels.
type CapturePoint struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// CaptureEventKind names one event of an input capture stream.
type CaptureEventKind string

// The input capture events.
const (
	CaptureKeymap         CaptureEventKind = "keymap"
	CaptureActivated      CaptureEventKind = "activated"
	CaptureDeactivated    CaptureEventKind = "deactivated"
	CaptureDisabled       CaptureEventKind = "disabled"
	CaptureMotion         CaptureEventKind = "motion"
	CaptureButton         CaptureEventKind = "button"
	CaptureScroll         CaptureEventKind = "scroll"
	CaptureScrollDiscrete CaptureEventKind = "scroll_discrete"
	CaptureScrollStop     CaptureEventKind = "scroll_stop"
	CaptureFrame          CaptureEventKind = "frame"
	CaptureKey            CaptureEventKind = "key"
	CaptureModifiers      CaptureEventKind = "modifiers"
	CaptureError          CaptureEventKind = "error"
	CaptureApplied        CaptureEventKind = "applied"
)

// BarrierID names a barrier within its capture; 0 names none.
type BarrierID uint32

// Barrier is a pointer barrier on an edge of the layout, in logical
// pixels: horizontal when Y1 == Y2, vertical when X1 == X2.
type Barrier struct {
	ID BarrierID `json:"id"`
	X1 int       `json:"x1"`
	Y1 int       `json:"y1"`
	X2 int       `json:"x2"`
	Y2 int       `json:"y2"`
}

// Vertical reports whether b stops a pointer that moves sideways.
func (b Barrier) Vertical() bool {
	return b.X1 == b.X2
}

// CaptureCommandKind names a command a capture's client sends.
type CaptureCommandKind string

// The capture commands. CommandBarriers replaces the barriers and
// disables the capture, CommandEnable arms them, CommandDisable disarms
// them and ends an active capture without an event, and CommandRelease
// ends the active capture.
const (
	CommandBarriers CaptureCommandKind = "barriers"
	CommandEnable   CaptureCommandKind = "enable"
	CommandDisable  CaptureCommandKind = "disable"
	CommandRelease  CaptureCommandKind = "release"
)

// CaptureCommand is one command line of a capture. Only CommandBarriers
// takes Barriers, and it needs them; only CommandRelease takes At, the
// point the pointer is moved to.
type CaptureCommand struct {
	Command  CaptureCommandKind `json:"command"`
	Barriers *[]Barrier         `json:"barriers,omitempty"`
	At       *CapturePoint      `json:"at,omitempty"`
}

// CaptureEvent is one event of an input capture stream: the fields its
// line carries beside its kind.
type CaptureEvent interface {
	kind() CaptureEventKind
}

type (
	// CaptureKeymapEvent is the keymap the capture's keys are read with.
	CaptureKeymapEvent struct {
		Keymap string `json:"keymap"`
	}
	// CaptureActivatedEvent is the pointer pushed through a barrier.
	CaptureActivatedEvent struct {
		Activation uint32       `json:"activation"`
		At         CapturePoint `json:"at"`
		Barrier    BarrierID    `json:"barrier"`
	}
	// CaptureDeactivatedEvent is the end of an active capture.
	CaptureDeactivatedEvent struct {
		Activation uint32       `json:"activation"`
		At         CapturePoint `json:"at"`
	}
	// CaptureDisabledEvent is lys-wm disarming the barriers.
	CaptureDisabledEvent struct{}
	// CaptureMotionEvent is relative pointer motion.
	CaptureMotionEvent struct {
		DX float64 `json:"dx"`
		DY float64 `json:"dy"`
	}
	// CaptureButtonEvent is a pointer button.
	CaptureButtonEvent struct {
		Button  uint32 `json:"button"`
		Pressed bool   `json:"pressed"`
	}
	// CaptureScrollEvent is smooth scrolling in logical pixels.
	CaptureScrollEvent struct {
		DX float64 `json:"dx"`
		DY float64 `json:"dy"`
	}
	// CaptureScrollDiscreteEvent is a wheel turning, in 120ths of a detent.
	CaptureScrollDiscreteEvent struct {
		DX int32 `json:"dx"`
		DY int32 `json:"dy"`
	}
	// CaptureScrollStopEvent is smooth scrolling that ended on an axis.
	CaptureScrollStopEvent struct {
		X bool `json:"x"`
		Y bool `json:"y"`
	}
	// CaptureFrameEvent ends a group of pointer events.
	CaptureFrameEvent struct{}
	// CaptureKeyEvent is a key.
	CaptureKeyEvent struct {
		Key     uint32 `json:"key"`
		Pressed bool   `json:"pressed"`
	}
	// CaptureModifiersEvent is the modifiers in force.
	CaptureModifiersEvent struct {
		Depressed uint32 `json:"depressed"`
		Latched   uint32 `json:"latched"`
		Locked    uint32 `json:"locked"`
		Group     uint32 `json:"group"`
	}
	// CaptureAppliedEvent is a command that took effect.
	CaptureAppliedEvent struct{}
	// CaptureErrorEvent is a command lys-wm refused, which ends the capture.
	CaptureErrorEvent struct {
		Error string `json:"error"`
	}
)

func (CaptureKeymapEvent) kind() CaptureEventKind         { return CaptureKeymap }
func (CaptureActivatedEvent) kind() CaptureEventKind      { return CaptureActivated }
func (CaptureDeactivatedEvent) kind() CaptureEventKind    { return CaptureDeactivated }
func (CaptureDisabledEvent) kind() CaptureEventKind       { return CaptureDisabled }
func (CaptureMotionEvent) kind() CaptureEventKind         { return CaptureMotion }
func (CaptureButtonEvent) kind() CaptureEventKind         { return CaptureButton }
func (CaptureScrollEvent) kind() CaptureEventKind         { return CaptureScroll }
func (CaptureScrollDiscreteEvent) kind() CaptureEventKind { return CaptureScrollDiscrete }
func (CaptureScrollStopEvent) kind() CaptureEventKind     { return CaptureScrollStop }
func (CaptureFrameEvent) kind() CaptureEventKind          { return CaptureFrame }
func (CaptureKeyEvent) kind() CaptureEventKind            { return CaptureKey }
func (CaptureModifiersEvent) kind() CaptureEventKind      { return CaptureModifiers }
func (CaptureErrorEvent) kind() CaptureEventKind          { return CaptureError }
func (CaptureAppliedEvent) kind() CaptureEventKind        { return CaptureApplied }
