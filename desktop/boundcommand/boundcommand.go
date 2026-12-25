// Package boundcommand is the command lines of lysctl that lys binds itself:
// what a click or a scroll on the bar runs by default, what Settings offers
// for one, and what takes the place of a command that is gone.
package boundcommand

// The command lines, each named for what it does.
const (
	IdleToggle        = "lysctl idle toggle"
	IdleToggleForever = "lysctl idle toggle forever"
	DNDToggle         = "lysctl notification dnd toggle"
	FocusStop         = "lysctl focus stop"
	LeaveSubmap       = "lysctl compositor submap reset"

	CaptureToggle = "lysctl capture toggle"
	CaptureStart  = "lysctl capture start"
	CaptureStop   = "lysctl capture stop"
	CapturePause  = "lysctl capture pause"
	CaptureResume = "lysctl capture resume"

	SpeakerMute       = "lysctl audio mute toggle"
	SpeakerVolumeUp   = "lysctl audio volume +5"
	SpeakerVolumeDown = "lysctl audio volume -5"
	MicMute           = "lysctl audio mute toggle --input"
	MicVolumeUp       = "lysctl audio volume --input +5"
	MicVolumeDown     = "lysctl audio volume --input -5"

	MediaToggle   = "lysctl media toggle"
	MediaNext     = "lysctl media next"
	MediaPrevious = "lysctl media previous"
)
