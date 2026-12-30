package client

import (
	"cmp"
	"reflect"
	"slices"
	"strings"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/link"
	"github.com/stubbedev/lys/mail/recipients"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

// wholeNoteH is the least height of a note in the sheet; in a popover it is
// as tall as what it says.
const wholeNoteH = 120

// form is fields that are changed in place, which going elsewhere saves as
// Enter does.
type form struct {
	*widget.Box
	c       *Client
	title   *widget.Entry
	reading *widget.Label
	note    *widget.TextArea
	// blocks is the note where it is written in blocks, nil elsewhere.
	blocks *widget.BlockEditor
	// filling is set while the fields are told what to show.
	filling bool
	// follows has the fields each show what they are of once more, where that
	// becomes another between the call and the one of what it returns.
	follows []func() func()
	// over is whether the form is closed.
	over  bool
	leave func()
	save  func()
}

func newForm(c *Client, message string, leave func()) form {
	f := form{Box: widget.NewBox(widget.Column, c.cfg.Space(tokens.SpaceSM), 0), c: c, leave: leave}
	f.AddClass("calendar-editor")
	f.SetAccessibleName(locale.T().Get(message))
	return f
}

// fills has the fields be told what to show until the end of it.
func (e *form) fills() (end func()) {
	was := e.filling
	e.filling = true
	return func() { e.filling = was }
}

// says has show bring a field up to date with get, what it is of, once that
// becomes another by other than the field.
func says[T any](e *form, get func() T, show func(T)) {
	e.follows = append(e.follows, func() func() {
		was := get()
		return func() {
			if now := get(); !same(reflect.ValueOf(&was).Elem(), reflect.ValueOf(&now).Elem()) {
				show(now)
			}
		}
	})
}

// become has the fields show what change makes of what they are of.
func (e *form) become(change func()) {
	defer e.fills()()
	shows := mapped(e.follows, func(follow func() func()) func() { return follow() })
	change()
	for _, show := range shows {
		show()
	}
}

// part adds a row that build has of get, nil for none, now and whenever that
// becomes another.
func part[T any](e *form, get func() T, build func(T) *widget.Box) {
	at := widget.NewBox(widget.Column, 0, 0)
	show := func(now T) {
		at.Clear()
		row := build(now)
		if row != nil {
			at.Append(row, false)
		}
		at.SetVisible(row != nil)
	}
	show(get())
	e.Append(at, false)
	says(e, get, show)
}

// close has nothing more change the form.
func (e *form) close() { e.over = true }

// told has take hear of what the user does to a field, and not of what the field
// is told to show.
func (e *form) told(take func(string)) func(string) {
	return func(s string) {
		if !e.filling {
			take(s)
		}
	}
}

// name adds the title, over what was read of it.
func (e *form) name(role styling.TextRole, placeholder string, get func() string, take func(string)) {
	cfg, t := e.c.cfg, locale.T()
	e.title = widget.NewEntry(cfg.Face(role), 0)
	e.title.AddClass("calendar-field", "calendar-title-field")
	e.title.SetPlaceholder(t.Get(placeholder))
	e.title.SetAccessibleName(t.Get("calendar-event-title"))
	e.title.SetText(get())
	says(e, get, e.title.SetText)
	e.title.OnChanged = e.told(take)
	e.reading = widget.NewLabel(cfg.Face(styling.Caption), "", 0)
	e.reading.AddClass(css.Caption, "calendar-reading")
	e.reading.SetWrap(true)
	e.reading.SetVisible(false)
	head := widget.NewBox(widget.Column, 0, 0)
	head.Append(e.title, false)
	head.Append(e.reading, false)
	e.Append(head, false)
}

// read says what was read of the title, nothing for no parts.
func (e *form) read(parts ...string) {
	e.reading.SetText(strings.Join(parts, " · "))
	e.reading.SetVisible(len(parts) > 0)
}

// row adds one field after its icon.
func (e *form) row(icon, message string, w widget.Widget) {
	e.Append(e.line(icon, message, w), false)
}

// line is one field after its icon.
func (e *form) line(icon, message string, w widget.Widget) *widget.Box {
	cfg := e.c.cfg
	mark := cfg.Icon(icon)
	mark.AddClass("calendar-field-icon")
	mark.SetTooltip(locale.T().Get(message))
	line := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceXS), 0)
	line.AddClass("calendar-field-row")
	line.AppendAligned(mark, false, widget.AlignStart)
	line.AppendAligned(w, true, widget.AlignCenter)
	return line
}

