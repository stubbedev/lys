package client

import (
	"context"
	"slices"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// choice is the model that answers and how much it thinks.
type choice struct {
	w      *composer
	root   *widget.Box
	model  *widget.Dropdown
	effort *widget.Dropdown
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
}

func newChoice(w *composer) *choice {
	t, cfg := locale.T(), w.c.cfg
	h := &choice{w: w}
	h.model = widget.NewDropdownRows(cfg.Face(styling.Caption), nil, -1)
	h.model.SetAccessibleName(t.Get("agents-model"))
	h.model.SetTooltip(t.Get("agents-model"))
	h.model.AddClass(css.Flat)
	h.model.OnSelect = func(i int) {
		if !h.telling {
			ref := h.refs[i]
			h.change(agentsapi.ChangeSession{Model: &ref})
		}
	}
	h.effort = widget.NewDropdownRows(cfg.Face(styling.Caption), nil, -1)
	h.effort.SetAccessibleName(t.Get("agents-effort"))
	h.effort.SetTooltip(t.Get("agents-effort"))
	h.effort.AddClass(css.Flat)
	h.effort.OnSelect = func(i int) {
		if !h.telling {
			effort := h.efforts[i]
			h.change(agentsapi.ChangeSession{Effort: &effort})
		}
	}
	h.none = w.c.paragraph(styling.Caption, t.Get(noModelMessage), css.Caption, css.DimLabel)
	h.root = widget.NewBox(widget.Row, cfg.Space(tokens.SpaceXS), 0)
	h.root.AppendAligned(h.model, false, widget.AlignCenter)
	h.root.AppendAligned(h.effort, false, widget.AlignCenter)
	h.root.AppendAligned(h.none, true, widget.AlignCenter)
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
	if h.session.ID != s.ID || h.session.Model != s.Model || h.session.Effort != s.Effort {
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

// lay shows the models by their providers, and the efforts that the one of the
// session takes.
func (h *choice) lay() {
	h.telling = true
	defer func() { h.telling = false }()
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
		add(widget.DropdownRow{Label: m.Ref.Model}, m.Ref)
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
		label := t.Get(effortMessages[e])
		rows[i] = widget.DropdownRow{Label: label, Detail: t.Get(effortMessages[e] + "-detail"), Face: t.Get("agents-effort-is", i18n.Str("effort", label))}
	}
	h.effort.SetRows(rows, max(0, slices.Index(h.efforts, h.session.Effort)))
	h.effort.SetVisible(len(rows) > 0)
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
