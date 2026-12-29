// Package recipients is a field of people by their addresses: To and Cc of a
// message, and the guests of an event.
package recipients

import (
	"context"
	"log"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/shell/offloop"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailto"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	// suggested is how many addresses are suggested at once.
	suggested = 8
	// separators end an address as it is typed.
	separators = ",;"
	// inputChars is the typing room left beside the chips.
	inputChars = 16
)

// Words are what the field says.
type Words struct {
	// Name is the field's label, Suggestions what the list below it goes by.
	Name, Suggestions string
	// Remove is what takes who off the field.
	Remove func(who string) string
}

// Config is what a Field is made of.
type Config struct {
	widgets.Metrics
	Words Words
	// Life is for how long the field asks, and Loop where it hears.
	Life context.Context
	Loop offloop.Loop
	Log  *log.Logger
	// Find looks a term up among the addresses there are.
	Find func(ctx context.Context, term string, limit uint32) ([]mailapi.Address, error)
	// Popover opens the suggestions below the field.
	Popover func(anchor widget.Boundser, content widget.Widget, closed func()) (dismiss func(), err error)
	// Menu is what the menu of an address has before its removal.
	Menu func(mailapi.Address) []widget.MenuItem
	// Label is what an address chosen shows as.
	Label func(mailapi.Address) string
	// Changed hears that another was chosen, taken off or typed.
	Changed func()
	// Picked hears, unless it is nil, that the chips are others.
	Picked func()
}

// Field is a list of addresses: one chosen or typed to its end is a chip, the
// one being typed is the input, and the addresses there are that match it are
// suggested below the field.
type Field struct {
	Root  *widget.FlowBox
	Input *Input

	cfg    Config
	chosen []mailapi.Address
	// asked is the term last looked up; found what there was for it.
	asked     string
	found     []mailapi.Address
	list      *widget.ListBox
	dismiss   func()
	ateEscape bool
	// splitting guards the input against its own edit.
	splitting bool
}

// Input is where an address is typed: it moves through the suggestions
// and edits the chips before the caret.
type Input struct {
	*widget.Entry
	field *Field
}

func (in *Input) KeyAction(a widget.KeyAction, mods widget.Mods) {
	if !in.field.keyAction(a, mods) {
		in.Entry.KeyAction(a, mods)
	}
}

// Suggesting is whether there are suggestions below the input, which its keys
// are for then.
func (in *Input) Suggesting() bool { return in.field.list != nil }

// New is a field with seed chosen.
func New(cfg Config, seed []mailapi.Address) *Field {
	f := &Field{cfg: cfg}
	f.Root = widget.NewWrapBox(cfg.Space(tokens.SpaceXS), cfg.Space(tokens.SpaceXS), widget.JustifyStart)
	f.Root.SetSelectionMode(widget.SelectionNone)
	f.Root.AddClass("mail-recipients")
	f.Input = &Input{Entry: widget.NewEntry(cfg.Face(styling.Body), 0), field: f}
	f.Input.SetAccessibleName(cfg.Words.Name)
	f.Input.SetWidthChars(inputChars, 0)
	f.Input.AddClass("mail-recipient-input")
	f.Input.OnChanged = f.typed
	f.Input.SetOnFocusChanged(func(focused bool) {
		if !focused {
			f.close()
			f.Settle()
		}
	})
	f.Root.Append(f.Input)
	for _, a := range seed {
		f.add(a)
	}
	return f
}

// Name is the field's label.
func (f *Field) Name() string { return f.cfg.Words.Name }

// Chosen are the addresses that are chips.
func (f *Field) Chosen() []mailapi.Address { return slices.Clone(f.chosen) }

// Addresses are the field's recipients, the one being typed last.
func (f *Field) Addresses() ([]mailapi.Address, error) {
	typed, err := mailto.Addresses(f.Input.Text())
	if err != nil {
		return nil, err
	}
	return append(slices.Clone(f.chosen), typed...), nil
}

// Text is the field as one address list reads.
func (f *Field) Text() string {
	parts := make([]string, 0, len(f.chosen)+1)
	if len(f.chosen) > 0 {
		parts = append(parts, mailto.Format(f.chosen))
	}
	if typed := strings.TrimSpace(f.Input.Text()); typed != "" {
		parts = append(parts, typed)
	}
	return strings.Join(parts, ", ")
}

