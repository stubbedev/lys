// Package evdev names the numbers of the kernel's input events, as
// linux/input-event-codes.h spells them: the codes a compositor, a
// client and a virtual device give the same button and the same key. It
// also keeps which device holds which of them down.
package evdev

// The event types.
const (
	EvKey = 0x01
	EvLED = 0x11
)

// The pointer buttons.
const (
	BTNLeft    = 0x110
	BTNRight   = 0x111
	BTNMiddle  = 0x112
	BTNSide    = 0x113
	BTNExtra   = 0x114
	BTNForward = 0x115
	BTNBack    = 0x116
	BTNTask    = 0x117
)

// The tools and buttons of touchpads and tablets.
const (
	BTNToolFinger    = 0x145
	BTNTouch         = 0x14a
	BTNStylus        = 0x14b
	BTNStylus2       = 0x14c
	BTNToolDoubleTap = 0x14d
)

// The keys, named as a US keyboard labels them: Key1 to Key0 are the
// digit row in a run, Key0 after the 9.
const (
	KeyEsc        = 1
	Key1          = 2
	Key2          = 3
	Key3          = 4
	Key4          = 5
	Key5          = 6
	Key6          = 7
	Key7          = 8
	Key8          = 9
	Key9          = 10
	Key0          = 11
	KeyMinus      = 12
	KeyEqual      = 13
	KeyBackspace  = 14
	KeyTab        = 15
	KeyQ          = 16
	KeyW          = 17
	KeyE          = 18
	KeyR          = 19
	KeyT          = 20
	KeyY          = 21
	KeyU          = 22
	KeyI          = 23
	KeyO          = 24
	KeyP          = 25
	KeyLeftBrace  = 26
	KeyRightBrace = 27
	KeyEnter      = 28
	KeyLeftCtrl   = 29
	KeyA          = 30
	KeyS          = 31
	KeyD          = 32
	KeyF          = 33
	KeyG          = 34
	KeyH          = 35
	KeyJ          = 36
	KeyK          = 37
	KeyL          = 38
	KeySemicolon  = 39
	KeyApostrophe = 40
	KeyGrave      = 41
	KeyLeftShift  = 42
	KeyBackslash  = 43
	KeyZ          = 44
	KeyX          = 45
	KeyC          = 46
	KeyV          = 47
	KeyB          = 48
	KeyN          = 49
	KeyM          = 50
	KeyComma      = 51
	KeyDot        = 52
	KeySlash      = 53
	KeyLeftAlt    = 56
	KeySpace      = 57
	KeyCapsLock   = 58
	KeyF1         = 59
	KeyF2         = 60
	KeyF3         = 61
	KeyF9         = 67
	KeyNumLock    = 69
	KeyScrollLock = 70
	KeyKP1        = 79
	KeyRightAlt   = 100
	KeyHome       = 102
	KeyUp         = 103
	KeyLeft       = 105
	KeyRight      = 106
	KeyEnd        = 107
	KeyDown       = 108
	KeyInsert     = 110
	KeyDelete     = 111
	KeyLeftMeta   = 125
)

// The lights of a keyboard.
const (
	LEDNumL    = 0
	LEDCapsL   = 1
	LEDScrollL = 2
)

// WheelDetent is one click of a wheel in high-resolution scrolling, as
// REL_WHEEL_HI_RES, wl_pointer.axis_value120 and libei count it.
const WheelDetent = 120

// WheelAngle is how far, in degrees, one click turns a wheel: the
// smooth amount libinput reports with it, and so its wl_pointer.axis
// value.
const WheelAngle = 15
