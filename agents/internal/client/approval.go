package client

import (
	"context"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/diff"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/ui/highlight"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// alwaysMessages name the button that allows something from now on, by for whom
// it does.
var alwaysMessages = map[agentsapi.Extent]string{
	agentsapi.ExtentProject: "agents-always-project",
	agentsapi.ExtentAgent:   "agents-always-agent",
	agentsapi.ExtentPeer:    "agents-always-peer",
}

// approvalCard asks whether a call may run: what it runs or changes, where, and
// all that each answer allows.
func (k *asks) approvalCard(now *agentsapi.View, a agentsapi.Approval) *card {
	c, t := k.c, locale.T()
	heading, body := k.askedAbout(now, a)
	box := k.cardBox(heading, askedBy(a.By, a.Peer))
	for _, w := range body {
		box.Append(w, false)
	}
	if a.Detail.Note != "" {
		box.Append(c.paragraph(styling.Body, a.Detail.Note), false)
	}
	answers := func(d agentsapi.Decision) func() {
		req := agentsapi.AnswerApproval{Session: now.Session.ID, Ask: a.ID, Decision: d}
		return func() {
			k.answer(func(ctx context.Context) (agentsapi.None, error) { return c.cfg.Service.AnswerApproval(ctx, req) })
		}
	}
	once := c.button(t.Get("agents-once"), answers(agentsapi.AllowOnce), css.SuggestedAction)
	deny := c.button(t.Get("agents-deny"), answers(agentsapi.Deny), css.Secondary)
	all := []control{once}
	if a.Takes(agentsapi.AllowAlways) {
		always := c.button(t.Get(alwaysMessages[a.Extent]), answers(agentsapi.AllowAlways), css.Secondary)
		all = append(all, always)
		box.Append(k.whatAlwaysAllows(a), false)
	}
	all = append(all, deny)
	box.Append(k.buttons(all...), false)
	return &card{id: a.ID, root: box, answers: all, first: deny}
}

// askedAbout is what a call would do: the command with its folder, the file
// with the difference, or else its words.
func (k *asks) askedAbout(now *agentsapi.View, a agentsapi.Approval) (heading string, body []widget.Widget) {
	c, t, d := k.c, locale.T(), a.Detail
	switch {
	case d.Command != "":
		return t.Get("agents-ask-run"), []widget.Widget{
			k.exact(d.Command),
			c.paragraph(styling.Body, t.Get("agents-ask-folder", i18n.Str("folder", xdg.CollapseHome(d.Dir, c.cfg.Home)))),
		}
	case d.Path != "":
		path := d.Path
		if in := c.projects.of(now.Session.Workspace); in != nil {
			if short, ok := within(in.Root, path); ok {
				path = short
			}
		}
		return t.Get("agents-ask-change", i18n.Str("path", xdg.CollapseHome(path, c.cfg.Home))), []widget.Widget{k.difference(d)}
	}
	return t.Get("agents-ask-do"), []widget.Widget{k.exact(a.Action)}
}

// exact shows text letter by letter, to be selected and scrolled but not
// changed.
func (k *asks) exact(text string) widget.Widget {
	area := widget.NewTextArea(k.c.cfg.Face(styling.Body), 0)
	area.AddClass("agents-exact", widgets.CodeLineClass)
	area.SetText(text)
	area.SetReadOnly(true)
	area.SetAccessibleName(locale.T().Get("agents-exact"))
	return k.bounded(area)
}

func (k *asks) bounded(w widget.Widget) *widget.Scroll {
	scroll := widget.NewScroll(w)
	scroll.VerticalOnly, scroll.FillX, scroll.ShowBars = true, true, true
	scroll.SetMaxContentHeight(k.c.cfg.Px(askedH))
	return scroll
}

func (k *asks) difference(d agentsapi.Detail) widget.Widget {
	c, t := k.c, locale.T()
	pieces, err := diff.ReadUnified(d.Diff)
	if err != nil {
		return k.exact(d.Diff)
	}
	if len(pieces) == 0 {
		message := "agents-diff-none"
		if d.Added > 0 || d.Removed > 0 {
			message = "agents-diff-large"
		}
		return c.paragraph(styling.Body, t.Get(message, i18n.Int("added", int64(d.Added)), i18n.Int("removed", int64(d.Removed))))
	}
	hl, _ := highlight.Detect(d.Path, "")
	box := widget.NewBox(widget.Column, c.cfg.Space(tokens.SpaceSM), 0)
	for _, piece := range pieces {
		text := widget.NewDiffPiece(piece, hl)
		box.Append(widget.NewDiffView(c.cfg.Face(styling.Body), text, widget.DiffConfig{
			Context: len(text.Diff().Old) + len(text.Diff().New), Words: widgets.DiffWords(),
		}), false)
	}
	return k.bounded(box)
}

// whatAlwaysAllows says all that is allowed from now on, before it is chosen.
func (k *asks) whatAlwaysAllows(a agentsapi.Approval) widget.Widget {
	c := k.c
	box := widget.NewBox(widget.Column, c.cfg.Space(tokens.SpaceXS), 0)
	box.AddClass("agents-always")
	box.Append(c.paragraph(styling.Caption, locale.T().Get("agents-always-allows", i18n.Str("button", locale.T().Get(alwaysMessages[a.Extent]))), css.Caption, css.DimLabel), false)
	for _, g := range a.Always {
		box.Append(c.paragraph(styling.Body, g.Says), false)
	}
	box.Append(c.paragraph(styling.Caption, a.Covers, css.Caption, css.DimLabel), false)
	return box
}
