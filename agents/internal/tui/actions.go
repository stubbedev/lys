package tui

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/desk"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/xdg"
)

// actionsKey opens the list of what can be done.
const actionsKey = "ctrl+p"

// findKey opens and closes what looks for something in what was said.
const findKey = "ctrl+f"

// mostNamed is how many files or commits are named before something is done
// about them.
const mostNamed = 8

// action is what can be done from the list of actions, and by its key, "" for
// none.
type action struct {
	name, key string
	do        func() tea.Cmd
}

// actions are what can be done as things stand.
func (c *Client) actions() []action {
	if c.seen == nil {
		return []action{{"agents-sessions", "ctrl+s", c.chooseSession}, {"agents-open-project", "ctrl+o", c.chooseProject}}
	}
	s := c.seen.Session
	out := []action{{"agents-new", "ctrl+n", func() tea.Cmd { return c.begin(s.Workspace) }}, {"agents-sessions", "ctrl+s", c.chooseSession}, {"agents-open-project", "ctrl+o", c.chooseProject}}
	if c.undo != nil {
		out = append(out, action{"agents-undo", undoKey, c.undoLatest})
	} else if desk.WentBack(&c.seen.View) {
		out = append(out, action{"agents-back-undone", undoKey, c.undoBack})
	}
	out = append(out, action{"agents-model", "ctrl+l", c.chooseModel}, action{"agents-effort", "", c.chooseEffort}, action{"agents-approvals", "", c.chooseApprovals})
	out = append(out, action{"agents-editor", "ctrl+g", c.edit})
	out = append(out, action{"agents-goal", "", c.askGoal})
	if s.Goal != nil {
		out = append(out, action{"agents-goal-clear", "", c.clearGoal})
	}
	if c.fresh() {
		if c.start.branches.Copies {
			out = append(out, action{"agents-place", "", c.choosePlace})
		}
		return out
	}
	out = append(out, action{"agents-find", findKey, c.find})
	if desk.Rested(&c.seen.View) {
		out = append(out, action{"agents-go-back", "ctrl+r", c.chooseBack})
	}
	if s.Worktree != nil {
		out = append(out, action{"agents-copy-bring", "", c.bringOver}, action{"agents-copy-drop", "", c.dropCopy})
	}
	if c.seen.Turn == nil {
		out = append(out, action{"agents-fold", "", c.fold})
	}
	return append(out, action{"agents-rename", "f2", c.rename}, action{"agents-delete", "", c.deleteSession})
}

// undoKey undoes the latest change that can be.
const undoKey = "ctrl+z"

// keyName is how a key is written in the hints.
func keyName(key string) string {
	parts := strings.Split(key, "+")
	for i, p := range parts {
		parts[i] = strings.ToUpper(p[:min(1, len(p))]) + p[min(1, len(p)):]
	}
	return strings.Join(parts, "+")
}

func (c *Client) chooseAction() tea.Cmd {
	all := c.actions()
	rows := make([]row, len(all))
	for i, a := range all {
		rows[i] = row{label: locale.T().Get(a.name), detail: keyName(a.key), do: a.do}
	}
	c.chooser = &chooser{title: locale.T().Get("agents-more-actions"), rows: rows, finds: true}
	return nil
}

func (c *Client) undoLatest() tea.Cmd {
	undo := c.undo
	c.undo, c.notice = nil, ""
	return undo()
}

func (c *Client) chooseSession() tea.Cmd {
	var rows []row
	for _, s := range c.projects.Recent(c.session, desk.ReadSessions) {
		rows = append(rows, row{label: desk.Title(s), detail: c.about(s), do: func() tea.Cmd { return c.open(s.ID) }})
	}
	c.chooser = &chooser{title: locale.T().Get("agents-sessions"), rows: rows, finds: true}
	return nil
}