func (f *Field) add(a mailapi.Address) {
	label := f.cfg.Label(a)
	chip := widget.NewChip(f.cfg.Font, label)
	chip.AddClass("mail-recipient")
	chip.SetTooltip(mailto.Format([]mailapi.Address{a}))
	var item *widget.ContextMenu
	removing := widget.NewAction("remove-address", func() { f.remove(item) })
	chip.SetDismiss(f.cfg.Words.Remove, removing.Activate)
	item = widget.NewContextMenu(f.cfg.Font, chip, append(f.cfg.Menu(a), widget.ActionItem(f.cfg.Words.Remove(label), removing))...)
	f.Root.Insert(len(f.chosen), item)
	f.chosen = append(f.chosen, a)
}

func (f *Field) remove(item widget.Widget) {
	for i := range f.chosen {
		if f.Root.ChildAt(i).Child() == item {
			f.drop(i)
			return
		}
	}
}

func (f *Field) drop(i int) {
	f.Root.RemoveAt(i)
	f.chosen = slices.Delete(f.chosen, i, i+1)
	f.cfg.Changed()
	f.picked()
}

// typed follows the input: addresses typed to a separator become chips,
// and the one being typed is looked up.
func (f *Field) typed(text string) {
	if f.splitting {
		return
	}
	f.cfg.Changed()
	if at := strings.LastIndexAny(text, separators); at >= 0 {
		if done, err := mailto.Addresses(strings.Map(separatorComma, text[:at])); err == nil {
			f.take(done, text[at+1:])
			text = f.Input.Text()
		}
	}
	f.suggest(strings.TrimSpace(text))
}

func separatorComma(r rune) rune {
	if strings.ContainsRune(separators, r) {
		return ','
	}
	return r
}

// take makes chips of done and leaves rest in the input.
func (f *Field) take(done []mailapi.Address, rest string) {
	for _, a := range done {
		f.add(a)
	}
	f.splitting = true
	f.Input.SetText(strings.TrimLeft(rest, " "))
	f.splitting = false
	f.picked()
}

func (f *Field) picked() {
	if f.cfg.Picked != nil {
		f.cfg.Picked()
	}
}

// Settle makes a chip of the address typed, once it reads as one.
func (f *Field) Settle() bool {
	typed := strings.TrimSpace(f.Input.Text())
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

func (f *Field) keyAction(a widget.KeyAction, mods widget.Mods) bool {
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
		return f.Settle()
	case widget.KeyBackspace:
		if f.Input.Text() == "" && len(f.chosen) > 0 {
			f.drop(len(f.chosen) - 1)
			return true
		}
	}
	return false
}

// TookEscape reports, once, an Esc that closed the suggestions.
func (f *Field) TookEscape() bool {
	took := f.ateEscape
	f.ateEscape = false
	return took
}

func (f *Field) suggest(term string) {
	if term == "" {
		f.asked = ""
		f.close()
		return
	}
	if term == f.asked {
		return
	}
	f.asked = term
	offloop.Call(f.cfg.Life, f.cfg.Loop, mailapi.CallTimeout, func(ctx context.Context) ([]mailapi.Address, error) {
		return f.cfg.Find(ctx, term, suggested)
	}, func(found []mailapi.Address, err error) {
		if err != nil {
			f.cfg.Log.Printf("suggest addresses for %q: %v", term, err)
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
func (f *Field) show() {
	if len(f.found) == 0 {
		f.close()
		return
	}
	if f.list == nil {
		f.list = widget.NewListBox()
		f.list.RemoveClass(css.BoxedList)
		f.list.AddClass("mail-recipient-suggestions")
		f.list.SetAccessibleName(f.cfg.Words.Suggestions)
		f.list.OnActivate = f.pick
		list := f.list
		dismiss, err := f.cfg.Popover(f.Root, list, func() {
			if f.list == list {
				f.list, f.dismiss = nil, nil
			}
		})
		if err != nil {
			f.list = nil
			f.cfg.Log.Printf("suggest addresses: %v", err)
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
func (f *Field) suggestion(a mailapi.Address) widget.Widget {
	row := widget.NewBox(widget.Column, 0, f.cfg.Space(tokens.SpaceXS))
	row.AddClass("mail-recipient-suggestion")
	if a.Name != "" {
		name := widget.NewLabel(f.cfg.Face(styling.Body), a.Name, 0)
		name.AddClass(css.Heading)
		row.Append(name, false)
	}
	addr := widget.NewLabel(f.cfg.Face(styling.Caption), a.Addr, 0)
	if a.Name != "" {
		addr.AddClass(css.DimLabel)
	}
	row.Append(addr, false)
	return row
}

func (f *Field) pick(i int) {
	if i < 0 || i >= len(f.found) {
		return
	}
	f.take([]mailapi.Address{f.found[i]}, "")
	f.asked = ""
	f.close()
	f.cfg.Changed()
}

func (f *Field) close() {
	if dismiss := f.dismiss; dismiss != nil {
		f.list, f.dismiss = nil, nil
		dismiss()
	}
}
