package settings

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/network"
	"github.com/stubbedev/lys/desktop/service/network/vpntext"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

type vpnProfile struct {
	kind   string
	values map[string]string
}

type vpnEntry struct {
	key   string
	entry *widget.Entry
	field *widget.Field
}

type vpnPicker struct {
	key    string
	picker *widget.Dropdown
	values []string
}

type vpnForm struct {
	onBox
	row        *insetRow
	p          *networkPanel
	kinds      []network.VPNKind
	selected   int
	editing    string
	name       *widget.Entry
	nameField  *widget.Field
	kindField  *widget.Field
	kindSlot   *widget.Box
	importBtn  *widget.Button
	fields     *widget.Box
	entries    []vpnEntry
	pickers    []vpnPicker
	rawToggle  *modeToggle
	rawHint    *widget.Label
	raw        *widget.TextArea
	problem    *inlineState
	saveButton *widget.Button
}

func newVPNForm(p *networkPanel) *vpnForm {
	k := p.k
	f := &vpnForm{p: p}
	f.root = rootBox{gapBox(widget.Column), owned{f}}
	f.row = newInsetRow(f.widget())
	f.root.AddClass("vpn-form")
	f.row.root.SetVisible(false)
	f.name = k.entry()
	f.name.SetAccessibleName(shelllocale.T("dropdown-network-vpn-name"))
	f.name.OnActivate = func(string) { f.save() }
	f.name.OnChanged = func(string) { f.nameField.SetError("") }
	f.nameField = widget.NewField(k.face, shelllocale.T("dropdown-network-vpn-name"), f.name)
	f.root.Append(f.nameField, false)
	f.kindSlot = widget.NewBox(widget.Column, 0, 0)
	f.kindField = widget.NewField(k.face, shelllocale.T("dropdown-network-vpn-type"), f.kindSlot)
	f.root.Append(f.kindField, false)
	f.importBtn = k.secondaryButton(shelllocale.T("dropdown-network-vpn-import"), f.importFile)
	f.root.AppendAligned(f.importBtn, false, widget.AlignStart)
	f.fields = gapBox(widget.Column)
	f.root.Append(f.fields, false)
	f.rawToggle = k.modeToggle(shelllocale.T("dropdown-network-vpn-advanced-show"), shelllocale.T("dropdown-network-vpn-advanced-hide"), func(bool) { f.syncRaw() })
	f.root.AppendAligned(f.rawToggle.widget(), false, widget.AlignStart)
	f.rawHint = k.note("")
	f.root.Append(f.rawHint, false)
	f.raw = widget.NewTextArea(widget.TextFace{Font: k.mono, Px: k.textPx()}, 0)
	f.raw.SetVariants(k.monoVariants)
	f.raw.SetAccessibleName(shelllocale.T("dropdown-network-vpn-advanced-show"))
	f.raw.AddClass("vpn-raw")
	f.root.Append(f.raw, false)
	f.problem = k.inlineState()
	f.root.Append(f.problem.widget(), false)
	cancel := k.cancelButton(f.close)
	f.saveButton = k.primaryButton(shelllocale.T("dropdown-network-vpn-save"), f.save)
	actions := gapBox(widget.Row)
	actions.Append(cancel, false)
	actions.Append(f.saveButton, false)
	f.root.AppendAligned(actions, false, widget.AlignEnd)
	return f
}

func (f *vpnForm) open(uuid, name string, prof vpnProfile) {
	f.kinds = network.KindsWith(f.p.ctl.vpnKinds(), prof.kind)
	f.selected = max(0, slices.IndexFunc(f.kinds, func(k network.VPNKind) bool { return k.ID == prof.kind }))
	f.editing = uuid
	f.problem.Clear()
	f.name.SetText(name)
	f.nameField.SetError("")
	labels := make([]string, len(f.kinds))
	for i, k := range f.kinds {
		labels[i] = k.Label
	}
	picker := widget.NewDropdown(widget.TextFace{Font: f.p.k.face, Px: f.p.k.textPx()}, labels, f.selected)
	picker.SetAccessibleName(shelllocale.T("dropdown-network-vpn-type"))
	picker.OnSelect = f.kindSelected
	f.kindSlot.Clear()
	f.kindSlot.Append(picker, false)
	f.kindField.SetVisible(uuid == "")
	f.rebuild(prof.values)
	f.row.root.SetVisible(true)
}

func (f *vpnForm) kind() network.VPNKind {
	if f.selected < 0 || f.selected >= len(f.kinds) {
		return network.VPNKind{}
	}
	return f.kinds[f.selected]
}

func (f *vpnForm) kindSelected(i int) {
	if i < 0 || i >= len(f.kinds) || i == f.selected {
		return
	}
	f.selected = i
	f.problem.Clear()
	f.rebuild(nil)
}

