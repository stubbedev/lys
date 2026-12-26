package settings

import (
	"fmt"
	"log"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/region"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

// sessionRegion is the region of the session's locale, as lys-shell
// reads it for the fields that follow it.
func (h host) region() (region.Prefs, error) { return region.Read(h.locales, h.env) }

// followsRegion says under the row, while its field holds regional,
// what the session's region makes of it.
func followsRegion(regional string, words func(host, region.Prefs) (string, error)) rowOpt {
	follow := regionFollow{regional: regional, words: words}
	return func(r *rowSpec) {
		inner, path := r.editor, r.path
		r.editor = func(k *kit, s valuePlace, meta config.FieldMeta) control {
			c := inner
			if c == nil {
				c = func(k *kit, s valuePlace, meta config.FieldMeta) control {
					ctl, err := autoEditor(k, s, path, meta)
					if err != nil {
						log.Panicf("settings: %s: %v", path, err)
					}
					return ctl
				}
			}
			return newRegionHint(k, slotOf[string](s), c(k, s, meta), follow)
		}
	}
}

// regionFollow is a field's value that follows the region, and what the
// region makes of it.
type regionFollow struct {
	regional string
	words    func(host, region.Prefs) (string, error)
}

// regionHint is a field's control with what the region resolves it to
// below it while the field follows the region.
type regionHint struct {
	onBox
	k      *kit
	slot   slot[string]
	inner  control
	hint   *inlineState
	follow regionFollow
}

func newRegionHint(k *kit, s slot[string], inner control, follow regionFollow) *regionHint {
	h := &regionHint{k: k, slot: s, inner: inner, follow: follow}
	h.root = rootBox{widget.NewBox(widget.Column, widget.Current().Spacing/2, 0), owned{h}}
	h.hint = k.inlineState()
	h.root.Append(inner.widget(), false)
	h.root.Append(h.hint.widget(), false)
	h.show()
	return h
}

func (h *regionHint) refresh() {
	h.inner.refresh()
	h.show()
}

func (h *regionHint) show() {
	if h.slot.shown() != h.follow.regional {
		h.hint.Clear()
		return
	}
	text, err := h.regionWords()
	if err != nil {
		text = locale.T().Get("settings-region-unreadable")
	}
	h.hint.Note(text, err)
}

func (h *regionHint) regionWords() (string, error) {
	prefs, err := h.k.region()
	if err != nil {
		return "", err
	}
	return h.follow.words(h.k.host, prefs)
}

func regionTemperature(_ host, p region.Prefs) (string, error) {
	if p.Imperial {
		return locale.T().Get("settings-region-follows-fahrenheit"), nil
	}
	return locale.T().Get("settings-region-follows-celsius"), nil
}

func regionClock(_ host, p region.Prefs) (string, error) {
	if p.TwelveHour {
		return locale.T().Get("settings-region-follows-12h"), nil
	}
	return locale.T().Get("settings-region-follows-24h"), nil
}

// aSunday is a Sunday, the day the days of a week are counted from.
var aSunday = time.Date(2024, time.January, 7, 12, 0, 0, 0, time.UTC)

func regionWeek(h host, p region.Prefs) (string, error) {
	day, err := h.timeLocale().Format("%A", aSunday.AddDate(0, 0, int(p.WeekStart)))
	if err != nil {
		return "", fmt.Errorf("name the region's first weekday %s: %w", p.WeekStart, err)
	}
	return locale.T().Get("settings-region-follows-week", i18n.Str("day", day)), nil
}

var (
	temperatureFollowsRegion = followsRegion(string(config.TemperatureUnitRegion), regionTemperature)
	clockFollowsRegion       = followsRegion(string(config.TimeFormatRegion), regionClock)
	weekFollowsRegion        = followsRegion(string(config.WeekStartAuto), regionWeek)
)