// quiet is a button with an icon for what is done to a field, or to all of it.
func (e *form) quiet(icon, name string, do func()) *widget.Button {
	b := widget.NewButton(e.c.cfg.Icon(icon), 0, 0)
	b.AddClass(css.Ghost, css.Icon, css.Small, "calendar-quiet")
	b.SetTooltip(name)
	b.SetAccessibleName(name)
	b.OnClick = do
	return b
}

func (e *form) text(message string, get func() string, take func(string)) *widget.Entry {
	name := locale.T().Get(message)
	w := widget.NewEntry(e.c.cfg.Face(styling.Body), 0)
	w.AddClass("calendar-field")
	w.SetPlaceholder(name)
	w.SetAccessibleName(name)
	w.SetText(get())
	says(e, get, w.SetText)
	w.OnChanged = e.told(take)
	return w
}

// linkMessages say what of an app of lys a link opens.
var linkMessages = map[link.Kind]string{
	link.Message: "calendar-open-message", link.Note: "calendar-open-note", link.Contact: "calendar-open-contact",
	link.Event: "calendar-open-event", link.Todo: "calendar-open-todo", link.Day: "calendar-open-day",
}

// sayLink is what a button to open address says, and whether that is something
// in an app of lys: its address is for programs alone.
func sayLink(address string) (said string, ours bool) {
	a, err := link.Parse(address)
	if err != nil {
		return address, false
	}
	return locale.T().Get(cmp.Or(linkMessages[a.Kind], "calendar-open-link")), true
}

// addLink has a button to open what address says that the form is about, if that
// is safe to, and one that takes the link away with what remove has for the
// address, nil where it stays.
func (e *form) addLink(address func() string, remove func(address string) func()) {
	part(e, address, func(address string) *widget.Box {
		if !link.Safe(address) {
			return nil
		}
		name, ours := sayLink(address)
		said := widget.NewLabel(e.c.cfg.Face(styling.Body), name, 0)
		said.SetEllipsize(widget.EllipsizeEnd)
		b := widget.NewButton(said, 0, 0)
		b.AddClass(css.Link, css.Small)
		if !ours {
			b.SetTooltip(address)
		}
		b.OnClick = func() { e.c.cfg.Host.OpenURI(address) }
		line := widget.NewBox(widget.Row, 0, 0)
		line.AppendAligned(b, false, widget.AlignCenter)
		row := e.line(symbolic.Link, "calendar-event-link", line)
		if gone := remove(address); gone != nil {
			line.AppendAligned(e.quiet(symbolic.Close, shelllocale.T("blocks-unlink"), func() {
				row.SetVisible(false)
				gone()
			}), false, widget.AlignCenter)
		}
		return row
	})
}

func (e *form) choice(message string, pick func(i int)) *widget.Dropdown {
	d := widget.NewDropdown(e.c.cfg.Face(styling.Body), nil, -1)
	d.AddClass("calendar-field")
	d.SetAccessibleName(locale.T().Get(message))
	d.OnSelect = func(i int) {
		if !e.filling && i >= 0 {
			pick(i)
		}
	}
	return d
}

// calendars has those to choose from that has admits, of the ones that can be
// changed and the one it is in.
func (e *form) calendars(has func(calendarapi.Calendar) bool, get func() calendarapi.CalendarID, pick func(calendarapi.CalendarID)) *widget.Dropdown {
	in := get()
	var ids []calendarapi.CalendarID
	var rows []widget.DropdownRow
	for _, k := range e.c.calendars {
		if !has(k) || k.ReadOnly && k.ID != in {
			continue
		}
		color := e.c.book.color(k.Look.Color)
		ids = append(ids, k.ID)
		rows = append(rows, widget.DropdownRow{Label: k.Look.Name, Leading: widget.NewDropdownIcon("calendar", func() widget.Widget { return e.c.dot(color) })})
	}
	d := widget.NewDropdownRows(e.c.cfg.Face(styling.Body), rows, slices.Index(ids, in))
	d.AddClass("calendar-field")
	d.SetAccessibleName(locale.T().Get("calendar-event-calendar"))
	d.OnSelect = func(i int) {
		if !e.filling {
			pick(ids[i])
		}
	}
	says(e, get, func(now calendarapi.CalendarID) {
		if at := slices.Index(ids, now); at >= 0 {
			d.SetSelected(at)
		}
	})
	return d
}

func (e *form) addNote(get func() string, tall int, take func(string)) {
	name := locale.T().Get("calendar-event-note")
	e.note = widget.NewTextArea(e.c.cfg.Face(styling.Body), 0)
	e.note.AddClass("calendar-field")
	e.note.SetPlaceholder(name)
	e.note.SetAccessibleName(name)
	e.note.SetWrap(true)
	e.note.SetText(get())
	says(e, get, e.note.SetText)
	e.note.SetSizeRequest(0, e.c.cfg.Px(tall))
	take = e.told(take)
	e.note.OnChanged = func() { take(e.note.Text()) }
	e.row(symbolic.FileText, "calendar-event-note", e.note)
}