// chooseProject begins a session in another project: one that is known, or the
// folder that is typed.
func (c *Client) chooseProject() tea.Cmd {
	var rows []row
	for _, p := range c.projects.LatestFirst(len(c.projects.All)) {
		rows = append(rows, row{label: c.projects.Name(p), detail: xdg.CollapseHome(p.Root, c.cfg.Home), do: func() tea.Cmd { return c.begin(p.ID) }})
	}
	c.chooser = &chooser{title: locale.T().Get("agents-open-project"), rows: rows, finds: true, takes: func(typed string) tea.Cmd {
		if rest, ok := strings.CutPrefix(typed, "~"); ok {
			typed = c.cfg.Home + rest
		}
		if !filepath.IsAbs(typed) {
			typed = filepath.Join(c.cfg.Dir, typed)
		}
		return c.openProject(filepath.Clean(typed))
	}}
	return nil
}

func (c *Client) change(req agentsapi.ChangeSession) tea.Cmd {
	req.Session = c.session
	return call(c, func(ctx context.Context) (agentsapi.Session, error) { return c.cfg.Service.ChangeSession(ctx, req) }, func(_ agentsapi.Session, err error) tea.Cmd {
		if err != nil {
			return c.failed("agents-change-failed", err)
		}
		return nil
	})
}

// among opens a list in which the row now is marked.
func (c *Client) among(title string, now int, rows []row) tea.Cmd {
	c.chooser = &chooser{title: locale.T().Get(title), rows: rows, at: max(0, now), finds: true}
	return nil
}

// withModels goes on with the models there are.
func (c *Client) withModels(then func([]agentsapi.Model) tea.Cmd) tea.Cmd {
	id := c.session
	return call(c, func(ctx context.Context) ([]agentsapi.Model, error) {
		return c.cfg.Service.Models(ctx, agentsapi.None{})
	}, func(models []agentsapi.Model, err error) tea.Cmd {
		switch {
		case err != nil:
			return c.failed("agents-models-failed", err)
		case len(models) == 0:
			c.problem = locale.T().Get(desk.NoModelMessage)
			return nil
		case id != c.session || c.seen == nil:
			return nil
		}
		return then(models)
	})
}

func (c *Client) chooseModel() tea.Cmd {
	return c.withModels(func(models []agentsapi.Model) tea.Cmd {
		rows := make([]row, len(models))
		for i, m := range models {
			rows[i] = row{label: m.Ref.Name(), detail: m.Ref.Provider, do: func() tea.Cmd { return c.change(agentsapi.ChangeSession{Model: &m.Ref}) }}
		}
		return c.among("agents-model", slices.IndexFunc(models, func(m agentsapi.Model) bool { return m.Ref == c.seen.Session.Model }), rows)
	})
}

func (c *Client) chooseEffort() tea.Cmd {
	return c.withModels(func(models []agentsapi.Model) tea.Cmd {
		t, efforts := locale.T(), []agentsapi.Effort{agentsapi.EffortDefault}
		if i := slices.IndexFunc(models, func(m agentsapi.Model) bool { return m.Ref == c.seen.Session.Model }); i >= 0 {
			efforts = append(efforts, models[i].Efforts...)
		}
		rows := make([]row, len(efforts))
		for i, e := range efforts {
			rows[i] = row{label: t.Get(desk.EffortMessages[e]), detail: t.Get(desk.EffortMessages[e] + "-detail"), do: func() tea.Cmd { return c.change(agentsapi.ChangeSession{Effort: &e}) }}
		}
		return c.among("agents-effort", slices.Index(efforts, c.seen.Session.Effort), rows)
	})
}

// chooseApprovals has the session ask when the user says. That it is not to ask
// at all is asked back.
func (c *Client) chooseApprovals() tea.Cmd {
	t, all := locale.T(), agentsapi.ApprovalsByCare()
	rows := make([]row, len(all))
	for i, to := range all {
		do := func() tea.Cmd { return c.change(agentsapi.ChangeSession{Approvals: &to}) }
		if to == agentsapi.ApproveAll {
			sure := row{label: t.Get(desk.ApprovalMessages[to]), do: do}
			do = func() tea.Cmd {
				return c.confirm(t.Get("agents-never-ask"), []string{
					t.Get("agents-never-ask-means", i18n.Str("project", c.projects.NameOf(c.seen.Session))), t.Get("agents-never-ask-ends"),
				}, "agents-cancel", sure)
			}
		}
		rows[i] = row{label: t.Get(desk.ApprovalMessages[to]), detail: t.Get(desk.ApprovalMessages[to] + "-detail"), do: do}
	}
	return c.among("agents-approvals", slices.Index(all, c.seen.Session.Approvals), rows)
}

