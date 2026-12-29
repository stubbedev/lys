package client

import (
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/strftime"
	"github.com/stubbedev/lys/ui/widget"
)

// Words are what the toolkit's calendar views say themselves, in the
// desktop's language: a widget.Catalog.
type Words struct{ Clock strftime.Names }

var _ widget.Catalog = Words{}

var viewWords = map[string]string{
	"Show all all-day events":   "calendar-view-show-all",
	"Show fewer all-day events": "calendar-view-show-fewer",
	"All day":                   "calendar-all-day",
	"Today":                     "calendar-today",
	"Tomorrow":                  "calendar-tomorrow",
	"Yesterday":                 "calendar-yesterday",
	"Busy":                      "calendar-busy",
	"Untitled":                  "calendar-untitled",
	"tentative":                 "calendar-view-tentative",
	"declined":                  "calendar-view-declined",
	"busy":                      "calendar-view-busy",
	"No events":                 "calendar-view-no-events",
	"New event":                 "calendar-new-event",
	"Previous month":            "calendar-previous-month",
	"Next month":                "calendar-next-month",
	"Undo":                      "calendar-undo",
	"Cancel":                    "calendar-cancel",
	"Close":                     "calendar-close",
}

var countedWords = map[string]string{
	"%d more":   "calendar-view-more",
	"%d events": "calendar-view-events",
}

// Get implements widget.Catalog.
func (Words) Get(id string) string {
	if message, ok := viewWords[id]; ok {
		return locale.T().Get(message)
	}
	return id
}

// GetN implements widget.Catalog. The text keeps its verb, which the toolkit
// fills in.
func (Words) GetN(_, plural string, n int) string {
	message, ok := countedWords[plural]
	if !ok {
		return ""
	}
	return i18n.Unisolated(locale.T().Get(message, i18n.Int("count", int64(n)), i18n.Str("shown", "%d")))
}

// GetCtx implements widget.Catalog.
func (w Words) GetCtx(ctx, id string) string {
	if ctx == "time" {
		return map[string]string{"AM": w.Clock.AM, "PM": w.Clock.PM}[id]
	}
	return id
}
