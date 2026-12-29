package client

import (
	"slices"
	"unicode/utf8"

	"github.com/stubbedev/lys/contacts/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// fewSections is how many letters a list has at least for them to help.
const fewSections = 4

// letters are those the names in the list begin with, to jump by.
type letters struct {
	cfg  Config
	root *widget.Scroll
	list *widget.ListBox
	jump func(section string)
	// sections are what the rows are under, letters or not.
	sections []string
	// telling is set while the list is told where the window is, rather than
	// tells it.
	telling bool
}

func newLetters(cfg Config, jump func(section string)) *letters {
	l := &letters{cfg: cfg, jump: jump, list: widget.NewListBox()}
	l.list.RemoveClass(css.BoxedList)
	l.list.SetSeparators(false)
	l.list.AddClass("contacts-letters")
	l.list.SetAccessibleName(locale.T().Get("contacts-letters"))
	l.list.SetSelectionMode(widget.SelectionSingle)
	l.list.OnSelectionChanged = func(rows []int) {
		if !l.telling && len(rows) > 0 {
			jump(l.sections[rows[0]])
		}
	}
	l.list.OnActivate = func(i int) { jump(l.sections[i]) }
	l.root = widget.NewScroll(l.list)
	l.root.VerticalOnly, l.root.FillX = true, true
	l.root.SetVisible(false)
	return l
}

// become has the letters be those that rows are under.
func (l *letters) become(rows []entry) {
	var sections []string
	letters := true
	for _, e := range rows {
		if e.section != "" && !slices.Contains(sections, e.section) {
			sections = append(sections, e.section)
			letters = letters && utf8.RuneCountInString(e.section) == 1
		}
	}
	if slices.Equal(sections, l.sections) {
		return
	}
	l.telling = true
	defer func() { l.telling = false }()
	for i := range slices.Backward(l.sections) {
		l.list.RemoveAt(i)
	}
	l.sections = sections
	l.root.SetVisible(letters && len(sections) >= fewSections)
	for _, s := range sections {
		text := widget.NewLabel(l.cfg.Face(styling.Caption), s, 0)
		text.AddClass(css.Caption)
		line := widget.NewBox(widget.Column, 0, 0)
		line.AddClass("contacts-letter")
		line.AppendAligned(text, false, widget.AlignCenter)
		line.SetAccessibleName(locale.T().Get("contacts-go-to", i18n.Str("letter", s)))
		l.list.Append(line)
	}
}

// mark shows which letter the window is at.
func (l *letters) mark(section string) {
	l.telling = true
	defer func() { l.telling = false }()
	l.list.Select(slices.Index(l.sections, section))
}
