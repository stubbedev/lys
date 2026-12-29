package client

import (
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// changedW is the width of the panel of what a session changed, in pixels at
// scale 1.
const changedW = 420

// changed is what the session did to files: the lines that came and went in the
// header, and the differences in a panel beside the conversation.
type changed struct {
	c           *Client
	button      *widget.Button
	plus, minus *widget.Label
	panel       *widget.Box
	list        *widget.Box
	close       *widget.Button
	files       []changedFile
	open        bool
}

func newChanged(c *Client) *changed {
	t, cfg := locale.T(), c.cfg
	d := &changed{c: c, plus: c.label(styling.Caption, "", "agents-added", css.Numeric), minus: c.label(styling.Caption, "", "agents-removed", css.Numeric)}
	inner := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceXS), 0)
	inner.AppendAligned(d.plus, false, widget.AlignCenter)
	inner.AppendAligned(d.minus, false, widget.AlignCenter)
	d.button = widget.NewButton(inner, 0, 0)
	d.button.AddClass("agents-changed", css.Ghost, css.Small)
	d.button.SetFocusOnClick(false)
	d.button.OnClick = func() { d.show(!d.open) }
	d.button.SetVisible(false)

	head := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceSM), 0)
	head.SetPadding(render.Insets{Left: cfg.Space(tokens.SpaceMD), Right: cfg.Space(tokens.SpaceSM), Top: cfg.Space(tokens.SpaceSM), Bottom: cfg.Space(tokens.SpaceSM)})
	head.AppendAligned(c.label(styling.Body, t.Get("agents-changes")), true, widget.AlignCenter)
	d.close = widget.NewButton(cfg.Icon(symbolic.X), 0, 0)
	d.close.AddClass(css.Ghost, css.Icon, css.Small)
	d.close.SetAccessibleName(t.Get("agents-close"))
	d.close.SetTooltip(t.Get("agents-close"))
	d.close.OnClick = func() { d.show(false) }
	head.AppendAligned(d.close, false, widget.AlignCenter)
	d.list = widget.NewBox(widget.Column, cfg.Space(tokens.SpaceLG), 0)
	side := cfg.Space(tokens.SpaceMD)
	d.list.SetPadding(render.Insets{Left: side, Right: side, Bottom: side})
	scroll := widget.NewScroll(d.list)
	scroll.VerticalOnly, scroll.FillX, scroll.FillY, scroll.ShowBars, scroll.Overlay = true, true, true, true, true
	d.panel = widget.NewBox(widget.Column, 0, 0)
	d.panel.AddClass("agents-changes")
	d.panel.SetAccessibleName(t.Get("agents-changes"))
	d.panel.SetSizeRequest(cfg.Px(changedW), 0)
	d.panel.Append(head, false)
	d.panel.Append(scroll, true)
	d.panel.SetVisible(false)
	return d
}

// become takes what the session changed as it stands in now, nil for none.
func (d *changed) become(now *agentsapi.View) {
	var files []changedFile
	if now != nil {
		files = changes(now.Messages)
	}
	was := edits(d.files)
	d.files = files
	added, removed := 0, 0
	for _, f := range files {
		added, removed = added+f.added, removed+f.removed
	}
	plus, minus := changedLines(added, removed)
	d.plus.SetText(plus)
	d.minus.SetText(minus)
	d.button.SetVisible(len(files) > 0)
	said := locale.T().Get("agents-changes") + ": " + plus + " " + minus
	d.button.SetAccessibleName(said)
	d.button.SetTooltip(said)
	if len(files) == 0 {
		d.show(false)
	} else if d.open && was != edits(files) {
		d.lay()
	}
}

func edits(files []changedFile) (n int) {
	for _, f := range files {
		n += len(f.edits)
	}
	return n
}

func (d *changed) show(on bool) {
	if on == d.open {
		return
	}
	d.open = on
	d.panel.SetVisible(on)
	d.button.SetClass("on", on)
	if on {
		d.lay()
	} else {
		d.list.Clear()
	}
}

func (d *changed) lay() {
	c := d.c
	d.list.Clear()
	for _, f := range d.files {
		file := widget.NewBox(widget.Column, c.cfg.Space(tokens.SpaceXS), 0)
		line := widget.NewBox(widget.Row, c.cfg.Space(tokens.SpaceSM), 0)
		name := c.label(styling.Caption, d.short(f.path))
		name.SetEllipsize(widget.EllipsizeStart)
		name.SetTooltip(f.path)
		plus, minus := changedLines(f.added, f.removed)
		line.AppendAligned(c.cfg.Icon(symbolic.FileText), false, widget.AlignCenter)
		line.AppendAligned(name, true, widget.AlignCenter)
		line.AppendAligned(c.label(styling.Caption, plus, "agents-added", css.Numeric), false, widget.AlignCenter)
		line.AppendAligned(c.label(styling.Caption, minus, "agents-removed", css.Numeric), false, widget.AlignCenter)
		file.Append(line, false)
		for _, one := range f.edits {
			file.Append(c.difference(one), false)
		}
		d.list.Append(file, false)
	}
}

// short is path as the project of the session knows it.
func (d *changed) short(path string) string {
	if s, ok := d.c.page.session(); ok {
		if in := d.c.projects.of(s.Workspace); in != nil {
			if short, ok := within(in.Root, path); ok && !strings.HasPrefix(short, "..") {
				return short
			}
		}
	}
	return xdg.CollapseHome(path, d.c.cfg.Home)
}