// addBlocks is a note that is Markdown, laid out as it reads. What nobody writes
// in stays the text it was.
func (e *form) addBlocks(get func() string, take func(string)) {
	cfg, name := e.c.cfg, locale.T().Get("calendar-event-note")
	e.blocks = widget.NewBlockEditor(cfg.Face(styling.Body), 0)
	// As a small window of Notes has them.
	e.AddClass("notes-small")
	e.blocks.AddClass("note-text")
	e.blocks.SetAccessibleName(name)
	e.blocks.SetPlaceholder(name)
	e.blocks.SetVariants(cfg.Variants)
	e.blocks.SetMarkdown(true)
	e.blocks.SetWords(widgets.BlockWord)
	e.blocks.SetIcons(cfg.BlockIcon)
	e.blocks.SetCompletions(e.blocks.SlashCompletion())
	e.blocks.SetSizeRequest(0, cfg.Px(wholeNoteH))
	e.blocks.SetDocument(richtext.ReadMarkdown(get()))
	says(e, get, func(now string) { e.blocks.Revise(richtext.ReadMarkdown(now)) })
	take = e.told(take)
	e.blocks.OnChanged = func() { take(e.blocks.Document().Markdown()) }
	e.blocks.OnOpenLink = func(l richtext.Link) {
		if address := l.String(); link.Safe(address) {
			cfg.Host.OpenURI(address)
		}
	}
	address := widgets.NewLinkRow(cfg.Metrics, e.blocks, e.c.focus)
	e.blocks.OnAskLink = address.Ask
	e.Append(address, false)
	e.Append(e.blocks, false)
}

// InterceptKey implements widget.KeyInterceptor: Enter saves from any field
// of one line, Ctrl+Enter from all of them.
func (e *form) InterceptKey(target widget.Widget, a widget.KeyAction, mods widget.Mods) bool {
	if a != widget.KeyEnter {
		return false
	}
	if _, line := target.(*widget.Entry); !line && mods&widget.ModCtrl == 0 {
		return false
	}
	e.save()
	return true
}

// leaver is a part of what a form is in: Escape in it leaves the form as it
// was.
type leaver struct {
	*widget.Box
	leave func()
}

// InterceptKey implements widget.KeyInterceptor.
func (l *leaver) InterceptKey(target widget.Widget, a widget.KeyAction, _ widget.Mods) bool {
	if a != widget.KeyDismiss {
		return false
	}
	if in, ok := target.(*recipients.Input); ok && in.Suggesting() {
		return false
	}
	l.leave()
	return true
}

// buttonRow is the buttons below a form: remove to delete what it is of, nil
// for nothing to, the rest at the end.
func (e *form) buttonRow(remove func()) *widget.Box {
	line := widget.NewBox(widget.Row, 0, 0)
	line.AddClass("calendar-editor-buttons")
	if remove == nil {
		return line
	}
	line.AppendAligned(e.quiet(symbolic.Delete, locale.T().Get("calendar-delete"), func() {
		e.leave()
		remove()
	}), false, widget.AlignCenter)
	return line
}

func (e *form) button(line *widget.Box, message string, do func(), class string) {
	b := widget.NewButton(widget.NewLabel(e.c.cfg.Face(styling.Body), locale.T().Get(message), 0), 0, 0)
	b.AddClass(class, css.Small)
	b.OnClick = do
	line.AppendAligned(b, false, widget.AlignCenter)
}

// same reports whether a and b say the same: none of something is none, whether
// it came over the bus or not.
func same(a, b reflect.Value) bool {
	if a.Kind() == reflect.Slice && a.Len() == 0 && b.Len() == 0 {
		return true
	}
	return reflect.DeepEqual(a.Interface(), b.Interface())
}

// differing are the fields of two structs in which they do not say the same.
func differing[T any](a, b T) []int {
	x, y := reflect.ValueOf(&a).Elem(), reflect.ValueOf(&b).Elem()
	var out []int
	for i := range x.NumField() {
		if !same(x.Field(i), y.Field(i)) {
			out = append(out, i)
		}
	}
	return out
}

// rebased is now with what was made of was in mine.
func rebased[T any](mine, was, now T) T {
	from, to := reflect.ValueOf(&mine).Elem(), reflect.ValueOf(&now).Elem()
	for _, i := range differing(mine, was) {
		to.Field(i).Set(from.Field(i))
	}
	return now
}
