package client

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	// beginningLen is how much of a prompt names it.
	beginningLen = 60
	// listedH is the tallest that the files and the commands of the card show,
	// in pixels at scale 1.
	listedH = 140
)

// promptsOf are what the user said in a session, the first first.
func promptsOf(v *agentsapi.View) []agentsapi.Message {
	return slices.DeleteFunc(slices.Clone(v.Messages), func(m agentsapi.Message) bool { return m.Kind != agentsapi.KindPrompt })
}

// beginning is how a prompt goes by in one line.
func beginning(m agentsapi.Message) string {
	text := []rune(strings.Join(strings.Fields(m.Text()), " "))
	switch {
	case len(text) == 0:
		return locale.T().Get("agents-only-files")
	case len(text) > beginningLen:
		return string(text[:beginningLen-1]) + "…"
	}
	return string(text)
}

// chooseBack lists what the user said, to go back to before it.
func (c *Client) chooseBack() {
	t, now := locale.T(), c.page.talk.shown
	var items []widget.CommandItem
	for _, m := range slices.Backward(promptsOf(now)) {
		items = append(items, widget.CommandItem{
			Label: beginning(m), Detail: shelllocale.Desktop().Recent(m.Created.In(c.cfg.Zone), c.cfg.now()),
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

// restoring are what can be put back, with what each is called.
var restoring = []struct {
	what    agentsapi.Restores
	message string
}{
	{agentsapi.RestoreBoth, "agents-back-both"},
	{agentsapi.RestoreConversation, "agents-back-conversation"},
	{agentsapi.RestoreFiles, "agents-back-files"},
}

func (c *Client) backCard(now *agentsapi.View, to agentsapi.Message, past agentsapi.Past) (card *widget.Box, first widget.Widget) {
	t := locale.T()
	text := i18n.Str("text", beginning(to))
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
		for _, r := range restoring {
			check := c.check(t.Get(r.message), "")
			if group == nil {
				group = check
			} else {
				check.SetGroup(group)
			}
			check.SetChecked(r.what == chosen)
			check.OnChanged = func(on bool) {
				if on {
					chosen = r.what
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

var fileMessages = map[agentsapi.FileChangeKind]string{
	agentsapi.FileCreated: "agents-back-created",
	agentsapi.FileChanged: "agents-back-changed",
	agentsapi.FileDeleted: "agents-back-deleted",
}

// changedFiles lists the files that are put back, those first that somebody
// else than the session wrote last.
func (c *Client) changedFiles(past agentsapi.Past) *widget.Box {
	t := locale.T()
	box := widget.NewBox(widget.Column, c.cfg.Space(tokens.SpaceXS), 0)
	switch {
	case !past.Kept:
		return box.Append(c.paragraph(styling.Body, t.Get("agents-back-not-kept")), false)
	case past.Count == 0:
		return box.Append(c.paragraph(styling.Body, t.Get("agents-back-same")), false)
	}
	box.Append(c.paragraph(styling.Body, t.Get("agents-back-count", i18n.Int("count", int64(past.Count)))), false)
	if past.Others > 0 {
		box.Append(c.paragraph(styling.Body, t.Get("agents-back-others", i18n.Int("count", int64(past.Others))), "agents-minded"), false)
	}
	lines := make([]string, len(past.Changes), len(past.Changes)+1)
	for i, f := range past.Changes {
		lines[i] = t.Get(fileMessages[f.Change], i18n.Str("path", f.Path))
		if f.By == agentsapi.WriterOther {
			lines[i] = t.Get("agents-back-by-other", i18n.Str("change", lines[i]))
		}
	}
	if more := past.Count - len(past.Changes); more > 0 {
		lines = append(lines, t.Get("agents-back-more", i18n.Int("count", int64(more))))
	}
	return box.Append(c.listed(lines), false)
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
	root := ""
	if in := c.projects.of(now.Session.Workspace); in != nil {
		root = in.Root
	}
	if lines := irrevocable(now, to.ID, root, c.cfg.Home); len(lines) > 0 {
		box.Append(c.listed(lines), false)
	}
	return box
}

// irrevocable are the commands that ran in a session from a prompt on, and the
// files outside of root that it changed.
func irrevocable(now *agentsapi.View, from agentsapi.MessageID, root, home string) []string {
	var out []string
	add := func(line string) {
		if line != "" && !slices.Contains(out, line) {
			out = append(out, line)
		}
	}
	for _, m := range now.Messages {
		if m.ID < from {
			continue
		}
		for _, p := range m.Parts {
			r, ok := p.(agentsapi.Result)
			if !ok {
				continue
			}
			d := r.Detail
			switch _, inside := within(root, d.Path); {
			case d.Exit != nil || d.Job != "":
				first, _, _ := strings.Cut(d.Action, "\n")
				add(first)
			case filepath.IsAbs(d.Path) && !inside && (d.Added > 0 || d.Removed > 0):
				add(xdg.CollapseHome(d.Path, home))
			}
		}
	}
	return out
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
					w.putBack(req.Session, draft{text: now.Text, files: now.Files})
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
					w.write(draft{})
				}
				c.tellLeft(now)
			})
			return nil
		},
	}
	var try func()
	try = func() {
		c.make(r.again, func() { c.history.Add(text, r) }, func(err error) {
			message := "agents-back-failed"
			if errors.Is(err, &agentsapi.Error{Code: agentsapi.CodeBusy}) {
				message = "agents-back-busy"
			}
			c.failed(message, err, try)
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
	if len(r.Left) > 0 {
		c.cfg.Host.Offer(locale.T().Get("agents-back-left", i18n.Int("count", int64(len(r.Left))), i18n.Str("files", strings.Join(r.Left, ", "))), "", nil)
	}
}
