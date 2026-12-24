package osd

import (
	"cmp"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/mpris"
	"github.com/stubbedev/lys/desktop/shell/osdview"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/shell/service/keytoggles"
	"github.com/stubbedev/lys/shell/service/widgetipc"
)

// toggleEvent is a lock key's flash: the key's name and glyph.
func toggleEvent(e keytoggles.Event) osdview.Event {
	switch e.Key {
	case keytoggles.NumLock:
		return osdview.Toggle(shelllocale.T("osd-num-lock"), symbolic.Hash, e.Active)
	case keytoggles.ScrollLock:
		return osdview.Toggle(shelllocale.T("osd-scroll-lock"), symbolic.ArrowUpDown, e.Active)
	}
	return osdview.Toggle(shelllocale.T("osd-caps-lock"), symbolic.ALargeSmall, e.Active)
}

// LayoutIcon is the keyboard layout notice's glyph.
const LayoutIcon = symbolic.Keyboard

// layoutEvent is the keyboard layout now active, shown by name.
func layoutEvent(name string) osdview.Event { return osdview.Toast(name, LayoutIcon) }

// ToastEvent is a toast's flash: its preset supplies the label and icon
// that it leaves empty. An unknown preset is dbusx.ErrNotFound.
func ToastEvent(toast widgetipc.Toast, presets config.OsdConfig) (osdview.Event, error) {
	var preset widgetipc.Preset
	if toast.Preset != "" {
		p, ok := presets.Preset(toast.Preset)
		if !ok {
			return osdview.Event{}, dbusx.ErrNotFound.Errorf("no toast preset is called %q", toast.Preset)
		}
		preset = Preset(p)
	}
	ev := osdview.Toast(cmp.Or(toast.Label, preset.Label), cmp.Or(toast.Icon, preset.Icon)).WithClass(toast.Class)
	if toast.Percentage != nil {
		ev = ev.WithPercent(*toast.Percentage)
	}
	if toast.DurationMS != 0 {
		ev = ev.WithDuration(toast.DurationMS)
	}
	return ev, nil
}

// Preset is a configured toast as Widget1 tells of it.
func Preset(p config.ToastPreset) widgetipc.Preset {
	return widgetipc.Preset{ID: p.ID, Label: deref(p.Label), Icon: deref(p.Icon)}
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// NowPlaying is the active player's new track: its art, title and
// artist.
func NowPlaying(c mpris.TrackChange) osdview.Event {
	return osdview.Media(c.Player.Title, c.Player.Artist, c.Player.ArtURL, c.Requested)
}