func (c *Client) choosePlace() tea.Cmd {
	t, s, can := locale.T(), c.seen.Session, c.start.branches
	in := func(to agentsapi.Place) func() tea.Cmd {
		return func() tea.Cmd { return c.change(agentsapi.ChangeSession{Place: &to}) }
	}
	now := t.Get("agents-place-now")
	if can.Current != "" {
		now = t.Get("agents-place-now-on", i18n.Str("branch", can.Current))
	}
	from := func() tea.Cmd {
		rows := []row{{label: now, detail: t.Get("agents-place-now-detail"), do: in(agentsapi.Place{Copy: true})}}
		for _, name := range can.Names {
			rows = append(rows, row{label: name, do: in(agentsapi.Place{Copy: true, From: name})})
		}
		return c.among("agents-place-from", 1+slices.Index(can.Names, s.Place.From), rows)
	}
	at := 0
	if s.Place.Copy {
		at = 1
	}
	return c.among("agents-place", at, []row{
		{label: t.Get("agents-place-project", i18n.Str("project", c.projects.NameOf(s))), detail: t.Get("agents-place-project-detail"), do: in(agentsapi.Place{})},
		{label: t.Get("agents-place-copy"), detail: t.Get("agents-place-copy-detail"), do: from},
	})
}

// askGoal asks what the session is to reach.
func (c *Client) askGoal() tea.Cmd {
	t, id, was := locale.T(), c.session, ""
	if goal := c.seen.Session.Goal; goal != nil {
		was = goal.Text
	}
	c.chooser = &chooser{title: t.Get("agents-goal-ask"), says: []string{desk.GoalMeans()}, query: was, takes: func(text string) tea.Cmd {
		return call(c, func(ctx context.Context) (agentsapi.Accepted, error) {
			return c.cfg.Service.SetGoal(ctx, agentsapi.SetGoal{Session: id, Text: text})
		}, func(_ agentsapi.Accepted, err error) tea.Cmd {
			if err != nil {
				return c.failed("agents-goal-not-set", err)
			}
			return nil
		})
	}}
	return nil
}

func (c *Client) clearGoal() tea.Cmd {
	id := c.session
	return call(c, func(ctx context.Context) (agentsapi.None, error) { return c.cfg.Service.ClearGoal(ctx, id) }, func(_ agentsapi.None, err error) tea.Cmd {
		if err != nil {
			return c.failed("agents-goal-not-cleared", err)
		}
		return nil
	})
}

func (c *Client) fold() tea.Cmd {
	req := agentsapi.Compact{Session: c.session}
	return call(c, func(ctx context.Context) (agentsapi.None, error) { return c.cfg.Service.Compact(ctx, req) }, func(_ agentsapi.None, err error) tea.Cmd {
		if err != nil {
			return c.failed("agents-fold-failed", err)
		}
		return nil
	})
}

// make makes a change that back takes back, and says so.
func (c *Client) make(does, back func(context.Context) error, says string, then func() tea.Cmd) tea.Cmd {
	none := func(do func(context.Context) error) func(context.Context) (agentsapi.None, error) {
		return func(ctx context.Context) (agentsapi.None, error) { return agentsapi.None{}, do(ctx) }
	}
	return call(c, none(does), func(_ agentsapi.None, err error) tea.Cmd {
		if err != nil {
			return c.failed("agents-change-failed", err)
		}
		return tea.Batch(then(), c.say(says, func() tea.Cmd {
			return call(c, none(back), func(_ agentsapi.None, err error) tea.Cmd {
				if err != nil {
					return c.failed("agents-undo-failed", err)
				}
				return nil
			})
		}))
	})
}

func (c *Client) rename() tea.Cmd {
	s := c.seen.Session
	was := desk.Title(s)
	to := func(title string) func(context.Context) error {
		return func(ctx context.Context) error {
			_, err := c.cfg.Service.ChangeSession(ctx, agentsapi.ChangeSession{Session: s.ID, Title: &title})
			return err
		}
	}
	c.chooser = &chooser{title: locale.T().Get("agents-rename"), query: was, takes: func(title string) tea.Cmd {
		if title == was {
			return nil
		}
		return c.make(to(title), to(was), locale.T().Get("agents-renamed", i18n.Str("session", title)), func() tea.Cmd { return nil })
	}}
	return nil
}