func (f *vpnForm) rebuild(values map[string]string) {
	f.entries, f.pickers = nil, nil
	f.fields.Clear()
	kind := f.kind()
	f.importBtn.SetVisible(kind.ID == network.WireGuard)
	if !kind.IsTyped() {
		f.raw.SetText(network.RenderRawValues(values))
		f.rawToggle.set(true)
		return
	}
	extra := kind.Leftovers(values)
	f.raw.SetText(network.RenderRawValues(extra))
	f.rawToggle.set(len(extra) > 0)
	section := ""
	for _, field := range kind.Fields {
		if field.Section != "" && field.Section != section {
			f.fields.Append(f.sectionHeading(field.Section), false)
			section = field.Section
		}
		current, has := values[field.Key]
		if len(field.Choices) > 0 {
			f.fields.Append(widget.NewField(f.p.k.face, vpntext.FieldLabel(field), f.picker(field, current, has)), false)
			continue
		}
		f.fields.Append(f.entry(kind, field, current), false)
	}
}

// sectionHeading heads the fields of section: a heading at the text's
// colour, a gap's width further from what comes before than from the
// fields it heads, so it reads as theirs and not as a caption of the
// button above.
func (f *vpnForm) sectionHeading(section string) *widget.Label {
	l := f.p.k.label(vpntext.SectionHeading(section), "vpn-section", css.Heading)
	l.SetMargin(render.Insets{Top: widget.Current().Spacing})
	return l
}

func (f *vpnForm) picker(field network.VPNField, current string, has bool) *widget.Dropdown {
	labels := make([]string, len(field.Choices))
	values := make([]string, len(field.Choices))
	for i, c := range field.Choices {
		labels[i], values[i] = vpntext.ChoiceLabel(c), c.Value
	}
	selected := 0
	if i := slices.Index(values, current); has && i >= 0 {
		selected = i
	}
	d := widget.NewDropdown(widget.TextFace{Font: f.p.k.face, Px: f.p.k.textPx()}, labels, selected)
	d.SetAccessibleName(vpntext.FieldName(field))
	f.pickers = append(f.pickers, vpnPicker{key: field.Key, picker: d, values: values})
	return d
}

func (f *vpnForm) entry(kind network.VPNKind, field network.VPNField, current string) *widget.Field {
	k := f.p.k
	entry := k.entry()
	if field.Secret {
		entry.SetEcho(widget.EchoPassword)
	}
	entry.SetAccessibleName(vpntext.FieldName(field))
	entry.SetPlaceholder(field.Placeholder)
	entry.SetText(current)
	entry.OnActivate = func(string) { f.save() }
	control := widget.Widget(entry)
	var readout *widget.Label
	if kind.ID == network.WireGuard && field.Key == network.WireGuardPrivateKey {
		entry.SetLeadingIcon(symbolic.RefreshCw, k.textPx(), func() {
			entry.SetText(network.GenerateKeyPair().Private)
		})
		readout = wrapped(k.label(vpntext.PublicKey(current), "vpn-public-key", css.Caption, css.DimLabel, css.Monospace))
		box := widget.NewBox(widget.Column, widget.Current().Spacing/2, 0)
		box.Append(entry, false)
		box.Append(readout, false)
		control = box
	}
	row := widget.NewField(k.face, vpntext.FieldLabel(field), control)
	entry.OnChanged = func(text string) {
		row.SetError("")
		if readout != nil {
			readout.SetText(vpntext.PublicKey(text))
		}
	}
	f.entries = append(f.entries, vpnEntry{key: field.Key, entry: entry, field: row})
	return row
}

func (f *vpnForm) syncRaw() {
	f.rawToggle.root.SetVisible(f.kind().IsTyped())
	f.rawHint.SetText(vpntext.RawHint(f.kind()))
	f.rawHint.SetVisible(f.rawToggle.isOn())
	f.raw.SetVisible(f.rawToggle.isOn())
}

func (f *vpnForm) values() map[string]string {
	typed := make([]network.TypedValue, 0, len(f.entries)+len(f.pickers))
	for _, e := range f.entries {
		typed = append(typed, network.TypedValue{Key: e.key, Value: e.entry.Text()})
	}
	for _, p := range f.pickers {
		if i := p.picker.Selected(); i >= 0 && i < len(p.values) {
			typed = append(typed, network.TypedValue{Key: p.key, Value: p.values[i]})
		}
	}
	return network.MergeVPNValues(network.ParseRawValues(f.raw.Text()), typed)
}

func (f *vpnForm) markProblems(problems []network.VPNProblem) {
	for _, e := range f.entries {
		i := slices.IndexFunc(problems, func(p network.VPNProblem) bool { return p.Field.Key == e.key })
		if i < 0 {
			e.field.SetError("")
			continue
		}
		e.field.SetError(vpntext.Problem(problems[i]))
	}
}

