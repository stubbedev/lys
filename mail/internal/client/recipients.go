package client

import (
	"context"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/mail/internal/client/locale"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailto"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	recipientSuggestions = 8
	// recipientSeparators end an address as it is typed.
	recipientSeparators = ",;"
	// recipientInputChars is the typing room left beside the chips.
	recipientInputChars = 16
)

// recipientField is one list of recipients: an address chosen or typed
// to its end is a chip, the address being typed is the input, and the
// store's addresses matching it are suggested below the field.
type recipientField struct {
	cfg     Config
	owner   runner
	changed func()
	// name is the field's label, as an error names it.
	name   string
	root   *widget.FlowBox
	input  *recipientInput
	chosen []mailapi.Address
	// asked is the term last looked up; found what the store had for it.
	asked     string
	found     []mailapi.Address
	list      *widget.ListBox
	dismiss   func()
	ateEscape bool
	// splitting guards the input against its own edit.
	splitting bool
}

// recipientInput is the field's input: it moves through the suggestions
// and edits the chips before the caret.
type recipientInput struct {
	*widget.Entry
	field *recipientField
}

func (in *recipientInput) KeyAction(a widget.KeyAction, mods widget.Mods) {
	if !in.field.keyAction(a, mods) {
		in.Entry.KeyAction(a, mods)
	}
}

func newRecipientField(cfg Config, owner runner, name string, seed []mailapi.Address, changed func()) *recipientField {
	f := &recipientField{cfg: cfg, owner: owner, changed: changed, name: name}
	f.root = widget.NewWrapBox(f.cfg.space(tokens.SpaceXS), f.cfg.space(tokens.SpaceXS), widget.JustifyStart)
	f.root.SetSelectionMode(widget.SelectionNone)
	f.root.AddClass("mail-recipients")
	f.input = &recipientInput{Entry: widget.NewEntry(cfg.face(styling.Body), 0), field: f}
	f.input.SetAccessibleName(name)
	f.input.SetWidthChars(recipientInputChars, 0)
	f.input.AddClass("mail-recipient-input")
	f.input.OnChanged = f.typed
	f.input.SetOnFocusChanged(func(focused bool) {
		if !focused {
			f.close()
			f.settle()
		}
	})
	f.root.Append(f.input)
	for _, a := range seed {
		f.add(a)
	}
	return f
}

// addresses are the field's recipients, the one being typed last.
func (f *recipientField) addresses() ([]mailapi.Address, error) {
	typed, err := mailto.Addresses(f.input.Text())
	if err != nil {
		return nil, err
	}
	return append(slices.Clone(f.chosen), typed...), nil
}

// text is the field as one address list reads.
func (f *recipientField) text() string {
	parts := make([]string, 0, len(f.chosen)+1)
	if len(f.chosen) > 0 {
		parts = append(parts, mailto.Format(f.chosen))
	}
	if typed := strings.TrimSpace(f.input.Text()); typed != "" {
		parts = append(parts, typed)
	}
	return strings.Join(parts, ", ")
}

func (f *recipientField) add(a mailapi.Address) {
	label := a.Name
	if label == "" {
		label = a.Addr
	}
	chip := widget.NewChip(f.cfg.Font, label)
	chip.AddClass("mail-recipient")
	chip.SetTooltip(mailto.Format([]mailapi.Address{a}))
	removeLabel := func(text string) string { return locale.T().Get("mail-compose-remove", i18n.Str("name", text)) }
	var item *widget.ContextMenu
	removing := widget.NewAction("mail-compose-remove", func() { f.remove(item) })
	chip.SetDismiss(removeLabel, removing.Activate)
	item = widget.NewContextMenu(f.cfg.Font, chip, f.cfg.copyAddressItem(a), widget.ActionItem(removeLabel(label), removing))
	f.root.Insert(len(f.chosen), item)
	f.chosen = append(f.chosen, a)
}

func (f *recipientField) remove(item widget.Widget) {
	for i := range f.chosen {
		if f.root.ChildAt(i).Child() == item {
			f.drop(i)
			return
		}
	}
}

func (f *recipientField) drop(i int) {
	f.root.RemoveAt(i)
	f.chosen = slices.Delete(f.chosen, i, i+1)
	f.changed()
}

// typed follows the input: addresses typed to a separator become chips,
// and the one being typed is looked up.
func (f *recipientField) typed(text string) {
	if f.splitting {
		return
	}
	f.changed()
	if at := strings.LastIndexAny(text, recipientSeparators); at >= 0 {
		if done, err := mailto.Addresses(strings.Map(separatorComma, text[:at])); err == nil {
			f.take(done, text[at+1:])
			text = f.input.Text()
		}
	}
	f.suggest(strings.TrimSpace(text))
}