func (c *Client) deleteSession() tea.Cmd {
	s, service := c.seen.Session, c.cfg.Service
	return c.make(func(ctx context.Context) error {
		_, err := service.DeleteSession(ctx, s.ID)
		return err
	}, func(ctx context.Context) error {
		_, err := service.RestoreSession(ctx, s.ID)
		return err
	}, locale.T().Get("agents-deleted", i18n.Str("session", desk.Title(s))), func() tea.Cmd {
		if c.session != s.ID {
			return nil
		}
		return c.begin(s.Workspace)
	})
}

// bringOver changes the files of the project as those of the copy were.
func (c *Client) bringOver() tea.Cmd {
	t, id, project := locale.T(), c.session, i18n.Str("project", c.projects.NameOf(c.seen.Session))
	return call(c, func(ctx context.Context) (agentsapi.BroughtOver, error) { return c.cfg.Service.BringOver(ctx, id) }, func(over agentsapi.BroughtOver, err error) tea.Cmd {
		switch {
		case err != nil:
			return c.failed(desk.WhyNotCopy("agents-copy-bring-failed", err), err)
		case len(over.Clashes) > 0:
			return c.confirm(t.Get("agents-copy-clashes"), append([]string{t.Get("agents-copy-clashes-means", project), ""}, firstNamed(over.Clashes)...), "agents-close")
		case len(over.Files) == 0:
			return c.say(t.Get("agents-copy-nothing", project), nil)
		}
		return c.say(t.Get("agents-copy-brought", i18n.Int("count", int64(len(over.Files))), project), func() tea.Cmd {
			return call(c, func(ctx context.Context) (agentsapi.None, error) { return c.cfg.Service.TakeBack(ctx, over.Undo) }, func(_ agentsapi.None, err error) tea.Cmd {
				if err != nil {
					return c.failed("agents-undo-failed", err)
				}
				return nil
			})
		})
	})
}

func firstNamed(names []string) []string {
	out := slices.Clone(names[:min(len(names), mostNamed)])
	if over := len(names) - len(out); over > 0 {
		out = append(out, locale.T().Get("agents-back-more", i18n.Int("count", int64(over))))
	}
	return out
}

// dropCopy deletes the copy of the session. What is only there is shown first.
func (c *Client) dropCopy() tea.Cmd {
	t, s := locale.T(), c.seen.Session
	drop := func(held agentsapi.Copy) tea.Cmd {
		return call(c, func(ctx context.Context) (agentsapi.Session, error) {
			return c.cfg.Service.DropCopy(ctx, agentsapi.DropCopy{Session: s.ID, Digest: held.Digest})
		}, func(_ agentsapi.Session, err error) tea.Cmd {
			switch {
			case errors.Is(err, agentsapi.ErrInvalid):
				return c.failed("agents-copy-stale", err)
			case err != nil:
				return c.failed(desk.WhyNotCopy("agents-copy-drop-failed", err), err)
			}
			return c.say(t.Get("agents-copy-dropped", i18n.Str("project", c.projects.NameOf(s))), nil)
		})
	}
	return call(c, func(ctx context.Context) (agentsapi.Copy, error) { return c.cfg.Service.LookAtCopy(ctx, s.ID) }, func(held agentsapi.Copy, err error) tea.Cmd {
		switch {
		case err != nil:
			return c.failed("agents-copy-look-failed", err)
		case !held.Holds():
			return drop(held)
		case c.session != s.ID:
			return nil
		}
		var says []string
		for _, only := range desk.OnlyInCopy(held) {
			says = append(append(append(says, only.Says), firstNamed(only.Names)...), "")
		}
		rows := []row{{label: t.Get("agents-copy-drop-do"), do: func() tea.Cmd { return drop(held) }}}
		if len(held.Files) > 0 && !held.Gone {
			rows = append(rows, row{label: t.Get("agents-copy-bring"), do: c.bringOver})
		}
		return c.confirm(t.Get("agents-copy-drop-ask"), append(says, t.Get("agents-copy-drop-means")), "agents-copy-keep", rows...)
	})
}
