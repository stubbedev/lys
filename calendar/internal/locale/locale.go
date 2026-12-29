// Package locale is lys-calendar's messages, in the desktop's language.
package locale

import (
	"embed"
	"io/fs"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
)

//go:embed all:locales
var locales embed.FS

func Assets() i18n.Assets {
	own, err := fs.Sub(locales, "locales")
	if err != nil {
		panic(err)
	}
	return i18n.NewAssets(own)
}

// T is the loader for the desktop's language.
var T = i18n.Lazy(Assets())

// When is from start to end, zero for none, in their zone; days are whole
// ones, the last of them the one before end.
func When(t *i18n.Loader, start, end time.Time, days bool) string {
	if days {
		first, last := t.WeekdayDate(start), t.WeekdayDate(end.AddDate(0, 0, -1))
		if !end.After(start) || first == last {
			return first
		}
		return i18n.Range(first, last)
	}
	switch {
	case !end.After(start):
		return t.WeekdayDateTime(start)
	case t.WeekdayDate(start) == t.WeekdayDate(end):
		return i18n.Range(t.WeekdayDateTime(start), t.Time(end))
	default:
		return i18n.Range(t.WeekdayDateTime(start), t.WeekdayDateTime(end))
	}
}

// Soon is When, without the day where it is now's.
func Soon(t *i18n.Loader, now, start, end time.Time, days bool) string {
	today := t.WeekdayDate(now)
	if days || t.WeekdayDate(start) != today || end.After(start) && t.WeekdayDate(end) != today {
		return When(t, start, end, days)
	}
	if !end.After(start) {
		return t.Time(start)
	}
	return i18n.Range(t.Time(start), t.Time(end))
}
