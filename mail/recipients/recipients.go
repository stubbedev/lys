// Package recipients is a field of people by their addresses: To and Cc of a
// message, and the guests of an event.
package recipients

import (
	"cmp"
	"context"
	"log"
	"reflect"
	"slices"
	"strings"

	"github.com/stubbedev/lys/contacts/called"
	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/personcard"
	"github.com/stubbedev/lys/desktop/shell/offloop"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/link"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailto"
	"github.com/stubbedev/lys/ui/transfer"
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

// Dropping is the class of a field that people are held over.
const Dropping = "mail-compose-dropping"

// People finds whom to write to or invite; a contactsapi.Client does.
type People interface {
	Persons(ctx context.Context, ids []contactsapi.CardID) ([]contactsapi.Person, error)
	Recipients(ctx context.Context, words string, limit uint32) ([]contactsapi.Recipient, error)
}

// Config is what a Field is made of.
type Config struct {
	widgets.Metrics
	Words Words
	// Life is for how long the field asks, and Loop where it hears.
	Life context.Context
	Loop offloop.Loop
	Log  *log.Logger
	// People is who there is to choose.
	People People
	// Names are the names of those whose address was given otherwise.
	Names *called.Names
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
	// Toast says what became of people dropped on the field.
	Toast func(text string, undo func())
	// Files takes the files dropped on the field, nil for none.
	Files func(paths []string)
}

// Field is a list of addresses: one chosen or typed to its end is a chip, the
// one being typed is the input, and the addresses there are that match it are
// suggested below the field.
type Field struct {
	Root  *Area
	Input *Input

	cfg    Config
	chosen []mailapi.Address
	// asked is the term last looked up; found what there was for it.
	asked     string
	found     []contactsapi.Recipient
	list      *widget.ListBox
	rows      *widget.KeyedRows[contactsapi.Recipient, suggestionKey]
	dismiss   func()
	ateEscape bool
	// splitting guards the input against its own edit.
	splitting bool
}

// Area is the field with the links to people that are dropped on it.
type Area struct {
	*widget.FlowBox
	widgets.FileDrop
}

// DragEnter implements widget.DragEnterer: what is a file as well as a link, as
// a message is, is the file, unless it is people.
func (a *Area) DragEnter(mimes []string, p widget.Point) string {
	if a.Dropped != nil && slices.Contains(mimes, mediatype.URIList) && !slices.Contains(mimes, mediatype.VCard) {
		mimes = []string{mediatype.URIList}
	}
	return a.FileDrop.DragEnter(mimes, p)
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
	chips := widget.NewWrapBox(cfg.Space(tokens.SpaceXS), cfg.Space(tokens.SpaceXS), widget.JustifyStart)
	f.Root = &Area{chips, widgets.FileDrop{Mark: chips, Class: Dropping, Linked: f.linked}}
	if cfg.Files != nil {
		f.Root.Dropped = func(paths []string, _ widget.Point) { cfg.Files(paths) }
	}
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

// Choose has the chips be those of to, and leaves what is being typed.
func (f *Field) Choose(to []mailapi.Address) {
	for range f.chosen {
		f.Root.RemoveAt(0)
	}
	f.chosen = nil
	for _, a := range to {
		f.add(a)
	}
}

func (f *Field) add(a mailapi.Address) {
	chip := widget.NewChip(f.cfg.Font, "")
	f.cfg.Names.Tell(a.Addr, a.Name, func(name string) { chip.SetText(f.cfg.Label(mailapi.Address{Name: name, Addr: a.Addr})) })
	chip.AddClass("mail-recipient")
	chip.SetTooltip(mailto.Format([]mailapi.Address{a}))
	var item *widget.ContextMenu
	removing := widget.NewAction("remove-address", func() { f.remove(item) })
	chip.SetDismiss(f.cfg.Words.Remove, removing.Activate)
	item = widget.NewContextMenu(f.cfg.Font, chip, append(f.cfg.Menu(a), widget.ActionItem(f.cfg.Words.Remove(chip.Text()), removing))...)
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

// linked takes the people that links lead to: of a contact the address they are
// written to first, and who a mailto: link is to.
func (f *Field) linked(links []transfer.Link, _ widget.Point) {
	var ids []contactsapi.CardID
	for _, l := range links {
		if a, err := link.Parse(l.Address); err == nil && a.Kind == link.Contact {
			ids = append(ids, contactsapi.CardID(a.ID))
		} else if m, err := mailto.Parse(l.Address); err == nil {
			f.join(m.To)
		}
	}
	if len(ids) == 0 {
		return
	}
	offloop.Call(f.cfg.Life, f.cfg.Loop, dbusx.AnswerTimeout, func(ctx context.Context) ([]contactsapi.Person, error) {
		return f.cfg.People.Persons(ctx, ids)
	}, func(found []contactsapi.Person, err error) {
		if err != nil {
			f.cfg.Log.Printf("the addresses of %d people: %v", len(ids), err)
			f.cfg.Toast(personcard.Unanswered(), nil)
			return
		}
		var to []mailapi.Address
		for _, p := range found {
			if p.Email != "" {
				to = append(to, mailapi.Address{Name: p.Name, Addr: p.Email})
			}
		}
		f.join(to)
		if len(to) < len(ids) {
			f.cfg.Toast(personcard.NoAddress(), nil)
		}
	})
}

// join makes chips of those in to that the field has not, and leaves what is
// being typed.
func (f *Field) join(to []mailapi.Address) {
	to = slices.DeleteFunc(slices.Clone(to), func(a mailapi.Address) bool { return f.has(a.Addr) })
	if len(to) > 0 {
		f.take(to, f.Input.Text())
		f.cfg.Changed()
	}
}

func (f *Field) has(address string) bool {
	return slices.ContainsFunc(f.chosen, func(c mailapi.Address) bool { return strings.EqualFold(c.Addr, address) })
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
	offloop.Call(f.cfg.Life, f.cfg.Loop, dbusx.AnswerTimeout, func(ctx context.Context) ([]contactsapi.Recipient, error) {
		return f.cfg.People.Recipients(ctx, term, suggested)
	}, func(found []contactsapi.Recipient, err error) {
		if err != nil {
			f.cfg.Log.Printf("suggest addresses for %q: %v", term, err)
			return
		}
		if term != f.asked {
			return
		}
		f.found = f.unchosen(found)
		f.show()
	})
}

// unchosen are the recipients found but for whom the field has already.
func (f *Field) unchosen(found []contactsapi.Recipient) []contactsapi.Recipient {
	out := make([]contactsapi.Recipient, 0, len(found))
	for _, r := range found {
		r.To = slices.DeleteFunc(slices.Clone(r.To), func(m contactsapi.Mailbox) bool {
			return f.has(m.Address)
		})
		if len(r.To) > 0 {
			out = append(out, r)
		}
	}
	return out
}

// show lists what was found under the field.
func (f *Field) show() {
	if len(f.found) == 0 {
		f.close()
		return
	}
	if f.list == nil {
		f.rows, f.list = widget.NewKeyedListBox(widget.KeyedBy(keyOf), f.suggestion)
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
	if !reflect.DeepEqual(f.found, f.rows.All()) {
		f.rows.Become(f.found)
		f.list.Select(0)
	}
}

// suggestionKey is whom a suggestion is of: a person is suggested once for each
// of their addresses.
type suggestionKey struct {
	group contactsapi.GroupID
	id    contactsapi.CardID
	to    string
}

func keyOf(r contactsapi.Recipient) suggestionKey {
	if r.Group != "" {
		return suggestionKey{group: r.Group}
	}
	return suggestionKey{id: r.ID, to: r.To[0].Address}
}

// suggestion is one that was found: the name over the address, or the address
// alone, and a group over whom it has.
func (f *Field) suggestion(r contactsapi.Recipient) *widget.ListBoxRow {
	row := widget.NewBox(widget.Column, 0, f.cfg.Space(tokens.SpaceXS))
	row.AddClass("mail-recipient-suggestion")
	below := make([]string, len(r.To))
	for i, m := range r.To {
		below[i] = m.Address
		if r.Group != "" {
			below[i] = cmp.Or(m.Name, m.Address)
		}
	}
	addr := widget.NewLabel(f.cfg.Face(styling.Caption), strings.Join(below, ", "), 0)
	addr.SetEllipsize(widget.EllipsizeEnd)
	if r.Name != "" && r.Name != addr.Text() {
		name := widget.NewLabel(f.cfg.Face(styling.Body), r.Name, 0)
		name.AddClass(css.Heading)
		row.Append(name, false)
		addr.AddClass(css.DimLabel)
	}
	row.Append(addr, false)
	return widget.NewListBoxRow(row)
}

func (f *Field) pick(i int) {
	if i < 0 || i >= len(f.found) {
		return
	}
	to := make([]mailapi.Address, len(f.found[i].To))
	for k, m := range f.found[i].To {
		to[k] = mailapi.Address{Name: m.Name, Addr: m.Address}
	}
	f.take(to, "")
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
