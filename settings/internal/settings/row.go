package settings

import (
	"context"
	"fmt"
	"slices"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

// rowDescriptionLines caps the rows a row's description wraps to, past
// any description's length, so a description reads whole; the cap only
// lets its ellipsis give way to a word too long for a narrow row (a
// path) instead of widening the page.
const rowDescriptionLines = 8

// control is a row's editor: its widget, and refresh re-reading the
// value after the config changed.
type control interface {
	part
	refresh()
}

// settingRow is the window's one row: a title, a description wrapping
// as far as it runs, what sits on the title's line (a unit, a
// badge), a problem line, the actions and the control. It is lys-ui's
// Item, so its media and trailing actions are the Item's, and the
// controls of the rows of one card share the card's control column.
type settingRow struct {
	*widget.Item
	owned
	k *kit
	// problem says why the row did not do what it was last asked, nil
	// until it first has to.
	problem    *inlineState
	entries    []rowEntry
	menuGroups []func() []widget.MenuItem
}

// row is a row titled title, described by description ("" for none).
func (k *kit) row(title, description string) *settingRow {
	r := &settingRow{Item: widget.NewItem(k.face, title, description), k: k}
	r.menuGroups = []func() []widget.MenuItem{r.commandItems}
	r.SetSmall(true)
	r.SetLines(1, rowDescriptionLines)
	return r
}

// rowPart is a part that is a row: a settingRow or one built on it.
type rowPart interface {
	part
	asRow() *settingRow
}

func (r *settingRow) asRow() *settingRow { return r }

func (r *settingRow) widget() widget.Widget { return r }

// onRow is a part's hold on the row it is, embedded by the part.
type onRow struct{ onOwn[*settingRow] }

func (r *onRow) asRow() *settingRow { return r.root }

// keyRow is the row the message key titles, described by its
// description attribute.
func (k *kit) keyRow(key string) *settingRow { return k.row(locale.T().Get(key), description(key)) }

// withControl places ctl as the row's control where controlFit holds it.
func (r *settingRow) withControl(ctl widget.Widget) *settingRow {
	r.placeControl(ctl, controlFit(ctl))
	r.command(ctl)
	return r
}

// placeControl places ctl as the row's control at fit, the actions a
// control that has its own takes on the row's title line ahead of it,
// its unknown badge on the title line after the title, the detail a
// control that has one shows under the row's text, and the part below
// its line a control that has one sets off as a wide control. A control
// that can hand its lower part to a row (underRow) keeps the rest at its
// own width on the control edge, the part below the row's line.
func (r *settingRow) placeControl(ctl widget.Widget, fit widget.ItemControlFit) {
	r.placeActions(ctl)
	r.setControl(ctl, fit)
}

// placeActions puts the actions ctl has of its own on the row's title
// line, ahead of anything added after them.
func (r *settingRow) placeActions(ctl widget.Widget) {
	if a, ok := partAt[interface{ rowActions() []widget.Widget }](ctl); ok {
		r.withActions(a.rowActions()...)
	}
}

// setControl is placeControl but for the control's own actions.
func (r *settingRow) setControl(ctl widget.Widget, fit widget.ItemControlFit) {
	var under widget.Widget
	if u, ok := partAt[interface{ underRow() (widget.Widget, bool) }](ctl); ok {
		if w, split := u.underRow(); split {
			under, fit = w, widget.ItemControlNatural
		}
	}
	if u, ok := partAt[interface{ unknownToTitle(func(widget.Widget)) }](ctl); ok {
		u.unknownToTitle(r.AddTitleSuffix)
	}
	r.SetControl(ctl, fit)
	if d, ok := partAt[interface{ detail() widget.Widget }](ctl); ok {
		r.AddDetail(d.detail())
	}
	if b, ok := partAt[interface{ below() widget.Widget }](ctl); ok {
		r.AddBelow(b.below())
	}
	if under != nil {
		r.AddBelow(under)
	}
}

func (r *settingRow) AddAction(w widget.Widget) {
	r.Item.AddAction(w)
	r.command(w)
}

func (r *settingRow) AddTrailing(w widget.Widget) {
	r.Item.AddTrailing(w)
	r.command(w)
}

// withActions adds ws ahead of the control.
func (r *settingRow) withActions(ws ...widget.Widget) *settingRow {
	for _, w := range ws {
		r.AddAction(w)
	}
	return r
}

// withControls places the last of ws as the control and the rest
// ahead of it; no ws leaves the row without either.
func (r *settingRow) withControls(ws ...widget.Widget) *settingRow {
	if len(ws) == 0 {
		return r
	}
	return r.withActions(ws[:len(ws)-1]...).withControl(ws[len(ws)-1])
}

// withTrailing adds ws after the control, at the row's end.
func (r *settingRow) withTrailing(ws ...widget.Widget) *settingRow {
	for _, w := range ws {
		r.AddTrailing(w)
	}
	return r
}

// controlFit is where a row holds ctl: where a control that decides its
// own fit says, under its text when it stacks, at its own width on the
// control edge when it is a spin (its page's spins one width), in the
// card's control column when it is a field (a dropdown, an entry, or an
// editor that reads as one), and at its own width at the row's end
// otherwise.
func controlFit(ctl widget.Widget) widget.ItemControlFit {
	if c, ok := partAt[interface{ fit() widget.ItemControlFit }](ctl); ok {
		return c.fit()
	}
	if _, ok := partAt[interface{ stacked() }](ctl); ok {
		return widget.ItemControlWide
	}
	if _, ok := partAt[interface{ spin() }](ctl); ok {
		return widget.ItemControlNatural
	}
	if _, ok := partAt[interface{ columnField() }](ctl); ok {
		return widget.ItemControlColumn
	}
	if c, ok := ctl.(interface{ Role() widget.Role }); ok {
		if r := c.Role(); r == widget.RoleComboBox || r == widget.RoleEntry {
			return widget.ItemControlColumn
		}
	}
	return widget.ItemControlNatural
}

// rowProblem is why a row did not do what it was asked: summary says
// so in the app's words, err is the failure behind it. The zero
// rowProblem is none.
type rowProblem struct {
	summary string
	err     error
}

// notSaved is the problem of a write that failed with err, none for
// nil.
func notSaved(err error) rowProblem {
	if err == nil {
		return rowProblem{}
	}
	return rowProblem{summary: locale.T().Get("settings-row-not-saved"), err: err}
}

// notReset is the problem of a reset that failed with err.
func notReset(err error) rowProblem {
	return rowProblem{summary: locale.T().Get("settings-row-not-reset"), err: err}
}

// notRead is the problem of a stored value the row's control cannot show.
func notRead(err error) rowProblem {
	return rowProblem{summary: locale.T().Get("settings-row-unreadable"), err: err}
}

// problemLine is the row's problem line, made and placed under its text
// the first time it is asked for.
func (r *settingRow) problemLine() *inlineState {
	if r.problem == nil {
		r.problem = r.k.inlineState()
		r.AddDetail(r.problem.widget())
	}
	return r.problem
}

// showProblem shows p's summary on the problem line, its error behind
// the disclosure, or hides the line for none.
func (r *settingRow) showProblem(p rowProblem) {
	if p.err == nil && r.problem == nil {
		return
	}
	r.problemLine().Result(p.summary, p.err)
}

// showPending says the value is being checked before it is written.
func (r *settingRow) showPending(value any) {
	r.problemLine().Loading(locale.T().Get("settings-checking", i18n.Str("value", fmt.Sprint(value))))
}

// fieldRow is SettingRow, the row of a config field: its unit and
// source badge on the title's line, the reset button and the field's
// control.
type fieldRow struct {
	onRow
	k     *kit
	be    backend
	path  string
	ctl   control
	badge *widget.Badge
	reset resetButton
	// action is the row's RowBehavior::Action.
	action bool
	// reads is what the row read of the configs, nil for a row nested in
	// another, which refreshes it.
	reads reads
	// unread is why the control could not show the value held, until it is
	// read again.
	unread error
}

// newFieldRow is the row for spec with its field's control, whose refused
// writes the row reports under its label. A row with a vet writes a value,
// its reset's included, only once the vet passed it.
func newFieldRow(k *kit, be backend, spec rowSpec) *fieldRow {
	reports := &rowReports{}
	reporting := reportingBackend{be, reports}
	if spec.vet == nil {
		r := newSettingRow(k, be, spec, fieldControl(k, reporting, spec))
		reports.to(r)
		return r
	}
	v := &vetter{k: k, check: func(ctx context.Context, value any) rowProblem { return spec.vet(ctx, k, value) }}
	vetted := vettingBackend{reporting, v}
	v.row = newSettingRow(k, vetted, spec, fieldControl(k, vetted, spec))
	reports.to(v.row)
	return v.row
}

// cannotRead says the row's control does not show the value held.
func (r *fieldRow) cannotRead(err error) {
	r.unread = err
	r.root.showProblem(notRead(err))
}

// newSettingRow is the row for spec around ctl, its reset button ahead
// of the control, so showing it never moves the control. The control's
// own actions take the title line's end beside a control on a line of
// its own, after the reset, and stand ahead of the reset beside a
// control on the title's line, which the reset stands next to.
func newSettingRow(k *kit, be backend, spec rowSpec, ctl control) *fieldRow {
	r := &fieldRow{k: k, be: be, path: spec.path, ctl: ctl, action: spec.action}
	r.setRoot(k.keyRow(spec.labelKey()), r)
	if c, ok := ctl.(interface{ choiceItems() []widget.MenuItem }); ok {
		r.root.menuGroups = slices.Insert(r.root.menuGroups, 0, c.choiceItems)
	}
	r.root.menuGroups = append(r.root.menuGroups, r.copyItems)
	r.root.command(ctl.widget())
	r.badge = k.badge("")
	r.root.AddTitleSuffix(r.badge)
	if d, ok := ctl.(interface{ dirtyBadge() *widget.Badge }); ok {
		r.root.AddTitleSuffix(d.dirtyBadge())
	}
	r.reset = k.resetButton("settings-reset-setting", func() {
		if d, ok := ctl.(interface{ discardDraft() }); ok {
			d.discardDraft()
		}
		r.root.showProblem(rowProblem{})
		if err := be.reset(spec.path); err != nil {
			r.root.showProblem(notReset(err))
		}
	})
	fit := controlFit(ctl.widget())
	if spec.fullWidth {
		fit = widget.ItemControlWide
	}
	if fit != widget.ItemControlWide {
		r.root.placeActions(ctl.widget())
	}
	if h, ok := ctl.(interface{ holdReset(*widget.Button) }); ok {
		h.holdReset(r.reset.button)
		r.root.command(r.reset.button)
	} else {
		r.root.AddAction(r.reset.button)
	}
	if fit == widget.ItemControlWide {
		r.root.placeActions(ctl.widget())
	}
	r.root.setControl(ctl.widget(), fit)
	k.spinOf(ctl.widget())
	if m, ok := ctl.(interface{ describeModes(func(sizeMode)) }); ok {
		if key := spec.labelKey(); locale.T().HasAttr(key, pixelsDescription) {
			m.describeModes(func(mode sizeMode) {
				r.root.SetDescription(locale.T().Attr(key, mode.descriptionAttr()))
			})
		}
	}
	r.refreshSource()
	return r
}

// refresh re-reads the source and the control's value.
func (r *fieldRow) refresh() {
	r.refreshSource()
	if r.unread != nil {
		r.unread = nil
		r.root.showProblem(rowProblem{})
	}
	r.ctl.refresh()
}

// refreshSource shows the badge and arms the reset button
// (update_source_info): the button keeps its place, invisible and
// inert, while there is no runtime override.
func (r *fieldRow) refreshSource() {
	src := sourceInfo{}
	if !r.action {
		src = r.be.source(r.path)
	}
	src.showOn(r.badge)
	r.reset.show(src.reset)
	if h, ok := r.ctl.(interface{ showReset(on bool) }); ok {
		h.showReset(src.reset)
	}
}

// showOn has a badge say where the value comes from.
func (src sourceInfo) showOn(badge *widget.Badge) {
	badge.SetVisible(src.badge)
	badge.SetText(src.label)
	badge.SetTooltip(src.tooltip)
	badge.SetOneClass(badgeStatuses, src.class)
}

// pixelsDescription is the attribute describing a size shown in pixels,
// for a size whose description names its scale: the row reads it while
// the size is in pixels and the description while it is a scale.
const pixelsDescription = "description-pixels"

// description is the help a message's description attribute gives, ""
// for a message without one.
func description(key string) string {
	t := locale.T()
	if !t.HasAttr(key, "description") {
		return ""
	}
	return t.Attr(key, "description")
}
