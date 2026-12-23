package config

import (
	"strings"
	"unicode"
)

// ScreenshotMode is what a screenshot captures: a drag-selected region,
// one output (the focused one without a target), the whole
// multi-monitor space composited, or the active window.
type ScreenshotMode string

// ScreenshotMode values.
const (
	ScreenshotRegion ScreenshotMode = "region"
	ScreenshotOutput ScreenshotMode = "output"
	ScreenshotScreen ScreenshotMode = "screen"
	ScreenshotWindow ScreenshotMode = "window"
)

// ScreenshotModes are every ScreenshotMode.
var ScreenshotModes = []ScreenshotMode{ScreenshotRegion, ScreenshotOutput, ScreenshotScreen, ScreenshotWindow}

// ParseScreenshotMode reads a mode named on the command line, the bus or
// in a binding.
func ParseScreenshotMode(s string) (ScreenshotMode, error) {
	return parseVariant("screenshot mode", ScreenshotModes, s)
}

// ScreenReading is what a reading of a dragged region looks for: its
// text, or the QR code in it.
type ScreenReading string

// ScreenReading values.
const (
	ScreenReadText ScreenReading = "text"
	ScreenReadQR   ScreenReading = "qr"
)

// ScreenReadings are every ScreenReading.
var ScreenReadings = []ScreenReading{ScreenReadText, ScreenReadQR}

// ParseScreenReading reads a reading named on the command line, the bus
// or in a binding.
func ParseScreenReading(s string) (ScreenReading, error) {
	return parseVariant("screen reading", ScreenReadings, s)
}

// ScreenshotBinding is a `lysctl capture <mode>` binding the running
// shell captures in process. Output is the connector output mode
// captures, empty for the focused output, and always empty in every
// other mode.
type ScreenshotBinding struct {
	Mode   ScreenshotMode
	Output string
}

const captureCommand = "lysctl capture"

// parseScreenshotClick reads the `lysctl capture` command lines the
// shell runs itself. ok is false for any other line, one with more
// arguments among them, which lysctl reads.
func parseScreenshotClick(s string) (a ClickAction, ok bool) {
	args, ok := strings.CutPrefix(strings.Join(strings.Fields(s), " "), captureCommand+" ")
	if !ok {
		return ClickAction{}, false
	}
	verb, output, named := strings.Cut(args, " ")
	if named {
		if verb != string(ScreenshotOutput) || !isConnector(output) {
			return ClickAction{}, false
		}
		return ClickAction{Kind: ClickScreenshot, Screenshot: ScreenshotBinding{Mode: ScreenshotOutput, Output: output}}, true
	}
	if r, err := ParseScreenReading(verb); err == nil {
		return ClickAction{Kind: ClickScreenRead, Reading: r}, true
	}
	if m, err := ParseScreenshotMode(verb); err == nil {
		return ClickAction{Kind: ClickScreenshot, Screenshot: ScreenshotBinding{Mode: m}}, true
	}
	return ClickAction{}, false
}

// isConnector tells an output's name from an option and from anything a
// shell reads.
func isConnector(s string) bool {
	return !strings.HasPrefix(s, "-") && !strings.ContainsFunc(s, func(r rune) bool {
		return r != '-' && r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

// Command is the `lysctl capture` command line of a screenshot in m.
func (m ScreenshotMode) Command() string { return captureCommand + " " + string(m) }

// Command is the `lysctl capture` command line of r.
func (r ScreenReading) Command() string { return captureCommand + " " + string(r) }

// String is the binding's `lysctl capture` command line.
func (b ScreenshotBinding) String() string {
	if b.Output != "" {
		return b.Mode.Command() + " " + b.Output
	}
	return b.Mode.Command()
}
