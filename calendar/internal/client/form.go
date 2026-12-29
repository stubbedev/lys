package client

import (
	"slices"
	"strings"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// The least heights of a note, in a popover and in the sheet.
const (
	briefNoteH = 44
	wholeNoteH = 120
)

// form is fields that are changed in place. Enter saves and Escape leaves.
type form struct {
	*widget.Box
	c       *Client
	title   *widget.Entry
	reading *widget.Label
	note    *widget.TextArea
	// filling is set while the fields are told what to show.
	filling bool
	leave   func()
	save    func()
}

func newForm(c *Client, message string, leave func()) form {
	f := form{Box: widget.NewBox(widget.Column, c.cfg.Space(tokens.SpaceSM), 0), c: c, leave: leave}
	f.AddClass("calendar-editor")
	f.SetAccessibleName(locale.T().Get(message))
	return f
}

// name adds the title, over what was read of it.
func (e *form) name(placeholder, text string, take func(string)) {
	cfg, t := e.c.cfg, locale.T()
	e.title = widget.NewEntry(cfg.Face(styling.Subtitle), 0)
	e.title.AddClass("calendar-field", "calendar-title-field")
	e.title.SetPlaceholder(t.Get(placeholder))
	e.title.SetAccessibleName(t.Get("calendar-event-title"))
	e.title.SetText(text)
	e.title.OnChanged = take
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

// row is one field after its icon.
func (e *form) row(icon, message string, w widget.Widget) {
	cfg := e.c.cfg
	mark := cfg.Icon(icon)
	mark.AddClass("calendar-field-icon")
	mark.SetTooltip(locale.T().Get(message))
	line := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceSM), 0)
	line.AddClass("calendar-field-row")
	line.AppendAligned(mark, false, widget.AlignStart)
	line.AppendAligned(w, true, widget.AlignCenter)
	e.Append(line, false)
}

func (e *form) text(message, text string, take func(string)) *widget.Entry {
	name := locale.T().Get(message)
	w := widget.NewEntry(e.c.cfg.Face(styling.Body), 0)
	w.AddClass("calendar-field")
	w.SetPlaceholder(name)
	w.SetAccessibleName(name)
	w.SetText(text)
	w.OnChanged = func(s string) {
		if !e.filling {
			take(s)
		}
	}
	return w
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
func (e *form) calendars(has func(calendarapi.Calendar) bool, in calendarapi.CalendarID, pick func(calendarapi.CalendarID)) *widget.Dropdown {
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
	d.OnSelect = func(i int) { pick(ids[i]) }
	return d
}

func (e *form) addNote(text string, tall int, take func(string)) {
	name := locale.T().Get("calendar-event-note")
	e.note = widget.NewTextArea(e.c.cfg.Face(styling.Body), 0)
	e.note.AddClass("calendar-field")
	e.note.SetPlaceholder(name)
	e.note.SetAccessibleName(name)
	e.note.SetWrap(true)
	e.note.SetText(text)
	e.note.SetSizeRequest(0, e.c.cfg.Px(tall))
	e.note.OnChanged = func() { take(e.note.Text()) }
	e.row(symbolic.FileText, "calendar-event-note", e.note)
}

// InterceptKey implements widget.KeyInterceptor: Enter saves from any field
// of one line, Ctrl+Enter from all of them, and Escape leaves.
func (e *form) InterceptKey(target widget.Widget, a widget.KeyAction, mods widget.Mods) bool {
	switch a {
	case widget.KeyDismiss:
		e.leave()
		return true
	case widget.KeyEnter:
		if _, line := target.(*widget.Entry); !line && mods&widget.ModCtrl == 0 {
			return false
		}
		e.save()
		return true
	}
	return false
}

// buttonRow is the buttons below a form: remove to delete what it is of, nil
// for nothing to, the rest at the end.
func (e *form) buttonRow(remove func()) *widget.Box {
	cfg := e.c.cfg
	line := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceSM), 0)
	line.AddClass("calendar-editor-buttons")
	if remove == nil {
		return line
	}
	name := locale.T().Get("calendar-delete")
	b := widget.NewButton(cfg.Icon(symbolic.Delete), 0, 0)
	b.AddClass(css.Ghost, css.Icon, css.Small, "calendar-quiet")
	b.SetTooltip(name)
	b.SetAccessibleName(name)
	b.OnClick = func() {
		e.leave()
		remove()
	}
	line.AppendAligned(b, false, widget.AlignCenter)
	return line
}

func (e *form) button(line *widget.Box, message string, do func(), class string) {
	b := widget.NewButton(widget.NewLabel(e.c.cfg.Face(styling.Body), locale.T().Get(message), 0), 0, 0)
	b.AddClass(class, css.Small)
	b.OnClick = do
	line.AppendAligned(b, false, widget.AlignCenter)
}
