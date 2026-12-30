package tui

import (
	"context"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/desk"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
)

// chooseBack lists what the user said, to go back to before it.
func (c *Client) chooseBack() tea.Cmd {
	t := locale.T()
	var rows []row
	for _, m := range slices.Backward(desk.Prompts(&c.seen.View)) {
		rows = append(rows, row{
			label: desk.Beginning(m), detail: shelllocale.Desktop().Recent(m.Created.In(c.cfg.Zone), c.cfg.Now()),
			do: func() tea.Cmd { return c.lookBack(m) },
		})
	}
	c.chooser = &chooser{title: t.Get("agents-back-choose"), rows: rows, finds: true}
	if c.seen.Earlier {
		c.chooser.says = []string{t.Get("agents-back-earlier")}
	}
	return nil
}

// lookBack tells what going back to before a prompt would change, and does it
// once the user says how much of it.
func (c *Client) lookBack(to agentsapi.Message) tea.Cmd {
	id := c.session
	return call(c, func(ctx context.Context) (agentsapi.Past, error) {
		return c.cfg.Service.LookBack(ctx, agentsapi.LookBack{Session: id, Prompt: to.ID})
	}, func(past agentsapi.Past, err error) tea.Cmd {
		switch {
		case err != nil:
			return c.failed("agents-back-failed", err)
		case id != c.session || c.seen == nil:
			return nil
		}
		t, text := locale.T(), i18n.Str("text", desk.Beginning(to))
		back := func(what agentsapi.Restores) func() tea.Cmd {
			return func() tea.Cmd {
				return c.goBack(agentsapi.Rewind{Session: id, Prompt: to.ID, Restore: what}, t.Get("agents-went-back", text))
			}
		}
		rows := []row{{label: t.Get("agents-back-do"), do: back(agentsapi.RestoreConversation)}}
		if past.Count > 0 {
			rows = nil
			for _, r := range desk.Restoring {
				rows = append(rows, row{label: t.Get(r.Message), do: back(r.What)})
			}
		}
		files := desk.ReturningFiles(past, mostNamed)
		says := []string{t.Get("agents-back-drops"), "", files.Says}
		if files.Minds != "" {
			says = append(says, files.Minds)
		}
		says = append(append(says, files.Files...), "", t.Get("agents-back-stays"))
		says = append(says, firstNamed(desk.Irrevocable(&c.seen.View, to.ID, c.projects.WorksIn(c.seen.Session), c.cfg.Home))...)
		return c.confirm(t.Get("agents-back-ask", text), append(says, "", t.Get("agents-back-undo")), "agents-cancel", rows...)
	})
}

// goBack puts the session back, to be undone. What was said there stands in the
// field again.
func (c *Client) goBack(req agentsapi.Rewind, says string) tea.Cmd {
	return call(c, func(ctx context.Context) (agentsapi.Rewound, error) { return c.cfg.Service.Rewind(ctx, req) }, func(done agentsapi.Rewound, err error) tea.Cmd {
		if err != nil {
			return c.failed(desk.WhyNotBack(err), err)
		}
		if req.Restore.Conversation() {
			c.field.putBack(req.Session, desk.Draft{Text: done.Text, Files: done.Files})
		}
		return c.say(joined(says, desk.LeftAlone(done)), func() tea.Cmd {
			return c.goForth(agentsapi.UndoRewind{Session: req.Session, Rewind: done.Undo}, func() {
				if req.Restore.Conversation() && c.session == req.Session && c.field.area.Value() == done.Text {
					c.field.write(desk.Draft{})
				}
			})
		})
	})
}

// undoBack undoes the latest going back of the session, also one from before
// the client was begun.
func (c *Client) undoBack() tea.Cmd {
	s := c.seen.Session
	return c.goForth(agentsapi.UndoRewind{Session: s.ID, Rewind: s.Undo}, func() {})
}

// goForth undoes having gone back, and goes on with then.
func (c *Client) goForth(req agentsapi.UndoRewind, then func()) tea.Cmd {
	return call(c, func(ctx context.Context) (agentsapi.Rewound, error) { return c.cfg.Service.UndoRewind(ctx, req) }, func(done agentsapi.Rewound, err error) tea.Cmd {
		if err != nil {
			return c.failed("agents-undo-failed", err)
		}
		then()
		if left := desk.LeftAlone(done); left != "" {
			return c.say(left, nil)
		}
		return nil
	})
}
