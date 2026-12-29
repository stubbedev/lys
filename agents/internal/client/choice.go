package client

import (
	"context"
	"slices"
	"strings"
	"unicode"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// choice is what a session works by: when it asks, the model that answers and
// how much that thinks.
type choice struct {
	w         *composer
	root      *widget.Box
	approvals *widget.Dropdown
	model     *widget.Dropdown
	effort    *widget.Dropdown
	// none tells that there is no model to choose.
	none *widget.Label

	models []agentsapi.Model
	// refs are the models of the rows, the zero one for the name of a provider,
	// and efforts those of the other rows.
	refs    []agentsapi.ModelRef
	efforts []agentsapi.Effort
	session agentsapi.Session
	// known is that the models were read, and telling that the dropdowns are
	// told what is chosen rather than tell it.
	known, telling bool
	// bareEffort and bareApprovals are that there is no room for their words.
	bareEffort, bareApprovals bool
}

func newChoice(w *composer) *choice {
	t, cfg := locale.T(), w.c.cfg
	h := &choice{w: w}
	flat := func(name string) *widget.Dropdown {
		d := widget.NewDropdownRows(cfg.Face(styling.Caption), nil, -1)
		d.SetAccessibleName(t.Get(name))
		d.SetTooltip(t.Get(name))
		d.AddClass("agents-choice")
		d.SetHugging(true)
		return d
	}
	h.approvals = flat("agents-approvals")
	h.approvals.SetRows(approvalRows(cfg.Metrics), 0)
	h.approvals.OnSelect = func(i int) {
		if !h.telling {
			h.approve(approvalChoices[i].of)
		}
	}
	h.model = flat("agents-model")
	h.model.OnSelect = func(i int) {
		if !h.telling {
			ref := h.refs[i]
			h.change(agentsapi.ChangeSession{Model: &ref})
		}
	}
	h.effort = flat("agents-effort")
	h.effort.OnSelect = func(i int) {
		if !h.telling {
			effort := h.efforts[i]
			h.change(agentsapi.ChangeSession{Effort: &effort})
		}
	}
	h.none = w.c.paragraph(styling.Caption, t.Get(noModelMessage), css.Caption, css.DimLabel)
	h.root = widget.NewBox(widget.Row, 0, 0)
	h.root.AppendAligned(h.model, false, widget.AlignCenter)
	h.root.AppendAligned(h.effort, false, widget.AlignCenter)
	h.root.AppendAligned(h.none, false, widget.AlignCenter)
	h.lay()
	return h
}

// read reads which models there are.
func (h *choice) read() {
	if h.w.session == "" {
		return
	}
	ask(h.w.c, func(ctx context.Context) ([]agentsapi.Model, error) {
		return h.w.c.cfg.Service.Models(ctx, agentsapi.None{})
	}, func(models []agentsapi.Model, err error) {
		if err != nil {
			h.w.c.cfg.Log.Printf("agents: %v", err)
			return
		}
		h.models, h.known = models, true
		h.lay()
	})
}

func (h *choice) show(s agentsapi.Session) {
	if h.session.ID != s.ID || h.session.Model != s.Model || h.session.Effort != s.Effort || h.session.Approvals != s.Approvals {
		h.session = s
		h.lay()
	}
}

func (h *choice) change(req agentsapi.ChangeSession) {
	req.Session = h.session.ID
	h.w.c.make(func(ctx context.Context) error {
		_, err := h.w.c.cfg.Service.ChangeSession(ctx, req)
		return err
	}, func() {}, func(err error) {
		h.lay()
		h.w.c.failed("agents-change-failed", err, func() { h.change(req) })
	})
}

// approve has the session ask when to says. That it is not to ask at all is
// asked back once in a project.
func (h *choice) approve(to agentsapi.Approvals) {
	in, do := h.session.Workspace, func() { h.change(agentsapi.ChangeSession{Approvals: &to}) }
	if to != agentsapi.ApproveAll || slices.Contains(h.w.c.remembered.Value().Warned, in) {
		do()
		return
	}
	h.lay()
	h.w.c.warn(in, h.approvals, do)
}

// warn says what it means that a session never asks, and does it once the user
// says so.
func (c *Client) warn(in agentsapi.WorkspaceID, at widget.Boundser, do func()) {
	of := c.projects.of(in)
	if of == nil {
		return
	}
	t := locale.T()
	card := c.card(t.Get("agents-never-ask"))
	card.Append(c.paragraph(styling.Body, t.Get("agents-never-ask-means", i18n.Str("project", c.projects.name(of)))), false)
	card.Append(c.paragraph(styling.Caption, t.Get("agents-never-ask-ends"), css.Caption, css.DimLabel), false)
	cancel := c.button(t.Get("agents-cancel"), func() { c.closeCard() }, css.Secondary)
	card.Append(c.buttons(c.button(t.Get("agents-approvals-all"), func() {
		c.closeCard()
		c.remembered.Change(func(r *Remembered) { r.Warned = append(c.stillThere(r.Warned), in) })
		do()
	}, css.DestructiveAction), cancel), false)
	c.popover(at, card, cancel)
}

// bare has one of the choices show without its words, or with them.
func (h *choice) bare(which *bool, on bool) {
	*which = on
	h.lay()
}

// lay shows the models by their providers, and the efforts that the one of the
// session takes.
func (h *choice) lay() {
	h.telling = true
	defer func() { h.telling = false }()
	h.approvals.SetSelected(max(0, slices.IndexFunc(approvalChoices, func(c approvalChoice) bool { return c.of == h.session.Approvals })))
	unasked := h.session.Approvals == agentsapi.ApproveAll
	h.approvals.SetClass("agents-unasked", unasked)
	h.approvals.SetFaceless(h.bareApprovals && !unasked)
	models := slices.Clone(h.models)
	at := slices.IndexFunc(models, func(m agentsapi.Model) bool { return m.Ref == h.session.Model })
	if at < 0 && h.session.Model != (agentsapi.ModelRef{}) {
		models = append(models, agentsapi.Model{Ref: h.session.Model})
		at = len(models) - 1
	}
	many := slices.ContainsFunc(models, func(m agentsapi.Model) bool { return m.Ref.Provider != models[0].Ref.Provider })
	var rows []widget.DropdownRow
	h.refs = nil
	add := func(row widget.DropdownRow, ref agentsapi.ModelRef) {
		rows, h.refs = append(rows, row), append(h.refs, ref)
	}
	for i, m := range models {
		if many && (i == 0 || models[i-1].Ref.Provider != m.Ref.Provider) {
			add(widget.DropdownRow{Label: m.Ref.Provider, Header: true}, agentsapi.ModelRef{})
		}
		add(widget.DropdownRow{Label: modelName(m.Ref.Model)}, m.Ref)
	}
	h.model.SetRows(rows, max(0, slices.Index(h.refs, h.session.Model)))
	h.model.SetVisible(len(models) > 0)
	h.none.SetVisible(h.known && len(models) == 0)

	t := locale.T()
	h.efforts = nil
	if at >= 0 && len(models[at].Efforts) > 0 {
		h.efforts = append([]agentsapi.Effort{agentsapi.EffortDefault}, models[at].Efforts...)
	}
	rows = make([]widget.DropdownRow, len(h.efforts))
	for i, e := range h.efforts {
		rows[i] = widget.DropdownRow{Label: t.Get(effortMessages[e]), Detail: t.Get(effortMessages[e] + "-detail")}
		if h.bareEffort {
			rows[i].Leading = widget.NewDropdownIcon("effort", func() widget.Widget { return h.w.c.cfg.Icon(symbolic.Lightbulb) })
		}
	}
	h.effort.SetFaceless(h.bareEffort)
	h.effort.SetRows(rows, max(0, slices.Index(h.efforts, h.session.Effort)))
	h.effort.SetVisible(len(rows) > 0)
}

type approvalChoice struct {
	of            agentsapi.Approvals
	message, icon string
}

// approvalChoices are when a session may ask, the most careful first.
var approvalChoices = []approvalChoice{
	{agentsapi.ApproveByRules, "agents-approvals-rules", symbolic.ShieldCheck},
	{agentsapi.ApproveEdits, "agents-approvals-edits", symbolic.Pencil},
	{agentsapi.ApproveAll, "agents-approvals-all", symbolic.Shield},
}

func approvalRows(m widgets.Metrics) []widget.DropdownRow {
	t := locale.T()
	rows := make([]widget.DropdownRow, len(approvalChoices))
	for i, c := range approvalChoices {
		rows[i] = widget.DropdownRow{
			Label: t.Get(c.message), Detail: t.Get(c.message + "-detail"),
			Leading: widget.NewDropdownIcon("approvals", func() widget.Widget { return m.Icon(c.icon) }),
		}
	}
	return rows
}

// claudeModels begins the names of the models that modelName writes out.
const claudeModels = "claude-"

// modelName is what a model is called: "Opus 5.6" for claude-opus-5-6, and any
// other by its own name.
func modelName(model string) string {
	rest, ok := strings.CutPrefix(model, claudeModels)
	if !ok {
		return model
	}
	var name strings.Builder
	number := false
	for part := range strings.SplitSeq(rest, "-") {
		digits := part != "" && strings.IndexFunc(part, func(r rune) bool { return !unicode.IsDigit(r) }) < 0
		switch {
		case digits && len(part) > 2:
			return name.String()
		case digits && number:
			name.WriteString(".")
		case name.Len() > 0:
			name.WriteString(" ")
		}
		number = digits
		name.WriteString(strings.ToUpper(part[:min(1, len(part))]) + part[min(1, len(part)):])
	}
	return name.String()
}

var effortMessages = map[agentsapi.Effort]string{
	agentsapi.EffortDefault: "agents-effort-default",
	agentsapi.EffortNone:    "agents-effort-none",
	agentsapi.EffortMinimal: "agents-effort-minimal",
	agentsapi.EffortLow:     "agents-effort-low",
	agentsapi.EffortMedium:  "agents-effort-medium",
	agentsapi.EffortHigh:    "agents-effort-high",
	agentsapi.EffortXHigh:   "agents-effort-xhigh",
	agentsapi.EffortMax:     "agents-effort-max",
}