func separatorComma(r rune) rune {
	if strings.ContainsRune(recipientSeparators, r) {
		return ','
	}
	return r
}

// take makes chips of done and leaves rest in the input.
func (f *recipientField) take(done []mailapi.Address, rest string) {
	for _, a := range done {
		f.add(a)
	}
	f.splitting = true
	f.input.SetText(strings.TrimLeft(rest, " "))
	f.splitting = false
}

// settle makes a chip of the address typed, once it reads as one.
func (f *recipientField) settle() bool {
	typed := strings.TrimSpace(f.input.Text())
	if typed == "" {
		return false
	}
	done, err := mailto.Addresses(typed)
	if err != nil {
		return false
	}
	f.take(done, "")
	return true
}

func (f *recipientField) keyAction(a widget.KeyAction, mods widget.Mods) bool {
	if mods&(widget.ModCtrl|widget.ModAlt|widget.ModShift) != 0 {
		return false
	}
	if f.list != nil {
		switch a {
		case widget.KeyUp:
			f.list.Select(max(0, f.list.Selected()-1))
			return true
		case widget.KeyDown:
			f.list.Select(min(f.list.Len()-1, f.list.Selected()+1))
			return true
		case widget.KeyEnter:
			f.pick(f.list.Selected())
			return true
		case widget.KeyDismiss:
			f.close()
			f.ateEscape = true
			return true
		}
	}
	switch a {
	case widget.KeyEnter:
		return f.settle()
	case widget.KeyBackspace:
		if f.input.Text() == "" && len(f.chosen) > 0 {
			f.drop(len(f.chosen) - 1)
			return true
		}
	}
	return false
}

// tookEscape reports, once, an Esc that closed the suggestions.
func (f *recipientField) tookEscape() bool {
	took := f.ateEscape
	f.ateEscape = false
	return took
}

func (f *recipientField) suggest(term string) {
	if term == "" {
		f.asked = ""
		f.close()
		return
	}
	if term == f.asked {
		return
	}
	f.asked = term
	off(f.owner, func(ctx context.Context) ([]mailapi.Address, error) {
		return f.cfg.Mail.Addresses(ctx, term, recipientSuggestions)
	}, func(found []mailapi.Address, err error) {
		if err != nil {
			f.cfg.Log.Printf("mail: suggest recipients for %q: %v", term, err)
			return
		}
		if term != f.asked {
			return
		}
		f.found = slices.DeleteFunc(found, func(a mailapi.Address) bool {
			return slices.ContainsFunc(f.chosen, func(c mailapi.Address) bool { return strings.EqualFold(c.Addr, a.Addr) })
		})
		f.show()
	})
}

// show lists what was found under the field.
func (f *recipientField) show() {
	if len(f.found) == 0 {
		f.close()
		return
	}
	if f.list == nil {
		f.list = widget.NewListBox()
		f.list.RemoveClass(css.BoxedList)
		f.list.AddClass("mail-recipient-suggestions")
		f.list.SetAccessibleName(locale.T().Get("mail-compose-suggestions", i18n.Str("field", f.name)))
		f.list.OnActivate = f.pick
		list := f.list
		dismiss, err := f.cfg.Host.Popover(f.root, list, func() {
			if f.list == list {
				f.list, f.dismiss = nil, nil
			}
		})
		if err != nil {
			f.list = nil
			f.cfg.Log.Printf("mail: suggest recipients: %v", err)
			return
		}
		f.dismiss = dismiss
	}
	for f.list.Len() > 0 {
		f.list.RemoveAt(0)
	}
	for _, a := range f.found {
		f.list.Append(f.suggestion(a))
	}
	f.list.Select(0)
}

// suggestion is one address found: its name over its address, or the
// address alone.
func (f *recipientField) suggestion(a mailapi.Address) widget.Widget {
	row := widget.NewBox(widget.Column, 0, f.cfg.space(tokens.SpaceXS))
	row.AddClass("mail-recipient-suggestion")
	if a.Name != "" {
		name := widget.NewLabel(f.cfg.face(styling.Body), a.Name, 0)
		name.AddClass(css.Heading)
		row.Append(name, false)
	}
	addr := widget.NewLabel(f.cfg.face(styling.Caption), a.Addr, 0)
	if a.Name != "" {
		addr.AddClass(css.DimLabel)
	}
	row.Append(addr, false)
	return row
}

func (f *recipientField) pick(i int) {
	if i < 0 || i >= len(f.found) {
		return
	}
	f.take([]mailapi.Address{f.found[i]}, "")
	f.asked = ""
	f.close()
	f.changed()
}

func (f *recipientField) close() {
	if dismiss := f.dismiss; dismiss != nil {
		f.list, f.dismiss = nil, nil
		dismiss()
	}
}
