package client

import (
	"context"
	"slices"
	"strings"
	"unicode"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/desk"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// detailChars is how much of what a command does shows beside it.
const detailChars = 56

// mark begins a word that something is offered for: a command, which stands
// before anything else, or a file at the caret.
func (w *composer) mark(mark string) {
	if mark == desk.CommandMark {
		w.field.SetCursor(0, 0)
	} else if line, col := w.field.CursorPos(); col > 0 {
		lines := strings.Split(w.field.Text(), "\n")
		if before := []rune(lines[line])[:col]; !unicode.IsSpace(before[col-1]) {
			mark = " " + mark
		}
	}
	w.field.Insert(mark)
	w.c.focus(w.field)
}

// offers are those over the field, for the word at its caret.
type offers struct {
	w    *composer
	root *widget.Box
	list *widget.Command
	// details are the labels of what the offers on show do.
	details map[desk.Offer]*widget.Label
	// at is the word they are for, and left one that they were closed at.
	at, left desk.Word
	shows    bool
	// commands and files are those that were read for the session, nil until
	// they were.
	commands, prompts []agentsapi.Command
	files             []string
	// reading are the kinds that are being read, for the session of gen.
	reading map[string]bool
	gen     int
	// taking is set while an offer replaces its word.
	taking bool
}

func newOffers(w *composer) *offers {
	o := &offers{w: w, list: widget.NewCommandList(w.c.cfg.Face(styling.Body)), reading: map[string]bool{}}
	o.list.SetAccessibleName(locale.T().Get("agents-offered"))
	o.root = widget.NewBox(widget.Column, 0, 0)
	o.root.AddClass("agents-offers")
	o.root.Append(o.list, false)
	o.root.SetVisible(false)
	return o
}

// forget drops what was read for a session that is left.
func (o *offers) forget() {
	o.gen++
	o.commands, o.prompts, o.files, o.reading = nil, nil, nil, map[string]bool{}
	o.at, o.left = desk.Word{}, desk.Word{}
	o.show(nil)
}

// close takes the offers away until another word is written, and reports false
// when there were none.
func (o *offers) close() bool {
	if !o.shows {
		return false
	}
	o.left = o.at.Place()
	o.show(nil)
	return true
}

// refresh offers what the word at the caret may become, and reads that anew as
// one is begun.
func (o *offers) refresh() {
	if o.taking {
		return
	}
	line, col := o.w.field.CursorPos()
	at, ok := desk.WordAt(o.w.field.Text(), line, col)
	if !ok || o.w.shown == nil {
		o.at, o.left = desk.Word{}, desk.Word{}
		o.show(nil)
		return
	}
	begun := at.Place() != o.at.Place()
	o.at = at
	if begun {
		o.left = desk.Word{}
		o.read(at.Mark)
	}
	o.offer()
}

func (o *offers) offer() {
	if o.at == (desk.Word{}) || o.left == o.at.Place() {
		return
	}
	all := desk.FileOffers(o.files)
	if o.at.Mark == desk.CommandMark {
		all = desk.CommandOffers(slices.Concat(o.commands, o.prompts))
	}
	o.show(desk.BestOffers(all, o.at.Rest))
}

func (o *offers) show(some []desk.Offer) {
	o.shows = len(some) > 0
	o.root.SetVisible(o.shows)
	if !o.shows {
		return
	}
	items, details := make([]widget.CommandItem, len(some)), map[desk.Offer]*widget.Label{}
	for i, one := range some {
		items[i] = widget.CommandItem{Label: one.Label, Disabled: one.Problem, OnSelect: func() { o.become(one) }}
		if one.Detail != "" {
			detail := o.details[one]
			if detail == nil {
				detail = o.w.c.label(styling.Caption, one.Detail, css.Caption, css.DimLabel)
				detail.SetEllipsize(widget.EllipsizeEnd)
				detail.SetMaxWidthChars(detailChars)
			}
			items[i].Trailing, details[one] = detail, detail
		}
	}
	o.details = details
	o.list.SetGroups(widget.CommandGroup{Items: items})
}

// step goes from offer to offer, and reports false without any.
func (o *offers) step(a widget.KeyAction) bool {
	if o.shows {
		o.list.KeyAction(a, 0)
	}
	return o.shows
}

// take takes the offer that is marked, and reports false when none is.
func (o *offers) take() bool {
	if !o.shows {
		return false
	}
	one, ok := o.list.Highlighted()
	if ok {
		one.OnSelect()
	}
	return ok
}

// become writes the offer in place of its word.
func (o *offers) become(one desk.Offer) {
	f := o.w.field
	o.taking = true
	for {
		line, col := f.CursorPos()
		if line != o.at.Line || col <= o.at.From {
			break
		}
		f.Backspace()
	}
	f.Insert(o.at.Mark + one.Name + " ")
	o.taking = false
	o.at = desk.Word{}
	o.show(nil)
}

// read reads what a mark offers, again each time one is begun.
func (o *offers) read(mark string) {
	service, session := o.w.c.cfg.Service, o.w.shown.Session
	if mark == desk.CommandMark {
		readOffers(o, mark, func(ctx context.Context) ([]agentsapi.Command, error) {
			return service.Commands(ctx, session.Workspace)
		}, &o.commands)
		readOffers(o, agentsapi.CommandOfServer, func(ctx context.Context) ([]agentsapi.Command, error) { return service.Prompts(ctx, session.ID) }, &o.prompts)
		return
	}
	in := o.w.c.projects.Of(session.Workspace)
	if in == nil {
		return
	}
	root := in.Root
	readOffers(o, mark, func(ctx context.Context) ([]string, error) { return desk.FilesOf(ctx, root) }, &o.files)
}

func readOffers[T any](o *offers, what string, work func(context.Context) ([]T, error), to *[]T) {
	if o.reading[what] {
		return
	}
	o.reading[what] = true
	gen := o.gen
	ask(o.w.c, work, func(got []T, err error) {
		if gen != o.gen {
			return
		}
		o.reading[what] = false
		if err != nil {
			o.w.c.cfg.Log.Printf("agents: %v", err)
			o.w.tell(locale.T().Get("agents-offers-failed"))
			return
		}
		*to = got
		o.offer()
	})
}
