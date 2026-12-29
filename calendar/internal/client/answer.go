package client

import (
	"context"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// reply is an answer to an invitation: on its button, and once it is given.
type reply struct {
	answer      ical.Answer
	label, said string
}

var replies = [...]reply{
	{ical.Accepted, "calendar-answer-accept", "calendar-answered-accepted"},
	{ical.Tentative, "calendar-answer-tentative", "calendar-answered-tentative"},
	{ical.Declined, "calendar-answer-decline", "calendar-answered-declined"},
}

// asking is who asks the user to an event, and the answers to that.
type asking struct {
	*widget.Box
	buttons [len(replies)]*widget.Button
}

func newAsking(c *Client, who calendarapi.Person, pick func(reply)) asking {
	cfg, t := c.cfg, locale.T()
	a := asking{Box: widget.NewBox(widget.Column, cfg.Space(tokens.SpaceSM), 0)}
	a.AddClass("calendar-invitation")
	name := widget.NewLabel(cfg.Face(styling.Body), "", 0)
	c.called.Tell(who.Address, personName(who), func(who string) { name.SetText(t.Get("calendar-invited-by", i18n.Str("who", who))) })
	name.SetEllipsize(widget.EllipsizeEnd)
	a.AppendAligned(c.over(name, who), false, widget.AlignStart)
	line := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceXS), 0)
	for i, r := range replies {
		b := widget.NewButton(widget.NewLabel(cfg.Face(styling.Body), t.Get(r.label), 0), 0, 0)
		b.AddClass(css.Small)
		b.OnClick = func() { pick(r) }
		a.buttons[i] = b
		line.AppendAligned(b, false, widget.AlignCenter)
	}
	a.Append(line, false)
	return a
}

// mark has the answer given stand out, or, before there is one, the one to
// give.
func (a asking) mark(given ical.Answer) {
	for i, r := range replies {
		b := a.buttons[i]
		b.SetClass(css.SuggestedAction, given == ical.AnswerNeeded && r.answer == ical.Accepted)
		b.SetClass(css.Outline, given != ical.AnswerNeeded || r.answer != ical.Accepted)
		b.SetClass("selected", given == r.answer)
	}
}

// invitation is the answers to an event of the calendar.
type invitation struct {
	asking
	e *editor
	// which asks which times of an event that repeats the answer to is.
	which *widget.Box
}

func (e *editor) addInvitation() {
	if e.was.Mine || e.was.Answer == "" || e.was.ReadOnly {
		return
	}
	cfg := e.c.cfg
	v := &invitation{e: e}
	v.asking = newAsking(e.c, e.was.Organizer, v.pick)
	v.which = widget.NewBox(widget.Row, cfg.Space(tokens.SpaceXS), 0)
	v.which.SetVisible(false)
	v.Append(v.which, false)
	v.mark(v.e.was.Answer)
	e.Append(v, false)
}

// pick gives r, for one that repeats once it is said to which times.
func (v *invitation) pick(r reply) {
	if !v.e.was.Repeats {
		v.give(r, calendarapi.All)
		return
	}
	cfg := v.e.c.cfg
	v.which.Clear()
	for _, scope := range []calendarapi.Scope{calendarapi.All, calendarapi.This} {
		b := widget.NewButton(widget.NewLabel(cfg.Face(styling.Body), locale.T().Get(scopeMessages[scope]), 0), 0, 0)
		b.AddClass(css.Ghost, css.Small)
		b.OnClick = func() { v.give(r, scope) }
		v.which.AppendAligned(b, false, widget.AlignCenter)
	}
	v.which.SetVisible(true)
}

func (v *invitation) give(r reply, scope calendarapi.Scope) {
	was := v.e.was
	v.e.was.Answer = r.answer
	v.which.SetVisible(false)
	v.mark(v.e.was.Answer)
	v.e.c.answer(was, scope, r, func() {
		v.e.was.Answer = was.Answer
		v.mark(v.e.was.Answer)
	})
}

// answer answers the invitation to d, on show at once; refused is for when
// that does not go through.
func (c *Client) answer(d calendarapi.Details, scope calendarapi.Scope, r reply, refused func()) {
	shown := newDraft(d)
	shown.was.Answer = r.answer
	c.book.replace(c.draftItem(shown))
	ask(c, func(ctx context.Context) (calendarapi.Changed, error) {
		return c.cfg.Service.Answer(ctx, d.Key, scope, r.answer, "")
	}, func(done calendarapi.Changed, err error) {
		if err != nil {
			refused()
		}
		c.settled(r.said, done.Undo, err, func() { c.answer(d, scope, r, refused) })
	})
}

// openInvitation shows the invitation that a file is, to answer it: only then
// is it in the calendar.
func (c *Client) openInvitation(name string, message []byte) {
	ask(c, func(ctx context.Context) (calendarapi.Invitation, error) {
		return c.cfg.Service.Invitation(ctx, message)
	},
		func(inv calendarapi.Invitation, err error) {
			if err != nil {
				c.failed(locale.T().Get("calendar-file-failed", i18n.Str("name", name)), err, func() { c.openInvitation(name, message) })
				return
			}
			c.goTo(c.dayOf(inv.Event.Event.Start))
			c.showInvitation(inv, message)
		})
}

func (c *Client) showInvitation(inv calendarapi.Invitation, message []byte) {
	cfg, e := c.cfg, inv.Event.Event
	when := c.book.when(e.Start, e.End)
	name := widget.NewLabel(cfg.Face(styling.Subtitle), title(e.Summary), 0)
	name.SetWrap(true)
	name.AddClass("calendar-invitation-title")
	at := widget.NewLabel(cfg.Face(styling.Body), c.sayWhen(when), 0)
	at.AddClass(css.DimLabel, "calendar-invitation-title")
	var dismiss func()
	a := newAsking(c, inv.Event.Organizer, func(r reply) {
		dismiss()
		c.answerMessage(message, r)
	})
	a.mark(ical.AnswerNeeded)
	card := c.card("calendar-event-popover", name)
	card.SetSizeRequest(cfg.Px(popoverW), 0)
	card.Append(at, false)
	card.Append(a, false)
	dismiss = c.popover(app.PopoverConfig{
		Anchor: c.beside(c.views.shown.draft(when)), Gravity: app.GravityRight, Content: card, Focus: a.buttons[0],
		OnClosed: func() { c.views.shown.draft(nil) },
	})
}

func (c *Client) answerMessage(message []byte, r reply) {
	ask(c, func(ctx context.Context) (calendarapi.Changed, error) {
		return c.cfg.Service.AnswerMessage(ctx, message, "", r.answer, "")
	}, func(done calendarapi.Changed, err error) {
		c.settled(r.said, done.Undo, err, func() { c.answerMessage(message, r) })
	})
}
