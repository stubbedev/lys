package client

import (
	"context"
	"slices"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/desk"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	// listedH is the tallest that the files and the commands of the card show,
	// in pixels at scale 1.
	listedH = 140
)

// chooseBack lists what the user said, to go back to before it.
func (c *Client) chooseBack() {
	t, now := locale.T(), c.page.talk.shown
	var items []widget.CommandItem
	for _, m := range slices.Backward(desk.Prompts(now)) {
		items = append(items, widget.CommandItem{
			Label: desk.Beginning(m), Detail: shelllocale.Desktop().Recent(m.Created.In(c.cfg.Zone), c.cfg.now()),
			OnSelect: func() {
				c.closeCard()
				c.lookBack(m)
			},
		})
	}
	list := widget.NewCommandList(c.cfg.Face(styling.Body), widget.CommandGroup{Items: items})
	list.SetAccessibleName(t.Get("agents-back-choose"))
	card := c.card(t.Get("agents-back-choose"))
	card.Append(c.bounded(list, reviewH), false)
	if now.Earlier {
		card.Append(c.paragraph(styling.Caption, t.Get("agents-back-earlier"), css.Caption, css.DimLabel), false)
	}
	c.popover(c.page.talk.composer.frame, card, list)
}

// lookBack shows what going back to before a prompt would change, and does it
// once the user says so.
func (c *Client) lookBack(to agentsapi.Message) {
	id := c.open()
	ask(c, func(ctx context.Context) (agentsapi.Past, error) {
		return c.cfg.Service.LookBack(ctx, agentsapi.LookBack{Session: id, Prompt: to.ID})
	}, func(past agentsapi.Past, err error) {
		if err != nil {
			c.failed("agents-back-failed", err, func() { c.lookBack(to) })
			return
		}
		if shown := c.page.talk.shown; shown != nil && shown.Session.ID == id {
			card, first := c.backCard(shown, to, past)
			c.popover(c.page.talk.composer.frame, card, first)
		}
	})
}

func (c *Client) backCard(now *agentsapi.View, to agentsapi.Message, past agentsapi.Past) (card *widget.Box, first widget.Widget) {
	t := locale.T()
	text := i18n.Str("text", desk.Beginning(to))
	card = c.card(t.Get("agents-back-ask", text))
	dropped, files := c.paragraph(styling.Body, t.Get("agents-back-drops")), c.changedFiles(past)
	chosen := agentsapi.RestoreConversation
	lay := func() {
		dropped.SetVisible(chosen.Conversation())
		files.SetVisible(chosen.Files() || past.Count == 0)
	}
	if past.Count > 0 {
		chosen = agentsapi.RestoreBoth
		choices := widget.NewBox(widget.Column, c.cfg.Space(tokens.SpaceXS), 0)
		var group *widget.CheckButton
		for _, r := range desk.Restoring {
			check := c.check(t.Get(r.Message), "")
			if group == nil {
				group = check
			} else {
				check.SetGroup(group)
			}
			check.SetChecked(r.What == chosen)
			check.OnChanged = func(on bool) {
				if on {
					chosen = r.What
					lay()
				}
			}
			choices.Append(check, false)
		}
		card.Append(choices, false)
	}
	lay()
	card.Append(dropped, false)
	card.Append(files, false)
	card.Append(c.stays(now, to), false)
	card.Append(c.paragraph(styling.Caption, t.Get("agents-back-undo"), css.Caption, css.DimLabel), false)
	back := c.button(t.Get("agents-back-do"), func() {
		c.closeCard()
		c.goBack(agentsapi.Rewind{Session: now.Session.ID, Prompt: to.ID, Restore: chosen}, t.Get("agents-went-back", text))
	}, css.SuggestedAction)
	card.Append(c.buttons(back, c.button(t.Get("agents-cancel"), func() { c.closeCard() }, css.Secondary)), false)
	return card, back
}

// changedFiles lists the files that are put back.
func (c *Client) changedFiles(past agentsapi.Past) *widget.Box {
	what := desk.ReturningFiles(past, len(past.Changes))
	box := widget.NewBox(widget.Column, c.cfg.Space(tokens.SpaceXS), 0)
	box.Append(c.paragraph(styling.Body, what.Says), false)
	if what.Minds != "" {
		box.Append(c.paragraph(styling.Body, what.Minds, "agents-minded"), false)
	}
	if len(what.Files) > 0 {
		box.Append(c.listed(what.Files), false)
	}
	return box
}

// listed is lines, one paragraph each, that scroll when there are many.
func (c *Client) listed(lines []string) widget.Widget {
	list := widget.NewBox(widget.Column, 0, 0)
	list.AddClass("agents-listed")
	for _, line := range lines {
		list.Append(c.paragraph(styling.Caption, line, css.Caption), false)
	}
	return c.bounded(list, listedH)
}

// stays tells what going back does not take back: the commands that ran since,
// and what was changed outside of the project.
func (c *Client) stays(now *agentsapi.View, to agentsapi.Message) widget.Widget {
	t := locale.T()
	box := widget.NewBox(widget.Column, c.cfg.Space(tokens.SpaceXS), 0)
	box.Append(c.paragraph(styling.Body, t.Get("agents-back-stays")), false)
	if lines := desk.Irrevocable(now, to.ID, c.projects.WorksIn(now.Session), c.cfg.Home); len(lines) > 0 {
		box.Append(c.listed(lines), false)
	}
	return box
}

// goBack puts a session back, to be undone. What was said there stands in the
// field again.
func (c *Client) goBack(req agentsapi.Rewind, text string) {
	service, w := c.cfg.Service, c.page.talk.composer
	var done agentsapi.Rewound
	r := reversal{
		again: func(ctx context.Context) error {
			now, err := service.Rewind(ctx, req)
			if err != nil {
				return err
			}
			c.cfg.Host.Invoke(func() {
				done = now
				if req.Restore.Conversation() {
					w.putBack(req.Session, desk.Draft{Text: now.Text, Files: now.Files})
				}
				c.tellLeft(now)
			})
			return nil
		},
		back: func(ctx context.Context) error {
			now, err := service.UndoRewind(ctx, agentsapi.UndoRewind{Session: req.Session, Rewind: done.Undo})
			if err != nil {
				return err
			}
			c.cfg.Host.Invoke(func() {
				if req.Restore.Conversation() && w.session == req.Session && w.field.Text() == done.Text {
					w.write(desk.Draft{})
				}
				c.tellLeft(now)
			})
			return nil
		},
	}
	var try func()
	try = func() {
		c.make(r.again, func() { c.history.Add(text, r) }, func(err error) {
			c.failed(desk.WhyNotBack(err), err, try)
		})
	}
	try()
}

// undoBack undoes the latest going back of the session that is shown, also one
// from before the window was opened.
func (c *Client) undoBack() {
	s := c.page.talk.shown.Session
	c.make(func(ctx context.Context) error {
		now, err := c.cfg.Service.UndoRewind(ctx, agentsapi.UndoRewind{Session: s.ID, Rewind: s.Undo})
		if err == nil {
			c.cfg.Host.Invoke(func() { c.tellLeft(now) })
		}
		return err
	}, func() {}, func(err error) { c.failed("agents-undo-failed", err, c.undoBack) })
}

// tellLeft tells of files that were not put back, as somebody wrote them in the
// meantime.
func (c *Client) tellLeft(r agentsapi.Rewound) {
	if says := desk.LeftAlone(r); says != "" {
		c.cfg.Host.Offer(says, "", nil)
	}
}