func (f *vpnForm) save() {
	kind := f.kind()
	if kind.ID == "" {
		return
	}
	name := strings.TrimSpace(f.name.Text())
	values := f.values()
	problems := kind.Check(values)
	f.markProblems(problems)
	if name == "" {
		f.nameField.SetError(shelllocale.T("dropdown-network-vpn-name-required"))
	}
	if name == "" || len(problems) > 0 {
		return
	}
	f.problem.Clear()
	f.saveButton.SetEnabled(false)
	ctl, uuid := f.p.ctl, f.editing
	profile := vpnProfile{kind: kind.ID, values: values}
	async(f.p.k, func() error {
		return doWithin(networkCallWait, func(ctx context.Context) error {
			if uuid == "" {
				return ctl.addVPN(ctx, name, profile)
			}
			return ctl.updateVPN(ctx, uuid, name, profile)
		})
	}, func(err error) {
		f.saveButton.SetEnabled(true)
		f.problem.Result(locale.T().Get("settings-network-vpn-not-saved"), err)
		if err != nil {
			return
		}
		f.close()
		f.p.reload()
	})
}

func (f *vpnForm) importFile() {
	if f.p.k.pickers == nil {
		return
	}
	f.p.k.pickers.openFile(f.imported)
}

type wgQuickRead struct {
	values map[string]string
	err    error
}

// imported reads the wg-quick file at path off the loop into the form.
func (f *vpnForm) imported(path string) {
	async(f.p.k, func() wgQuickRead {
		values, err := network.ReadWgQuick(path)
		return wgQuickRead{values, err}
	}, f.fill)
}

func (f *vpnForm) fill(r wgQuickRead) {
	values, err := r.values, r.err
	switch {
	case errors.Is(err, network.ErrNotWgQuick):
		f.problem.Error(shelllocale.T("dropdown-network-vpn-import-failed"), nil, nil)
		return
	case err != nil:
		f.problem.Error(locale.T().Get("settings-network-vpn-import-unreadable"), err, nil)
		return
	}
	f.problem.Clear()
	if strings.TrimSpace(f.name.Text()) == "" {
		f.name.SetText(values["interface"])
	}
	f.rebuild(values)
}

func (f *vpnForm) close() {
	f.row.root.SetVisible(false)
	f.editing = ""
}

func (p *networkPanel) showVPNs() {
	p.vpnSec.SetVisible(true)
	p.vpn.SetVisible(len(p.state.vpns) > 0)
	p.vpns.SetItems(p.vpnRows.Of(p.state.vpns)...)
}

func (p *networkPanel) vpnRow(v vpnRow) widgets.KeptRow[vpnRow] {
	on := widget.NewSwitch(false)
	on.OnChanged = func(up bool) {
		p.run(func(ctx context.Context) error {
			if up {
				return p.ctl.activate(ctx, v.profile.Path)
			}
			return p.ctl.deactivate(ctx, v.profile.UUID)
		})
	}
	edit := p.k.linkButton(shelllocale.T("dropdown-network-vpn-edit"), func() { p.editVPN(v.profile) })
	remove := p.k.removeButton("settings-vpn-remove", func() {
		p.run(func(ctx context.Context) error { return p.ctl.remove(ctx, v.profile.Path) })
	})
	row := p.k.row("", "").withActions(edit, remove).withControl(on)
	return widgets.KeptRow[vpnRow]{Root: row, Show: func(now vpnRow) {
		v = now
		row.SetTitle(v.profile.ID)
		row.SetDescription(vpnDetail(v))
		on.SetAccessibleName(v.profile.ID)
		showOn(on, v.up && v.state != network.ActiveDeactivating)
	}}
}

func (p *networkPanel) editVPN(prof network.Profile) {
	ctl := p.ctl
	type read struct {
		prof vpnProfile
		err  error
	}
	async(p.k, func() read {
		got, err := callWithin(networkCallWait, func(ctx context.Context) (vpnProfile, error) { return ctl.readVPN(ctx, prof.Path) })
		return read{got, err}
	}, func(r read) {
		if p.closed {
			return
		}
		if r.err != nil {
			p.problem.Error(locale.T().Get("settings-network-vpn-unreadable", i18n.Str("name", prof.ID)), r.err, nil)
			return
		}
		p.fail(nil)
		p.vpnForm.open(prof.UUID, prof.ID, r.prof)
	})
}

func vpnDetail(v vpnRow) string {
	t := locale.T()
	kind := t.Get("settings-vpn-kind-vpn")
	if v.wireguard() {
		kind = t.Get("settings-vpn-kind-wireguard")
	}
	state := "settings-vpn-off"
	switch {
	case v.up && v.state == network.ActiveActivated:
		state = "settings-vpn-on"
	case v.up && v.state == network.ActiveActivating:
		state = "settings-vpn-connecting"
	case v.up && v.state == network.ActiveDeactivating:
		state = "settings-vpn-disconnecting"
	}
	return i18n.Detail(kind, t.Get(state))
}
