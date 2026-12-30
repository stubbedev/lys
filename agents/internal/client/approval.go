package client

import (
	"context"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/keymap"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/diff"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/lib/xkb"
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
	agentsapi.ExtentCopy:    "agents-always-peer",
}

// approvalCard asks whether a call may run: what it runs or changes, where, and
// all that each answer allows.
func (k *asks) approvalCard(now *agentsapi.View, a agentsapi.Approval) *card {
	c, t := k.c, locale.T()
	heading, body := k.askedAbout(now, a)
	box := k.cardBox(called{call: agentsapi.Call{Tool: a.Tool}}.deed().icon, heading, askedBy(a.By, a.Peer))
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
	out := &card{id: a.ID, root: box, yes: answers(agentsapi.AllowOnce), no: answers(agentsapi.Deny)}
	answer := func(icon, text string, do func(), look string, key ...keymap.Chord) {
		b, hint := c.answerButton(icon, text, do, look, key...)
		out.answers = append(out.answers, b)
		if hint != nil {
			out.hints = append(out.hints, hint)
		}
	}
	answer(symbolic.Check, t.Get("agents-once"), out.yes, css.SuggestedAction, keymap.Plain(xkb.KeyReturn))
	if a.Takes(agentsapi.AllowAlways) {
		answer(symbolic.ShieldCheck, t.Get(alwaysMessages[a.Extent]), answers(agentsapi.AllowAlways), css.Ghost)
		box.Append(k.whatAlwaysAllows(a), false)
	}
	answer(symbolic.X, t.Get("agents-deny"), out.no, css.Ghost, keymap.Plain(xkb.KeyEscape))
	box.Append(c.buttons(out.answers...), false)
	return out
}

// answerButton has an icon before its word, and after it the key that does the
// same, if there is one.
func (c *Client) answerButton(icon, text string, do func(), look string, key ...keymap.Chord) (b *widget.Button, hint *widget.Label) {
	line := widget.NewBox(widget.Row, c.cfg.Space(tokens.SpaceSM), 0)
	line.AppendAligned(c.cfg.Icon(icon), false, widget.AlignCenter)
	line.AppendAligned(c.label(styling.Body, text), false, widget.AlignCenter)
	if len(key) > 0 {
		hint = c.label(styling.Caption, key[0].Label(), css.Caption, "agents-hint")
		line.AppendAligned(hint, false, widget.AlignCenter)
	}
	b = widget.NewButton(line, 0, 0)
	b.AddClass("agents-answer", look)
	b.SetAccessibleName(text)
	b.OnClick = do
	return b, hint
}

// askedAbout is what a call would do: the command with its folder, the file
// with the difference, or else its words.
func (k *asks) askedAbout(now *agentsapi.View, a agentsapi.Approval) (heading string, body []widget.Widget) {
	c, t, d := k.c, locale.T(), a.Detail
	switch {
	case d.Command != "":
		folder := t.Get("agents-ask-folder", i18n.Str("folder", xdg.CollapseHome(d.Dir, c.cfg.Home)))
		return t.Get("agents-ask-run"), []widget.Widget{
			widget.NewBox(widget.Column, c.cfg.Space(tokens.SpaceXS), 0).
				Append(c.command(d.Command), false).
				Append(c.paragraph(styling.Caption, folder, css.Caption, css.DimLabel), false),
		}
	case d.Path != "":
		path := c.short(now.Session, d.Path)
		return t.Get("agents-ask-change", i18n.Str("path", path)), []widget.Widget{c.bounded(c.difference(path, d), askedH)}
	}
	return t.Get("agents-ask-do"), []widget.Widget{k.c.exact(a.Action)}
}

// command is a command of a shell in its colors.
func (c *Client) command(text string) widget.Widget {
	area := c.exactly(text, locale.T().Get("agents-exact"))
	hl, ok := highlight.Lookup("sh")
	if !ok {
		panic("agents: commands of a shell have no colors")
	}
	return c.bounded(widgets.NewColored(area, func(s widget.TextScheme) { area.SetHighlighter(hl, s) }), askedH)
}

// difference is what the edits did to a file that goes by name.
func (c *Client) difference(name string, edits ...agentsapi.Detail) widget.Widget {
	t := locale.T()
	var pieces [][]diff.Piece
	var patch strings.Builder
	added, removed := 0, 0
	for _, d := range edits {
		one, err := diff.ReadUnified(d.Diff)
		if err != nil {
			return c.exact(d.Diff)
		}
		added, removed = added+d.Added, removed+d.Removed
		if len(one) > 0 {
			pieces = append(pieces, one)
			patch.WriteString(d.Diff)
		}
	}
	if len(pieces) == 0 {
		message := "agents-diff-none"
		if added > 0 || removed > 0 {
			message = "agents-diff-large"
		}
		return c.paragraph(styling.Body, t.Get(message, i18n.Int("added", int64(added)), i18n.Int("removed", int64(removed))))
	}
	hl, _ := highlight.Detect(edits[0].Path, "")
	shown := widget.NewPatch(c.cfg.Face(styling.Body), widget.NewPatchText(hl, pieces...), widget.PatchConfig{
		Name: name, Path: edits[0].Path, Words: widgets.DiffWords(), End: []widget.Widget{c.copyButton(patch.String())},
	})
	shown.AddClass("agents-patch", widgets.CodeLineClass)
	return widgets.NewColored(shown, shown.SetScheme)
}

// copyButton copies text.
func (c *Client) copyButton(text string) *widget.Button {
	name := locale.T().Get("agents-copy")
	b := widget.NewButton(c.cfg.Icon(symbolic.Copy), 0, 0)
	b.AddClass(css.Ghost, css.Icon, css.Small)
	b.SetAccessibleName(name)
	b.SetTooltip(name)
	b.SetFocusOnClick(false)
	b.OnClick = func() { c.copyText(text) }
	return b
}

// shownGrants is how many lines of what is always allowed show at once; more
// are folded away until they are asked for.
const shownGrants = 2

// whatAlwaysAllows says all that is allowed from now on, before it is chosen.
func (k *asks) whatAlwaysAllows(a agentsapi.Approval) widget.Widget {
	c, t := k.c, locale.T()
	button := i18n.Str("button", t.Get(alwaysMessages[a.Extent]))
	lines := widget.NewBox(widget.Column, c.cfg.Space(tokens.Space2XS), 0)
	for _, g := range a.Always {
		lines.Append(c.paragraph(styling.Caption, g.Says, css.Caption), false)
	}
	lines.Append(c.paragraph(styling.Caption, a.Covers, css.Caption, css.DimLabel), false)
	box := widget.NewBox(widget.Column, c.cfg.Space(tokens.Space2XS), 0)
	if len(a.Always)+1 <= shownGrants {
		box.Append(c.paragraph(styling.Caption, t.Get("agents-always-allows", button), css.Caption, css.DimLabel), false)
		return box.Append(lines, false)
	}
	face := c.cfg.Face(styling.Caption)
	fold := widget.NewFoldButton(c.label(styling.Caption, t.Get("agents-always-what", button), css.Caption, css.DimLabel), c.cfg.Space(tokens.SpaceXS), face.Px, true)
	fold.Button.AddClass("agents-unfold", css.Ghost)
	lines.SetVisible(false)
	fold.Button.OnClick = func() {
		lines.SetVisible(!lines.Visible())
		fold.SetFolded(!lines.Visible())
	}
	box.AppendAligned(fold.Button, false, widget.AlignStart)
	return box.Append(lines, false)
}
