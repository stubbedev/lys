package client

import (
	"cmp"
	"context"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/desk"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// secretCard has the user type what a program reads without showing it.
func (k *asks) secretCard(session agentsapi.SessionID, s agentsapi.Secret) *card {
	c, t := k.c, locale.T()
	heading := t.Get("agents-ask-password")
	box := k.cardBox(symbolic.KeyRound, heading, desk.AskedBy(s.By, nil))
	box.Append(k.runsIn(s.Command, s.Dir), false)

	entry := widget.NewEntry(c.cfg.Face(styling.Body), 0)
	entry.SetEcho(widget.EchoPassword)
	entry.SetAccessibleName(cmp.Or(s.Prompt, heading))
	typing := widget.NewBox(widget.Column, c.cfg.Space(tokens.SpaceXS), 0)
	if s.Prompt != "" {
		typing.Append(c.paragraph(styling.Body, s.Prompt), false)
	}
	typing.Append(entry, false)
	typing.Append(c.paragraph(styling.Caption, t.Get("agents-ask-password-about"), css.Caption, css.DimLabel), false)
	box.Append(typing, false)

	answers := func(a agentsapi.SecretAnswer) {
		req := agentsapi.AnswerSecret{Session: session, Ask: s.ID, Answer: a}
		k.answer(func(ctx context.Context) (agentsapi.None, error) { return c.cfg.Service.AnswerSecret(ctx, req) })
	}
	send := func() {
		answers(agentsapi.SecretAnswer{Reply: agentsapi.SecretGiven, Password: agentsapi.Password(entry.Text())})
	}
	entry.OnActivate = func(string) { send() }
	out := &card{id: s.ID, root: box, hidden: entry}
	out.send, _ = c.answerButton(symbolic.Check, t.Get("agents-answer"), send, css.SuggestedAction)
	dismiss, _ := c.answerButton(symbolic.X, t.Get("agents-no-answer"), func() { answers(agentsapi.SecretAnswer{Reply: agentsapi.SecretSkipped}) }, css.Ghost)
	out.answers = []control{entry, out.send, dismiss}
	if s.Guessed {
		typing.Append(c.paragraph(styling.Caption, t.Get("agents-ask-password-guessed"), css.Caption, css.DimLabel), false)
		harmless, _ := c.answerButton(symbolic.Keyboard, t.Get("agents-no-password"), func() { answers(agentsapi.SecretAnswer{Reply: agentsapi.SecretHarmless}) }, css.Ghost)
		out.answers = append(out.answers, harmless)
		box.Append(c.buttons(out.send, dismiss, harmless), false)
		return out
	}
	box.Append(c.buttons(out.send, dismiss), false)
	return out
}
