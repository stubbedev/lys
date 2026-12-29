package client

import (
	"cmp"
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/gitignore"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	fileMark = "@"
	// mostOffers is how many commands or files are offered at a time.
	mostOffers = 8
	// mostFiles is how many files of a project are looked through.
	mostFiles = 20000
	// detailChars is how much of what a command does shows beside it.
	detailChars = 56
)

// word is one that something can be offered for: where it begins in its line,
// the mark it begins with and what follows that up to the caret.
type word struct {
	line, from int
	mark, rest string
}

// wordAt is the word before the caret, false for one that nothing is offered
// for.
func wordAt(text string, line, col int) (word, bool) {
	lines := strings.Split(text, "\n")
	if line >= len(lines) {
		return word{}, false
	}
	before := []rune(lines[line])
	before = before[:min(col, len(before))]
	from := len(before)
	for from > 0 && !unicode.IsSpace(before[from-1]) {
		from--
	}
	said := string(before[from:])
	for _, mark := range []string{commandMark, fileMark} {
		if rest, ok := strings.CutPrefix(said, mark); ok && (mark == fileMark || line == 0 && from == 0) {
			return word{line: line, from: from, mark: mark, rest: rest}, true
		}
	}
	return word{}, false
}

// offer is a command or a file that a word may become.
type offer struct {
	name, label, detail string
	// problem is why it cannot be taken.
	problem bool
}

// mark begins a word that something is offered for: a command, which stands
// before anything else, or a file at the caret.
func (w *composer) mark(mark string) {
	if mark == commandMark {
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
	// at is the word they are for, and left one that they were closed at.
	at, left word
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
	o.at, o.left = word{}, word{}
	o.show(nil)
}

// close takes the offers away until another word is written, and reports false
// when there were none.
func (o *offers) close() bool {
	if !o.shows {
		return false
	}
	o.left = o.at.place()
	o.show(nil)
	return true
}

// place is where the word stands, whatever follows its mark.
func (w word) place() word { return word{line: w.line, from: w.from, mark: w.mark} }

// refresh offers what the word at the caret may become, and reads that anew as
// one is begun.
func (o *offers) refresh() {
	if o.taking {
		return
	}
	line, col := o.w.field.CursorPos()
	at, ok := wordAt(o.w.field.Text(), line, col)
	if !ok || o.w.shown == nil {
		o.at, o.left = word{}, word{}
		o.show(nil)
		return
	}
	begun := at.place() != o.at.place()
	o.at = at
	if begun {
		o.left = word{}
		o.read(at.mark)
	}
	o.offer()
}

func (o *offers) offer() {
	if o.at == (word{}) || o.left == o.at.place() {
		return
	}
	all := o.ofFiles()
	if o.at.mark == commandMark {
		all = o.ofCommands()
	}
	o.show(best(all, o.at.rest))
}

func best(all []offer, words string) []offer {
	type ranked struct {
		offer
		score int
	}
	var fits []ranked
	for _, one := range all {
		if score, ok := widget.FuzzyScore(words, one.name); ok {
			fits = append(fits, ranked{one, score})
		}
	}
	slices.SortStableFunc(fits, func(a, b ranked) int { return cmp.Compare(b.score, a.score) })
	out := make([]offer, min(mostOffers, len(fits)))
	for i := range out {
		out[i] = fits[i].offer
	}
	return out
}

func (o *offers) ofCommands() []offer {
	known := slices.Concat(o.commands, o.prompts)
	out := make([]offer, len(known))
	for i, one := range known {
		name := spelled(one.ID, known)
		out[i] = offer{
			name: name, label: strings.TrimSpace(commandMark + name + " " + one.Hint),
			detail: cmp.Or(one.Problem, one.Description), problem: one.Problem != "",
		}
	}
	return out
}

func (o *offers) ofFiles() []offer {
	out := make([]offer, len(o.files))
	for i, path := range o.files {
		out[i] = offer{name: path, label: path}
	}
	return out
}

func (o *offers) show(some []offer) {
	o.shows = len(some) > 0
	o.root.SetVisible(o.shows)
	if !o.shows {
		return
	}
	items := make([]widget.CommandItem, len(some))
	for i, one := range some {
		items[i] = widget.CommandItem{Label: one.label, Disabled: one.problem, OnSelect: func() { o.become(one) }}
		if one.detail != "" {
			detail := o.w.c.label(styling.Caption, one.detail, css.Caption, css.DimLabel)
			detail.SetEllipsize(widget.EllipsizeEnd)
			detail.SetMaxWidthChars(detailChars)
			items[i].Trailing = detail
		}
	}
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
func (o *offers) become(one offer) {
	f := o.w.field
	o.taking = true
	for {
		line, col := f.CursorPos()
		if line != o.at.line || col <= o.at.from {
			break
		}
		f.Backspace()
	}
	f.Insert(o.at.mark + one.name + " ")
	o.taking = false
	o.at = word{}
	o.show(nil)
}

// read reads what a mark offers, again each time one is begun.
func (o *offers) read(mark string) {
	service, session := o.w.c.cfg.Service, o.w.shown.Session
	if mark == commandMark {
		readOffers(o, mark, func(ctx context.Context) ([]agentsapi.Command, error) {
			return service.Commands(ctx, session.Workspace)
		}, &o.commands)
		readOffers(o, agentsapi.CommandOfServer, func(ctx context.Context) ([]agentsapi.Command, error) { return service.Prompts(ctx, session.ID) }, &o.prompts)
		return
	}
	in := o.w.c.projects.of(session.Workspace)
	if in == nil {
		return
	}
	root := in.Root
	readOffers(o, mark, func(ctx context.Context) ([]string, error) { return filesOf(ctx, root) }, &o.files)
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

var errEnough = errors.New("enough files")

// filesOf are the files of the project at root by their paths in it, without
// those that git ignores.
func filesOf(ctx context.Context, root string) ([]string, error) {
	var out []string
	err := gitignore.Walk(ctx, root, gitignore.Tracked, func(path string) error {
		if len(out) == mostFiles {
			return errEnough
		}
		in, err := filepath.Rel(root, path)
		out = append(out, in)
		return err
	}, func(string) {})
	if errors.Is(err, errEnough) {
		err = nil
	}
	return out, err
}
