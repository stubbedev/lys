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
// whether to do what note says comes of it.
type question struct {
	title string
	note  string
	// verb is what a change of an event that does not repeat is agreed to by.
	verb   string
	scopes []calendarapi.Scope
	guests bool
}

var scopeMessages = map[calendarapi.Scope]string{
	calendarapi.This: "calendar-scope-this", calendarapi.Later: "calendar-scope-later", calendarapi.All: "calendar-scope-all",
}

// ofWhich has the question ask which times of what repeats a change is of, the
// usual answer first; how it repeats is not one time's to change.
func (q question) ofWhich(from, to string) question {
	q.scopes = []calendarapi.Scope{calendarapi.This, calendarapi.Later, calendarapi.All}
	if from != to {
		q.scopes = q.scopes[1:]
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
		note.AddClass("calendar-question-note")
		card.Append(note, false)
	}
	tell := calendarapi.TellNobody
	if q.guests {
		tell = calendarapi.TellGuests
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
