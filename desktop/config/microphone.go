package config

import (
	"github.com/stubbedev/lys/desktop/boundcommand"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
)

// MicrophoneConfig is the microphone module.
//
// The microphone's volume and mute, and a capture indicator.
//
// The button shows the default input's mute state, and its volume beside
// it. While an app records the microphone its icon takes the capture
// color; while an app holds a camera open or shares the screen, an icon
// for each shows in the capture color. Its dropdown is the audio
// dropdown, which lists every app capturing with a button that stops it.
type MicrophoneConfig struct {
	// Microphone icon shown while the input is live (unmuted); it is put
	// in the state `on`, and an icon without states ignores it.
	IconLive string `cfg:"icon-live"`
	// Microphone icon shown while the input is muted, put in the state
	// `off`.
	IconMuted string `cfg:"icon-muted"`
	// Show the module only while something captures: the microphone icon
	// while an app records the microphone, the camera and screen icons
	// while an app uses them.
	HideWhenIdle bool `cfg:"hide-when-idle"`
	// Icon shown while an app holds a camera open.
	CaptureCameraIcon string `cfg:"capture-camera-icon"`
	// Icon shown while an app shares the screen.
	CaptureScreenIcon string `cfg:"capture-screen-icon"`
	// Color of the capture indicator: the microphone icon while an app
	// records it, and the camera and screen icons.
	CaptureColor ColorValue `cfg:"capture-color"`
	// Display border around button.
	BorderShow bool `cfg:"border-show"`
	// Border color token.
	BorderColor ColorValue `cfg:"border-color"`
	// Display the microphone icon.
	IconShow bool `cfg:"icon-show"`
	// Show the module's state in a tooltip on hover.
	Tooltip bool `cfg:"tooltip"`
	// Icon foreground color. Auto selects based on variant for contrast.
	IconColor ColorValue `cfg:"icon-color"`
	// Icon container background color token.
	IconBgColor ColorValue `cfg:"icon-bg-color"`
	// When the label beside the icon shows the volume; `hover` grows it out
	// while the pointer is on the module.
	Label LabelMode `cfg:"label"`
	// Label text color token.
	LabelColor ColorValue `cfg:"label-color"`
	// Format string for the label.
	//
	// ## Examples
	//
	// - `"{{ percent }}%"` - "80%"
	// - `"Mic {{ percent }}"` - "Mic 80"
	Format string `cfg:"format"`
	// Max label characters before truncation with ellipsis. Set to 0 to disable.
	LabelMaxLength uint32 `cfg:"label-max-length"`
	// Button background color token.
	ButtonBgColor ColorValue `cfg:"button-bg-color"`
	// Action on left click. Default opens the audio dropdown.
	//
	// `lysctl audio mute toggle --input` and `lysctl audio volume <level>
	// --input` act on the microphone, and without `--input` on the speaker.
	// A level is 0-100, or `+N` and `-N` to move it.
	LeftClick ClickAction `cfg:"left-click"`
	// Action on right click.
	RightClick ClickAction `cfg:"right-click"`
	// Action on middle click. Default toggles the microphone's mute.
	MiddleClick ClickAction `cfg:"middle-click"`
	// Action on scroll up. Default raises the microphone volume by 5.
	ScrollUp ClickAction `cfg:"scroll-up"`
	// Action on scroll down. Default lowers the microphone volume by 5.
	ScrollDown ClickAction `cfg:"scroll-down"`
}

// DefaultsMicrophone returns the schema defaults.
func DefaultsMicrophone() MicrophoneConfig {
	return MicrophoneConfig{
		IconLive:          MicAnimatedIcon,
		IconMuted:         MicAnimatedIcon,
		HideWhenIdle:      false,
		CaptureCameraIcon: symbolic.Webcam,
		CaptureScreenIcon: symbolic.Monitor,
		CaptureColor:      TokenStatusWarning.Color(),
		BorderShow:        false,
		BorderColor:       TokenRed.Color(),
		IconShow:          true,
		Tooltip:           true,
		IconColor:         ColorValue{Kind: ColorAuto},
		IconBgColor:       TokenRed.Color(),
		Label:             LabelHover,
		LabelColor:        TokenFgDefault.Color(),
		Format:            "{{ percent }}%",
		LabelMaxLength:    0,
		ButtonBgColor:     TokenBgSurfaceElevated.Color(),
		LeftClick:         OpenDropdown(DropdownAudio),
		RightClick:        ClickAction{},
		MiddleClick:       ParseClickAction(boundcommand.MicMute),
		ScrollUp:          ParseClickAction(boundcommand.MicVolumeUp),
		ScrollDown:        ParseClickAction(boundcommand.MicVolumeDown),
	}
}

// Clicks returns the five input bindings.
func (c MicrophoneConfig) Clicks() ClickConfig {
	return ClickConfig{c.LeftClick, c.RightClick, c.MiddleClick, c.ScrollUp, c.ScrollDown}
}
