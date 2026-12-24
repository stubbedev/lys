package config

import (
	"fmt"
	"strconv"
	"strings"
)

// ClickAction is one module input binding, parsed from the schema's
// ClickAction strings: "dropdown:<name>", "brightness:<delta>" or
// "brightness:toggle", a running shell's own action by its CLI
// spelling (ShellBuiltin) or a screenshot or screen reading by its
// `lysctl capture` command line, an empty string for no action, and
// anything else runs as a shell command. A brightness delta that is not
// an int32 and a dropdown with no name do not parse.
type ClickAction struct {
	Kind       ClickKind
	Dropdown   Dropdown
	Command    string
	Brightness int32
	Builtin    ShellBuiltin
	Screenshot ScreenshotBinding
	Reading    ScreenReading
}

// ClickKind discriminates the action.
type ClickKind int

// Kinds.
const (
	ClickNone ClickKind = iota
	ClickDropdown
	ClickShell
	ClickBrightness
	ClickBrightnessToggle
	ClickShellBuiltin
	ClickScreenshot
	ClickScreenRead
)

// ShellBuiltin is an action of the running shell's own state a binding
// names by the `lysctl` command line that does the same from outside.
type ShellBuiltin uint8

// The shell's built-in binding actions.
const (
	ShellBuiltinIdleToggle ShellBuiltin = iota + 1
	ShellBuiltinIdleToggleIndefinite
	ShellBuiltinDndToggle
	ShellBuiltinRecorderToggle
	ShellBuiltinRecorderStart
	ShellBuiltinRecorderStop
	ShellBuiltinRecorderPause
	ShellBuiltinRecorderResume
	ShellBuiltinFocusEnd
)

const (
	clickDropdownPrefix   = "dropdown:"
	clickBrightnessPrefix = "brightness:"
	clickBrightnessToggle = clickBrightnessPrefix + "toggle"
)

var shellBuiltinCommands = [...]string{
	ShellBuiltinIdleToggle:           "lysctl idle toggle",
	ShellBuiltinIdleToggleIndefinite: "lysctl idle toggle forever",
	ShellBuiltinDndToggle:            "lysctl notification dnd toggle",
	ShellBuiltinRecorderToggle:       "lysctl capture toggle",
	ShellBuiltinRecorderStart:        "lysctl capture start",
	ShellBuiltinRecorderStop:         "lysctl capture stop",
	ShellBuiltinRecorderPause:        "lysctl capture pause",
	ShellBuiltinRecorderResume:       "lysctl capture resume",
	ShellBuiltinFocusEnd:             "lysctl focus stop",
}

// ShellBuiltins are every ShellBuiltin.
func ShellBuiltins() []ShellBuiltin {
	out := make([]ShellBuiltin, 0, len(shellBuiltinCommands)-1)
	for b := ShellBuiltinIdleToggle; int(b) < len(shellBuiltinCommands); b++ {
		out = append(out, b)
	}
	return out
}

// String is the builtin's `lysctl` command line.
func (b ShellBuiltin) String() string {
	if b < ShellBuiltinIdleToggle || int(b) >= len(shellBuiltinCommands) {
		return fmt.Sprintf("ShellBuiltin(%d)", uint8(b))
	}
	return shellBuiltinCommands[b]
}

// The command lines of the bar's volume bindings.
const (
	SpeakerMuteCommand       = "lysctl audio mute toggle"
	SpeakerVolumeUpCommand   = "lysctl audio volume +5"
	SpeakerVolumeDownCommand = "lysctl audio volume -5"
	MicMuteCommand           = "lysctl audio mute toggle --input"
	MicVolumeUpCommand       = "lysctl audio volume --input +5"
	MicVolumeDownCommand     = "lysctl audio volume --input -5"
)

// ParseClickAction parses a built-in default's action. It panics on a
// string that does not parse, which only a mistaken default can be:
// configuration goes through UnmarshalConfig, which reports it.
func ParseClickAction(s string) ClickAction {
	a, err := parseClickAction(s)
	if err != nil {
		panic(err)
	}
	return a
}

// OpenDropdown is the action that opens the dropdown name.
func OpenDropdown(name Dropdown) ClickAction {
	return ClickAction{Kind: ClickDropdown, Dropdown: name}
}

func parseClickAction(s string) (ClickAction, error) {
	if s == "" {
		return ClickAction{Kind: ClickNone}, nil
	}
	if s == clickBrightnessToggle {
		return ClickAction{Kind: ClickBrightnessToggle}, nil
	}
	if rest, ok := strings.CutPrefix(s, clickBrightnessPrefix); ok {
		delta, err := strconv.ParseInt(rest, 10, 32)
		if err != nil {
			return ClickAction{}, fmt.Errorf("invalid value: %q, expected brightness:toggle or brightness:<delta>, a whole number of percent: %w", s, err)
		}
		return ClickAction{Kind: ClickBrightness, Brightness: int32(delta)}, nil
	}
	if name, ok := strings.CutPrefix(s, clickDropdownPrefix); ok {
		if name == "" {
			return ClickAction{}, fmt.Errorf("invalid value: %q, expected dropdown:<name>", s)
		}
		return OpenDropdown(Dropdown(name)), nil
	}
	if a, ok := parseScreenshotClick(s); ok {
		return a, nil
	}
	for _, b := range ShellBuiltins() {
		if b.String() == s {
			return ClickAction{Kind: ClickShellBuiltin, Builtin: b}, nil
		}
	}
	return ClickAction{Kind: ClickShell, Command: s}, nil
}

// String serializes back to the schema form.
func (a ClickAction) String() string {
	switch a.Kind {
	case ClickDropdown:
		return clickDropdownPrefix + string(a.Dropdown)
	case ClickBrightness:
		return clickBrightnessPrefix + strconv.FormatInt(int64(a.Brightness), 10)
	case ClickBrightnessToggle:
		return clickBrightnessToggle
	case ClickShell:
		return a.Command
	case ClickShellBuiltin:
		return a.Builtin.String()
	case ClickScreenshot:
		return a.Screenshot.String()
	case ClickScreenRead:
		return a.Reading.Command()
	}
	return ""
}

// UnmarshalConfig implements Unmarshaler.
func (a *ClickAction) UnmarshalConfig(v any) error {
	s, ok := v.(string)
	if !ok {
		return invalidType(v, "a string")
	}
	parsed, err := parseClickAction(s)
	if err != nil {
		return err
	}
	*a = parsed
	return nil
}

// MarshalConfig implements Marshaler.
func (a ClickAction) MarshalConfig() any { return a.String() }

func (ClickAction) configSchema(*schemaGen) Schema { return Schema{"type": "string"} }

// ClickConfig is a module's five input bindings as one value, the view
// the bar's input routing takes; each module config declares the five
// keys itself (their docs differ per module) and exposes them through
// a Clicks method.
type ClickConfig struct {
	LeftClick   ClickAction
	RightClick  ClickAction
	MiddleClick ClickAction
	ScrollUp    ClickAction
	ScrollDown  ClickAction
}
