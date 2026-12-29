package client

import (
	"context"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/ical"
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

// invitation is who asks the user to an event, and the answers to that.
type invitation struct {
	*widget.Box
	e       *editor
	buttons [len(replies)]*widget.Button
	// which asks which times of an event that repeats the answer to is.
	which *widget.Box
}

func (e *editor) addInvitation() {
	if e.was.Mine || e.was.Answer == "" || e.was.ReadOnly {
		return
	}
	cfg, t := e.c.cfg, locale.T()
	v := &invitation{Box: widget.NewBox(widget.Column, cfg.Space(tokens.SpaceSM), 0), e: e}
	v.AddClass("calendar-invitation")
	who := widget.NewLabel(cfg.Face(styling.Body), t.Get("calendar-invited-by", i18n.Str("who", personName(e.was.Organizer))), 0)
	who.SetEllipsize(widget.EllipsizeEnd)
	v.Append(who, false)
	line := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceXS), 0)
	for i, r := range replies {
		b := widget.NewButton(widget.NewLabel(cfg.Face(styling.Body), t.Get(r.label), 0), 0, 0)
		b.AddClass(css.Small)
		b.OnClick = func() { v.pick(r) }
		v.buttons[i] = b
		line.AppendAligned(b, false, widget.AlignCenter)
	}
	v.Append(line, false)
	v.which = widget.NewBox(widget.Row, cfg.Space(tokens.SpaceXS), 0)
	v.which.SetVisible(false)
	v.Append(v.which, false)
	v.mark()
	e.Append(v, false)
}

// mark has the answer given stand out, or, before there is one, the one to
// give.
func (v *invitation) mark() {
	given := v.e.was.Answer
	for i, r := range replies {
		b := v.buttons[i]
		b.SetClass(css.SuggestedAction, given == ical.AnswerNeeded && r.answer == ical.Accepted)
		b.SetClass(css.Outline, given != ical.AnswerNeeded || r.answer != ical.Accepted)
		b.SetClass("selected", given == r.answer)
	}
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
	v.mark()
	v.e.c.answer(was, scope, r, func() {
		v.e.was.Answer = was.Answer
		v.mark()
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
