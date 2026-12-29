package client

import (
	"context"
	"net/url"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// formCard asks the questions of a form.
func (k *asks) formCard(session agentsapi.SessionID, f agentsapi.Form) *card {
	c, t := k.c, locale.T()
	heading := t.Get("agents-ask-questions")
	if len(f.Questions) == 1 {
		heading = f.Questions[0].Question
	}
	box := k.cardBox(heading, askedBy(f.By, nil))
	out := &card{id: f.ID, root: box}
	questions := widget.NewBox(widget.Column, c.cfg.Space(tokens.SpaceMD), 0)
	replies := make([]func() agentsapi.Reply, len(f.Questions))
	changed := func() {
		if k.shown == out {
			k.enable()
		}
	}
	for i, q := range f.Questions {
		one := widget.NewBox(widget.Column, c.cfg.Space(tokens.SpaceXS), 0)
		if len(f.Questions) > 1 {
			one.Append(c.paragraph(styling.Body, q.Question, css.Heading), false)
		}
		if q.Description != "" {
			one.Append(c.paragraph(styling.Body, q.Description, css.DimLabel), false)
		}
		if q.Link != "" {
			link := k.link(q.Link)
			one.Append(k.buttons(link), false)
			out.answers = append(out.answers, link)
		}
		controls, reply := k.controls(q, changed)
		for _, w := range controls {
			one.Append(w, false)
		}
		out.answers = append(out.answers, controls...)
		replies[i] = reply
		questions.Append(one, false)
	}
	box.Append(k.bounded(questions), false)

	given := func() []agentsapi.Reply {
		all := make([]agentsapi.Reply, len(replies))
		for i, reply := range replies {
			all[i] = reply()
		}
		return all
	}
	answers := func(req agentsapi.AnswerForm) {
		req.Session, req.Ask = session, f.ID
		k.answer(func(ctx context.Context) (agentsapi.None, error) { return c.cfg.Service.AnswerForm(ctx, req) })
	}
	out.first = out.answers[0]
	out.ready = func() bool { return f.CheckReplies(given()) == nil }
	out.send = c.button(t.Get("agents-answer"), func() { answers(agentsapi.AnswerForm{Replies: given()}) }, css.SuggestedAction)
	dismiss := c.button(t.Get("agents-no-answer"), func() { answers(agentsapi.AnswerForm{Dismissed: true}) }, css.Secondary)
	out.answers = append(out.answers, out.send, dismiss)
	box.Append(k.buttons(out.send, dismiss), false)
	return out
}

// link opens a page of the web, whose host it names.
func (k *asks) link(to string) *widget.Button {
	host := to
	if u, err := url.Parse(to); err == nil {
		host = u.Host
	}
	b := k.c.button(locale.T().Get("agents-open-page", i18n.Str("host", host)), func() { k.c.page.talk.opens(to) }, css.Secondary)
	b.SetTooltip(to)
	return b
}

// controls are what a question is answered with, and what its answer is as they
// stand.
func (k *asks) controls(q agentsapi.Question, changed func()) ([]control, func() agentsapi.Reply) {
	c, t := k.c, locale.T()
	if q.Kind == agentsapi.QuestionText {
		entry := widget.NewEntry(c.cfg.Face(styling.Body), 0)
		entry.SetAccessibleName(q.Question)
		entry.OnChanged = func(string) { changed() }
		return []control{entry}, func() agentsapi.Reply { return agentsapi.Reply{Text: entry.Text()} }
	}
	choices := q.Choices
	labels := make([]string, len(choices))
	for i, o := range choices {
		labels[i] = o.Label
	}
	if q.Kind == agentsapi.QuestionYesNo {
		choices = []agentsapi.Choice{{Label: agentsapi.ChoiceYes}, {Label: agentsapi.ChoiceNo}}
		labels = []string{t.Get("agents-yes"), t.Get("agents-no")}
	}
	checks := make([]*widget.CheckButton, len(choices))
	out := make([]control, len(choices))
	for i, o := range choices {
		check := widget.NewCheckButton(false)
		text := widget.NewBox(widget.Column, 0, 0)
		text.Append(c.paragraph(styling.Body, labels[i]), false)
		if o.Description != "" {
			text.Append(c.paragraph(styling.Caption, o.Description, css.Caption, css.DimLabel), false)
		}
		check.SetChild(text)
		check.SetAccessibleName(labels[i])
		if q.Kind != agentsapi.QuestionMultiple && i > 0 {
			check.SetGroup(checks[0])
		}
		check.OnChanged = func(bool) { changed() }
		checks[i], out[i] = check, check
	}
	return out, func() agentsapi.Reply {
		var r agentsapi.Reply
		for i, check := range checks {
			if check.Checked() {
				r.Chosen = append(r.Chosen, choices[i].Label)
			}
		}
		return r
	}
}
