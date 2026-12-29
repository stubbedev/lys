package client

import (
	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// question is what has to be asked before an event changes: which times of
// one that repeats, whether to tell the guests of one that has some, and
// whether to do what note says comes of it, that others are told among it.
type question struct {
	title string
	note  string
	// verb is what a change of an event that does not repeat is agreed to by.
	verb   string
	scopes []calendarapi.Scope
	guests bool
	told   bool
}

var scopeMessages = map[calendarapi.Scope]string{
	calendarapi.This: "calendar-scope-this", calendarapi.Later: "calendar-scope-later", calendarapi.All: "calendar-scope-all",
}

// ofWhich has the question ask by title which times of what repeats a change is
// of, the usual answer first; how it repeats is not one time's to change.
func (q question) ofWhich(title, from, to string) question {
	q.title = title
	q.scopes = []calendarapi.Scope{calendarapi.This, calendarapi.Later, calendarapi.All}
	if from != to {
		q.scopes = q.scopes[1:]
	}
	return q
}

// noteChars is how wide a note is at most, in letters.
const noteChars = 44

// toGuests has the question ask whether to tell the guests of d, who are now
// after it, or say that its server does.
func (q question) toGuests(d calendarapi.Details, now []calendarapi.Guest) question {
	switch {
	case !hasToTell(d, now):
	case d.Told:
		q.told, q.note = true, locale.T().Get("calendar-server-tells-guests")
	default:
		q.guests = true
	}
	return q
}

// away has the question say whom the server of d tells that it is gone from its
// calendar.
func (q question) away(d calendarapi.Details) question {
	if d.Told && !d.Mine {
		q.told, q.note = true, locale.T().Get("calendar-server-tells-organizer")
	}
	return q
}

// hasToTell is whether there is someone to tell of a change of d, whose guests
// are now after it.
func hasToTell(d calendarapi.Details, now []calendarapi.Guest) bool {
	return d.Mine && len(d.Event.Guests)+len(now) > 0
}

// settle asks q beside at, once, and does it as was answered; without an
// answer it is given up.
func (c *Client) settle(q question, at widget.Boundser, do func(calendarapi.Scope, calendarapi.Tell), give func()) {
	if len(q.scopes) == 0 && !q.guests && q.note == "" {
		do(calendarapi.All, calendarapi.TellNobody)
		return
	}
	cfg, t := c.cfg, locale.T()
	card := widget.NewBox(widget.Column, cfg.Space(tokens.SpaceXS), cfg.Space(tokens.SpaceMD))
	card.AddClass("calendar-question")
	card.SetAccessibleName(q.title)
	name := widget.NewLabel(cfg.Face(styling.Body), q.title, 0)
	name.AddClass(css.Heading)
	card.Append(name, false)
	if q.note != "" {
		note := widget.NewLabel(cfg.Face(styling.Body), q.note, 0)
		note.SetWrap(true)
		note.SetMaxWidthChars(noteChars)
		card.Append(note, false)
	}
	tell := calendarapi.TellNobody
	if q.guests || q.told {
		tell = calendarapi.TellGuests
	}
	if q.guests {
		check := widget.NewCheckButton(true)
		check.SetChild(widget.NewLabel(cfg.Face(styling.Body), t.Get("calendar-tell-guests"), 0))
		check.OnChanged = func(on bool) {
			tell = calendarapi.TellNobody
			if on {
				tell = calendarapi.TellGuests
			}
		}
		card.Append(check, false)
	}
	var dismiss func()
	answered := false
	var usual widget.Widget
	answer := func(label string, scope calendarapi.Scope) {
		b := widget.NewButton(widget.NewLabel(cfg.Face(styling.Body), label, 0), 0, 0)
		class := css.Outline
		if usual == nil {
			usual, class = b, css.SuggestedAction
		}
		b.AddClass(class, css.Small)
		b.OnClick = func() {
			answered = true
			dismiss()
			do(scope, tell)
		}
		card.Append(b, false)
	}
	for _, scope := range q.scopes {
		answer(t.Get(scopeMessages[scope]), scope)
	}
	if len(q.scopes) == 0 {
		answer(q.verb, calendarapi.All)
	}
	dismiss = c.popover(app.PopoverConfig{Anchor: at, Gravity: app.GravityRight, Content: card, Focus: usual, OnClosed: func() {
		if !answered {
			give()
		}
	}})
}
