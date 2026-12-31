package osdview

import (
	"math"
	"strconv"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/ui/widget/css"
)

type kind uint8

const (
	kindSlider kind = iota
	kindToggle
	kindToast
	kindMedia
)

// Event is one OSD flash: a slider (volume, microphone, brightness), a
// lock-key toggle, a toast, or a track change. Build one with Slider,
// Toggle, Toast or Media.
type Event struct {
	kind  kind
	label string
	// icon is the theme icon; empty shows none (a toast without one).
	icon string
	// percent is the level; bar says the event shows it (every slider,
	// a toast with a percentage).
	percent float64
	bar     bool
	muted   bool
	active  bool
	// durationMS overrides osd.duration-ms (a toast's --duration); 0
	// follows the config.
	durationMS uint32
	// class is a toast's extra CSS class.
	class     string
	artist    string
	art       string
	requested bool
	// owed shows the event with osd.enabled off, too.
	owed bool
	// undo is the card's Undo; nil shows none.
	undo *undo
}

// undo is what an Undo does, by reference so that events compare.
type undo struct{ do func() }

// Slider is a level event: a device's volume or the brightness.
func Slider(label, icon string, percent float64, muted bool) Event {
	return Event{kind: kindSlider, label: label, icon: icon, percent: percent, bar: true, muted: muted}
}

// Toggle is a lock key's new state.
func Toggle(label, icon string, active bool) Event {
	return Event{kind: kindToggle, label: label, icon: icon, active: active}
}

// Toast is a notice with a label and an icon; an empty icon shows none.
func Toast(label, icon string) Event {
	return Event{kind: kindToast, label: label, icon: icon}
}

// WithPercent is ev showing percent as a level.
func (ev Event) WithPercent(percent float64) Event {
	ev.percent, ev.bar = percent, true
	return ev
}

// WithDuration is ev shown for ms milliseconds instead of osd.duration-ms.
func (ev Event) WithDuration(ms uint32) Event {
	ev.durationMS = ms
	return ev
}

// Owed is ev shown with osd.enabled off, too: the answer to what the user has
// just asked for.
func (ev Event) Owed() Event {
	ev.owed = true
	return ev
}

// WithUndo is a toast that offers to take back what it says was done.
func (ev Event) WithUndo(do func()) Event {
	ev.undo = &undo{do: do}
	return ev
}

// Undoes is whether ev offers an Undo.
func (ev Event) Undoes() bool { return ev.undo != nil }

// WithClass is a toast carrying an extra CSS class.
func (ev Event) WithClass(class string) Event {
	ev.class = class
	return ev
}

// Media is the active player's new track: its title, artist and art;
// requested says the user asked for the change.
func Media(title, artist, art string, requested bool) Event {
	return Event{kind: kindMedia, label: title, artist: artist, art: art, icon: MediaIcon, requested: requested}
}

// MediaIcon stands in for a track without art.
const MediaIcon = symbolic.Music

// Wanted is whether cfg lets ev show: osd.enabled, which an owed event does
// not ask, and osd.media for a track change.
func (ev Event) Wanted(cfg config.OsdConfig) bool {
	if !cfg.Enabled {
		return ev.owed
	}
	if ev.kind != kindMedia {
		return true
	}
	switch cfg.Media {
	case config.OsdMediaAlways:
		return true
	case config.OsdMediaRequested:
		return ev.requested
	}
	return false
}

// Duration is how long ev shows under cfg: its own duration, else
// osd.duration-ms.
func (ev Event) Duration(cfg config.OsdConfig) time.Duration {
	ms := ev.durationMS
	if ms == 0 {
		ms = cfg.DurationMS
	}
	return time.Duration(ms) * time.Millisecond
}

// classes are the card's CSS classes: osd, then muted (a muted slider),
// toggle-off (a toggle turned off), bordered (osd.border), and a toast's
// class.
func classes(ev Event, border bool) []string {
	out := []string{"osd", css.BlurBehind}
	if ev.kind == kindSlider && ev.muted {
		out = append(out, "muted")
	}
	if ev.kind == kindToggle && !ev.active {
		out = append(out, "toggle-off")
	}
	if border {
		out = append(out, "bordered")
	}
	if ev.kind == kindToast && ev.class != "" {
		out = append(out, ev.class)
	}
	return out
}

// headerLabel is the toggle header: a toggle reads "<label> On/Off", a
// toast its label.
func headerLabel(ev Event) string {
	if ev.kind != kindToggle {
		return ev.label
	}
	if ev.active {
		return shelllocale.T("osd-toggle-on", i18n.Str("label", ev.label))
	}
	return shelllocale.T("osd-toggle-off", i18n.Str("label", ev.label))
}

func valueText(ev Event) string {
	return strconv.FormatInt(int64(math.Round(ev.percent)), 10) + "%"
}

func fraction(ev Event) float64 { return min(max(ev.percent/100, 0), 1) }

// VolumeIcon is the output slider's glyph.
func VolumeIcon(percent float64, muted bool) string {
	switch {
	case muted || percent <= 0:
		return symbolic.VolumeX
	case percent < 34:
		return symbolic.Volume
	case percent < 67:
		return symbolic.Volume1
	}
	return symbolic.Volume2
}

// MicrophoneIcon is the input slider's glyph.
func MicrophoneIcon(muted bool) string {
	if muted {
		return symbolic.MicOff
	}
	return symbolic.Mic
}

// BrightnessIcon is the brightness slider's glyph.
const BrightnessIcon = symbolic.Sun
