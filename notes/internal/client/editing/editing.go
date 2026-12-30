// Package editing has notes open to be edited: what is typed is saved without
// being asked for, and what others change shows beside it.
package editing

import (
	"context"
	"errors"
	"fmt"
	"log"
	"maps"
	"slices"
	"time"

	"github.com/stubbedev/lys/calendar/quickadd"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/backoff"
	"github.com/stubbedev/lys/lib/diff"
	"github.com/stubbedev/lys/lib/highlight"
	"github.com/stubbedev/lys/notes/digest"
	"github.com/stubbedev/lys/notes/internal/client/locale"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/ui/textscheme"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

const (
	// SaveDelay is how long the edits rest before they are saved.
	SaveDelay = 500 * time.Millisecond

	askTimeout = 30 * time.Second

	// lineWidth is how wide the text gets, at scale 1, in a window of any width,
	// and textMargin what the stylesheet leaves free at either side of it, which
	// is less in a page narrower than roomyPage.
	lineWidth  = 700
	textMargin = 56
	roomyPage  = 480
)

func retry() backoff.Exponential {
	return backoff.Exponential{Initial: time.Second, Max: time.Minute}
}

const pictureNotKept = "notes-picture-not-kept"

// untilEdited are said until the next edit, whatever is saved meanwhile.
var untilEdited = []string{pictureNotKept, titleNotFound, todoNotAdded}

// Notes reads and changes the notes (notesapi.Client).
type Notes interface {
	Home(ctx context.Context) (string, error)
	List(ctx context.Context, v notesapi.View, after notesapi.Place, limit uint32) ([]notesapi.Entry, error)
	Search(ctx context.Context, words string, limit uint32) ([]notesapi.Entry, error)
	LinksTo(ctx context.Context, id notesapi.ID, limit uint32) ([]notesapi.Entry, error)
	Read(ctx context.Context, id notesapi.ID) ([]byte, error)
	Create(ctx context.Context, folder string, text []byte) (notesapi.Created, error)
	Write(ctx context.Context, id notesapi.ID, from, to []byte) (notesapi.Written, error)
	Attach(ctx context.Context, id notesapi.ID, name string, data []byte) (string, error)
}

// Loop runs work beside the UI goroutine and functions on it. Once it has
// ended what it is told to Invoke is dropped.
type Loop interface {
	Invoke(fn func())
	Spawn(fn func())
	// After runs fn on the loop once d passed, unless stop ran first.
	After(d time.Duration, fn func()) (stop func())
}

// Config is what a Desk is made of.
type Config struct {
	widgets.Metrics
	// Variants are the bold and slanted faces of Font.
	Variants widget.VariantFunc
	Notes    Notes
	Loop     Loop
	Now      func() time.Time
	// ReadFile reads a picture that a note shows or that was dropped on one.
	ReadFile func(path string) ([]byte, error)
	// PageTitle asks a page of the web for its title.
	PageTitle func(ctx context.Context, address string) (string, error)
	// Calendar and People are nil where there are none, and Reader reads when
	// something is to be.
	Calendar Calendar
	People   People
	// Cards is nil where there are no people.
	Cards  Cards
	Reader quickadd.Reader
	Log    *log.Logger
}

// Desk has the notes that are open, any of them more than once. Its methods run
// on the loop goroutine.
type Desk struct {
	cfg  Config
	open []*Note
	// left are the notes that were closed with something still to save.
	left map[*Note]struct{}
	// keeping are the pictures on their way to the folder of their note.
	keeping map[chan kept]*Note
	// waiting are those of Settled.
	waiting []func()
}

// New is a desk without notes.
func New(cfg Config) *Desk {
	return &Desk{cfg: cfg, left: map[*Note]struct{}{}, keeping: map[chan kept]*Note{}}
}

// Place is the window a note is shown in.
type Place interface {
	Focus(w widget.Widget) error
	// Renamed tells that the title or the ID of the note is another one now.
	Renamed()
	// ChooseIcon has the icon of the note chosen at anchor.
	ChooseIcon(anchor widget.Boundser)
	// CopyBlockLink copies a link to the block of the note that begins with text.
	CopyBlockLink(text string)
	// Follow opens what a link in the note goes to.
	Follow(l richtext.Link, from notesapi.ID)
	// Toast tells of something that was done, and how to undo it.
	Toast(text string, undo func())
}

// Note is a note on the desk.
type Note struct {
	Text *widget.BlockEditor
	Link *widgets.LinkRow
	Find *FindBar
	// Root is the note as a window shows it, its text with what stands over and
	// under it.
	Root *widget.Box

	desk  *Desk
	head  head
	links links
	// front is what the note says of itself, which is not for the text.
	front string
	// id is "" until there is something to save of a note begun in folder.
	id     notesapi.ID
	folder string
	place  Place
	status *widget.Label
	// said is the key of what the note says, "" for nothing.
	said  string
	title string
	// saved is what the note holds, as far as the desk knows.
	saved []byte
	// stop disarms the save waiting for the edits to settle; nil while
	// none waits.
	stop func()
	// saving gets what became of the save on its way, nil while none is.
	saving chan saved
	// stale is that the note changed while one was.
	stale bool
	// failures is how many saves have failed since the last that did not.
	failures int
	closed   bool
	// offered are the texts that were offered as a todo.
	offered map[string]struct{}
	// born is what waits for the note to have an ID.
	born []func()
}

// saved is what became of a save of text.
type saved struct {
	text    []byte
	written notesapi.Written
	err     error
}

// ID is what the note is called now, "" for one begun without any text yet.
func (n *Note) ID() notesapi.ID { return n.id }

// Folder is the folder the note is in, "" for that of all notes.
func (n *Note) Folder() string {
	if n.id == "" {
		return n.folder
	}
	return n.id.Folder()
}

// Title is the note's name, or what a note without one goes by.
func (n *Note) Title() string { return n.title }

// ask runs question on a goroutine and then answered with what it gave on the
// loop.
func ask[T any](d *Desk, question func(context.Context) (T, error), answered func(T, error)) {
	d.cfg.Loop.Spawn(func() {
		ctx, cancel := context.WithTimeout(context.Background(), askTimeout)
		defer cancel()
		out, err := question(ctx)
		d.cfg.Loop.Invoke(func() { answered(out, err) })
	})
}

func (d *Desk) read(id notesapi.ID, answered func([]byte, error)) {
	ask(d, func(ctx context.Context) ([]byte, error) { return d.cfg.Notes.Read(ctx, id) }, answered)
}

// Open reads a note to be shown in place; opened gets it, or
// notesapi.ErrNoSuchNote for one that is gone.
func (d *Desk) Open(id notesapi.ID, place Place, opened func(*Note, error)) {
	d.read(id, func(text []byte, err error) {
		if err != nil {
			opened(nil, err)
			return
		}
		opened(d.lay(id, text, place), nil)
	})
}

// Begin is a new note in folder, "" for that of all notes, with text to begin
// with. It is not among the notes until that is edited.
func (d *Desk) Begin(folder, text string, place Place) *Note {
	n := d.lay("", []byte(text), place)
	n.folder = folder
	if text == "" {
		n.Text.SetDocument(richtext.New(richtext.Block{Kind: richtext.Heading1}, richtext.Block{}))
		n.disarm()
		n.saved = n.Markdown()
	}
	return n
}

// Markdown is all that the note holds.
func (n *Note) Markdown() []byte { return []byte(n.front + n.Text.Document().Markdown()) }

// NewText is an editor that shows Markdown as notes have it.
func NewText(m widgets.Metrics, variants widget.VariantFunc) *widget.BlockEditor {
	e := widget.NewBlockEditor(m.Face(styling.Body), 0)
	e.SetTags(tagged)
	e.SetVariants(variants)
	e.SetMarkdown(true)
	e.SetCode(widget.CodeLook{Lookup: highlight.Lookup, Scheme: textscheme.For, Languages: highlight.Languages()})
	return e
}

// textClass is the text of a note, written in or only read.
const textClass = "note-text"

func tagged(text string) []widget.RuneRange {
	tags := digest.Tags(text)
	out := make([]widget.RuneRange, len(tags))
	for i, at := range tags {
		out[i] = widget.RuneRange(at)
	}
	return out
}

// Reader is the note id once more, to read what it held, and what scrolls it.
func (d *Desk) Reader(id notesapi.ID, name string, follow func(richtext.Link)) (*widget.BlockEditor, widget.Widget) {
	e := NewText(d.cfg.Metrics, d.cfg.Variants)
	e.SetReadOnly(true)
	e.SetPage(widget.BlockPage{})
	e.SetWords(widgets.BlockWord)
	e.SetLinkIcons(func(l richtext.Link) *widget.Icon { return d.linkIcon(l, id) })
	e.SetAccessibleName(name)
	e.AddClass(textClass)
	e.OnPictureShown = func(p richtext.Picture) { d.showPicture(e, id, p) }
	e.OnOpenLink = follow
	return e, d.scrolled(e)
}

// narrowClass is on what scrolls the text where that has little room beside it.
const narrowClass = "narrow"

// scrolled is text in lines that are not too long to read.
func (d *Desk) scrolled(text widget.Widget) widget.Widget {
	scroll := widget.NewScroll(widget.NewClamp(d.cfg.Px(lineWidth+2*textMargin), text))
	scroll.VerticalOnly, scroll.FillX, scroll.FillY, scroll.ShowBars, scroll.Overlay = true, true, true, true, true
	bin := widget.NewBreakpointBin(scroll)
	bin.Add(widget.Breakpoint{Max: d.cfg.Px(roomyPage), Apply: func() { bin.AddClass(narrowClass) }, Unapply: func() { bin.RemoveClass(narrowClass) }})
	return bin
}

// lay puts a note that holds text on the desk.
func (d *Desk) lay(id notesapi.ID, text []byte, place Place) *Note {
	of := digest.NameOf(text)
	front, body := digest.Apart(string(text))
	n := &Note{desk: d, id: id, place: place, saved: text, front: front, title: Called(of.Title), offered: map[string]struct{}{}}
	n.Text = NewText(d.cfg.Metrics, d.cfg.Variants)
	n.Text.SetWords(widgets.BlockWord)
	n.Text.SetAbout(widgets.BlockAbout)
	n.Text.SetIcons(d.cfg.BlockIcon)
	n.Text.SetHandles(true)
	n.Text.SetPage(widget.BlockPage{Title: locale.T().Get("notes-untitled")})
	n.Text.SetPlaceholder(locale.T().Get("notes-write-here"))
	n.Text.OnCopyBlockLink = func(b richtext.Block) { n.place.CopyBlockLink(b.Text()) }
	n.Text.SetCompletions(n.Text.SlashCompletion(), widget.BlockCompletion{Trigger: noteTrigger, Find: n.offerNotes}, widget.BlockCompletion{Trigger: mentionTrigger, Find: n.offerMentions})
	n.Text.SetLinkIcons(func(l richtext.Link) *widget.Icon { return d.linkIcon(l, n.id) })
	n.Text.SetAccessibleName(locale.T().Get("notes-text"))
	n.Text.AddClass(textClass)
	n.Text.OnPictureShown = func(p richtext.Picture) { d.showPicture(n.Text, n.id, p) }
	n.Text.OnPastePicture = n.pastePicture
	n.Text.OnPasteLink = n.offerTitle
	n.Text.OnOpenLink = func(l richtext.Link) { n.place.Follow(l, n.id) }
	n.offerCards()
	n.Text.SetDocument(richtext.ReadMarkdown(body))
	n.Text.OnChanged = n.changed
	n.head = n.newHead()
	n.followPointer()
	n.showIcon(of.Icon)
	n.Link = widgets.NewLinkRow(d.cfg.Metrics, n.Text, n.focus)
	n.Text.OnAskLink = n.Link.Ask
	n.Find = newFindBar(d.cfg.Metrics, n.Text, n.focus)
	n.links = n.newLinks()
	scroll := d.scrolled(widget.NewBox(widget.Column, 0, 0).Append(n.head.root, false).Append(n.Text, true).Append(n.links.root, false))
	n.status = widget.NewLabel(d.cfg.Face(styling.Caption), "", 0)
	n.status.AddClass(css.Caption, css.Error, "note-status")
	n.status.SetWrap(true)
	n.status.SetVisible(false)
	n.Root = widget.NewBox(widget.Column, 0, 0)
	n.Root.AddClass("note")
	n.Root.Append(n.Find.Box, false)
	n.Root.Append(n.Link, false)
	pane := &dropPane{Box: widget.NewBox(widget.Column, 0, 0).Append(scroll, true)}
	pane.FileDrop = widgets.FileDrop{Mark: pane.Box, Class: "note-dropping", Dropped: n.drop, Linked: n.dropLinks}
	n.Root.Append(pane, true)
	n.Root.Append(n.status, false)
	d.open = append(d.open, n)
	n.readLinks()
	return n
}

type dropPane struct {
	*widget.Box
	widgets.FileDrop
}

func (n *Note) focus(w widget.Widget) {
	if err := n.place.Focus(w); err != nil {
		n.desk.cfg.Log.Printf("notes: move the keyboard focus: %v", err)
	}
}

// Dismiss closes what stands over the text, and reports whether anything did.
func (n *Note) Dismiss() bool {
	switch {
	case n.Link.Visible():
		n.Link.Close()
	case n.Find.Visible():
		n.Find.Close()
	default:
		return false
	}
	return true
}

// Changed has the notes follow those that changed.
func (d *Desk) Changed(e notesapi.NotesEvent) {
	for _, n := range d.open {
		for _, m := range e.Moved {
			if n.id == m.From {
				n.id = m.To
				n.place.Renamed()
			}
		}
		if slices.Contains(e.Notes, n.id) {
			n.reread()
		}
		n.readLinks()
	}
}

// Reread has every note looked at again, after changes may have been missed.
func (d *Desk) Reread() {
	for _, n := range d.open {
		n.reread()
		n.readLinks()
	}
}

// Save saves the edits that wait to be.
func (d *Desk) Save() {
	for _, n := range d.open {
		n.Save()
	}
}

// Settled saves the edits that wait to be, and runs then once no save is on its
// way.
func (d *Desk) Settled(then func()) {
	d.Save()
	d.waiting = append(d.waiting, then)
	d.settle()
}

func (d *Desk) settle() {
	onItsWay := func(n *Note) bool { return n.saving != nil }
	if slices.ContainsFunc(d.open, onItsWay) || slices.ContainsFunc(slices.Collect(maps.Keys(d.left)), onItsWay) {
		return
	}
	waiting := d.waiting
	d.waiting = nil
	for _, then := range waiting {
		then()
	}
}

// Flush closes the notes for good and saves what they have left to, until ctx
// ends. It runs once the loop has ended, on the goroutine that was the loop's.
func (d *Desk) Flush(ctx context.Context) error {
	for _, n := range slices.Clone(d.open) {
		n.Close()
	}
	for len(d.left)+len(d.keeping) > 0 {
		failed := d.flushPictures(ctx)
		for n := range d.left {
			n.save()
		}
		for n := range d.left {
			failed = errors.Join(failed, n.flush(ctx))
		}
		if failed != nil {
			return failed
		}
	}
	return nil
}

// Close saves what waits to be saved and takes the note off the desk.
func (n *Note) Close() {
	if n.closed {
		return
	}
	n.closed = true
	n.desk.open = slices.DeleteFunc(n.desk.open, func(o *Note) bool { return o == n })
	n.leave()
}

// leave saves what a note that is off the desk has left to.
func (n *Note) leave() {
	n.desk.left[n] = struct{}{}
	n.save()
}

func (n *Note) changed() {
	if n.closed {
		n.leave()
		return
	}
	if slices.Contains(untilEdited, n.said) {
		n.say("")
	}
	n.saveAfter(SaveDelay)
}

// saveAfter saves once d passed without another edit.
func (n *Note) saveAfter(d time.Duration) {
	n.disarm()
	n.stop = n.desk.cfg.Loop.After(d, n.save)
}

func (n *Note) disarm() {
	if n.stop != nil {
		n.stop()
		n.stop = nil
	}
}

// Save saves an edit that waits to be.
func (n *Note) Save() {
	if n.stop != nil {
		n.save()
	}
}

// save has lys-notes make the edits since the last save. One at a time is on
// its way.
func (n *Note) save() {
	n.disarm()
	from, to := n.saved, n.Markdown()
	if n.saving != nil {
		return
	}
	if string(from) == string(to) && len(n.born) == 0 {
		delete(n.desk.left, n)
		return
	}
	cfg, write, answer := n.desk.cfg, n.writing(from, to), make(chan saved, 1)
	n.saving = answer
	cfg.Loop.Spawn(func() {
		ctx, cancel := context.WithTimeout(context.Background(), askTimeout)
		defer cancel()
		w, err := write(ctx)
		answer <- saved{text: to, written: w, err: err}
		cfg.Loop.Invoke(func() {
			select {
			case s := <-answer:
				n.answered(s)
			default:
			}
		})
	})
}

// writing has lys-notes make an edit, or the note where there is none yet: in
// that of all notes once the folder it was begun in is gone.
func (n *Note) writing(from, to []byte) func(context.Context) (notesapi.Written, error) {
	notes, id, folder := n.desk.cfg.Notes, n.id, n.folder
	if id != "" {
		return func(ctx context.Context) (notesapi.Written, error) { return notes.Write(ctx, id, from, to) }
	}
	return func(ctx context.Context) (notesapi.Written, error) {
		made, err := notes.Create(ctx, folder, to)
		if errors.Is(err, notesapi.ErrNoSuchFolder) {
			made, err = notes.Create(ctx, "", to)
		}
		return notesapi.Written{ID: made.ID, Text: to}, err
	}
}

// answered goes on from what became of a save.
func (n *Note) answered(s saved) {
	defer n.desk.settle()
	n.saving = nil
	if s.err != nil {
		if n.failures++; n.failures == 1 {
			n.desk.cfg.Log.Printf("notes: save the note %s: %v", n.id, s.err)
		}
		n.say("notes-not-saved")
		n.saveAfter(retry().Delay(n.failures))
		return
	}
	n.failures = 0
	n.written(s.text, s.written)
	if n.stop == nil && !n.closed {
		n.offerTodo()
	}
}

// flush waits for the save on its way and for those it leaves to make.
func (n *Note) flush(ctx context.Context) error {
	for n.saving != nil {
		var err error
		select {
		case s := <-n.saving:
			n.answered(s)
			err = s.err
		case <-ctx.Done():
			err = ctx.Err()
		}
		if err != nil {
			return fmt.Errorf("save the note %s before its window goes: %w", n.id, err)
		}
	}
	return nil
}

// written goes on from what became of the edit to text.
func (n *Note) written(text []byte, w notesapi.Written) {
	if !slices.Contains(untilEdited, n.said) {
		n.say("")
	}
	renamed := n.id != w.ID
	n.id = w.ID
	if w.Beside != "" {
		n.say("notes-both-kept")
	}
	n.saved = text
	n.adopt(w.Text)
	n.retitle(w.Text, renamed)
	for _, do := range n.born {
		do()
	}
	n.born = nil
	if n.stale {
		n.stale = false
		n.reread()
	}
	if n.stop == nil {
		n.save()
	}
}

// retitle takes the title and the icon from text, and tells of it and of another
// ID.
func (n *Note) retitle(text []byte, renamed bool) {
	of := digest.NameOf(text)
	title := Called(of.Title)
	if of.Icon != n.head.shows {
		n.showIcon(of.Icon)
	}
	if (renamed || title != n.title) && !n.closed {
		n.title = title
		n.place.Renamed()
	}
}

// adopt takes in what the note holds, beside the edits that are not saved yet.
// Where they are of the same lines the note on the desk keeps its own, and
// saving them keeps both.
func (n *Note) adopt(holds []byte) {
	if string(holds) == string(n.saved) {
		return
	}
	ours := string(n.Markdown())
	merged, ok := diff.Merge(string(n.saved), ours, string(holds))
	if !ok {
		return
	}
	n.saved = holds
	front, body := digest.Apart(merged)
	n.front = front
	if body != n.Text.Document().Markdown() {
		n.Text.Revise(richtext.ReadMarkdown(body))
	}
}

// reread takes in what another program or window did to the note.
func (n *Note) reread() {
	if n.id == "" {
		return
	}
	if n.saving != nil {
		n.stale = true
		return
	}
	id := n.id
	n.desk.read(id, func(text []byte, err error) {
		switch {
		case n.closed || n.id != id:
		case n.saving != nil:
			n.stale = true
		case errors.Is(err, notesapi.ErrNoSuchNote):
			n.say("notes-gone")
		case err != nil:
			n.desk.cfg.Log.Printf("notes: read the note %s: %v", id, err)
		default:
			n.adopt(text)
			n.retitle(text, false)
		}
	})
}

// say says something under the text, nothing for "".
func (n *Note) say(key string) {
	n.said = key
	if key != "" {
		n.status.SetText(locale.T().Get(key))
	}
	n.status.SetVisible(key != "")
}
