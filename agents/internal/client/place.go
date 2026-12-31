package client

import (
	"context"
	"slices"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/ui/widget"
)

// place chooses where a new session works: on the files of the project, or in
// a copy of it that begins with a branch. It shows where copies can be made.
type place struct {
	c    *Client
	root *widget.Box
	in   *widget.Dropdown
	from *widget.Dropdown
	of   agentsapi.WorkspaceID
	can  agentsapi.Branches
	name string
	at   agentsapi.Session
	// project, copy and branch are the icons of the rows.
	project, copy, branch widget.DropdownIcon
	// begins are the branches that from has.
	begins []string
}

func newPlace(c *Client) *place {
	icon := func(name string) widget.DropdownIcon {
		return widget.NewDropdownIcon("place", func() widget.Widget { return c.cfg.Icon(name) })
	}
	p := &place{
		c: c, root: widget.NewBox(widget.Row, c.cfg.Space(tokens.SpaceXS), 0),
		project: icon(symbolic.FolderOpen), copy: icon(symbolic.Copy), branch: icon(symbolic.GitBranch),
	}
	p.in, p.from = c.choices("agents-place"), c.choices("agents-place-from")
	p.in.OnSelect = func(i int) { p.choose(agentsapi.Place{Copy: i > 0}) }
	p.from.OnSelect = func(i int) { p.choose(agentsapi.Place{Copy: true, From: p.begins[i]}) }
	p.root.AppendAligned(p.in, false, widget.AlignCenter)
	p.root.AppendAligned(p.from, false, widget.AlignCenter)
	p.root.SetVisible(false)
	return p
}

// refresh is for the session s of the project called name. The branches are read
// as another session is shown.
func (p *place) refresh(s agentsapi.Session, name string) {
	was, reads := p.at, p.at.ID != s.ID
	if p.of != s.Workspace {
		p.of, p.can = s.Workspace, agentsapi.Branches{}
	}
	p.at = s
	if reads {
		p.read()
	}
	if reads || was.Place != s.Place || p.name != name {
		p.name = name
		p.lay()
	}
}

func (p *place) read() {
	of := p.of
	ask(p.c, func(ctx context.Context) (agentsapi.Branches, error) { return p.c.cfg.Service.Branches(ctx, of) }, func(b agentsapi.Branches, err error) {
		if err != nil {
			p.c.cfg.Log.Printf("agents: %v", err)
			return
		}
		if of == p.of {
			p.can = b
			p.lay()
		}
	})
}

func (p *place) choose(to agentsapi.Place) {
	req := agentsapi.ChangeSession{Session: p.at.ID, Place: &to}
	p.c.make(func(ctx context.Context) error {
		_, err := p.c.cfg.Service.ChangeSession(ctx, req)
		return err
	}, func() {}, func(err error) {
		p.lay()
		p.c.failed("agents-change-failed", err, func() { p.choose(to) })
	})
}

func (p *place) lay() {
	t := locale.T()
	p.root.SetVisible(p.can.Copies)
	at := 0
	if p.at.Place.Copy {
		at = 1
	}
	p.in.SetRows([]widget.DropdownRow{
		{Label: t.Get("agents-place-project", i18n.Str("project", p.name)), Detail: t.Get("agents-place-project-detail"), Leading: p.project},
		{Label: t.Get("agents-place-copy"), Detail: t.Get("agents-place-copy-detail"), Leading: p.copy},
	}, at)
	now := t.Get("agents-place-now")
	if p.can.Current != "" {
		now = t.Get("agents-place-now-on", i18n.Str("branch", p.can.Current))
	}
	p.begins = append([]string{""}, p.can.Names...)
	rows := []widget.DropdownRow{{Label: now, Detail: t.Get("agents-place-now-detail"), Leading: p.branch}}
	if from := p.at.Place.From; !slices.Contains(p.begins, from) {
		p.begins = append(p.begins, from)
	}
	for _, name := range p.begins[1:] {
		rows = append(rows, widget.DropdownRow{Label: name, Leading: p.branch})
	}
	p.from.SetRows(rows, slices.Index(p.begins, p.at.Place.From))
	p.from.SetVisible(p.at.Place.Copy)
}
