package editing

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/notes/internal/client/locale"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/notes/notestest"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

var now = time.Date(2026, 12, 15, 9, 30, 0, 0, time.UTC)

const note notesapi.ID = "note.md"

// window is a Place.
type window struct {
	focused  widget.Widget
	renamed  int
	followed []string
	// choosing counts how often an icon was asked for, and copied are the blocks
	// that links were copied to.
	choosing int
	copied   []string
	// toasted is what was told, and undo undoes the last of it.
	toasted []string
	undo    func()
}

func (w *window) Focus(on widget.Widget) error {
	w.focused = on
	return nil
}

func (w *window) Renamed() { w.renamed++ }

func (w *window) Follow(l richtext.Link, from notesapi.ID) {
	w.followed = append(w.followed, string(from)+" "+l.String())
}

func (w *window) ChooseIcon(widget.Boundser) { w.choosing++ }

func (w *window) CopyBlockLink(text string) { w.copied = append(w.copied, text) }

func (w *window) Toast(text string, undo func()) {
	w.toasted, w.undo = append(w.toasted, text), undo
}

type timer struct {
	fn      func()
	stopped bool
}

// harness is a service of notes and a desk on it. What the desk has run beside
// it runs at once, or, while held, once letGo runs it.
type harness struct {
	*notestest.Notes
	t       *testing.T
	desk    *Desk
	logged  logtest.Log
	timers  []*timer
	held    bool
	waiting []func()
	// ended is that the loop is no more, which runs nothing it is given.
	ended bool
	// refused fails every write.
	refused error
}

func (h *harness) Invoke(fn func()) {
	if !h.ended {
		fn()
	}
}

func (h *harness) Spawn(fn func()) {
	if h.held {
		h.waiting = append(h.waiting, fn)
		return
	}
	fn()
}

func (h *harness) letGo() {
	h.held = false
	for _, fn := range h.waiting {
		fn()
	}
	h.waiting = nil
}

func (h *harness) After(_ time.Duration, fn func()) func() {
	t := &timer{fn: fn}
	h.timers = append(h.timers, t)
	return func() { t.stopped = true }
}

// rest has the time that edits rest go by, and reports how many saves waited
// for it.
func (h *harness) rest() int {
	timers, ran := h.timers, 0
	h.timers = nil
	for _, t := range timers {
		if !t.stopped {
			t.fn()
			ran++
		}
	}
	return ran
}

func (h *harness) Home(context.Context) (string, error) { return h.Dir, nil }

func (h *harness) Write(ctx context.Context, id notesapi.ID, from, to []byte) (notesapi.Written, error) {
	if h.refused != nil {
		return notesapi.Written{}, h.refused
	}
	return h.Notes.Write(ctx, id, from, to)
}

func (h *harness) Create(ctx context.Context, folder string, text []byte) (notesapi.Created, error) {
	if h.refused != nil {
		return notesapi.Created{}, h.refused
	}
	return h.Notes.Create(ctx, folder, text)
}

// signals has the desk follow the notes as the service's signals do.
type signals struct{ h *harness }

func (s signals) Notes(e notesapi.NotesEvent) {
	if s.h.desk != nil {
		s.h.desk.Changed(e)
	}
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	font, err := render.NewFixtureTypeface()
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t}
	h.Notes = notestest.New(t, now, signals{h})
	h.desk = New(Config{
		Font: font, Scale: 1, Notes: h, Loop: h,
		Now: func() time.Time { return now }, ReadFile: os.ReadFile, Log: log.New(&h.logged, "", 0),
	})
	return h
}

// open has a note of text on the desk.
func (h *harness) open(text string) (*Note, *window) {
	h.t.Helper()
	h.Put(note, text)
	return h.opened(note)
}

func (h *harness) opened(id notesapi.ID) (*Note, *window) {
	h.t.Helper()
	w := &window{}
	var n *Note
	h.desk.Open(id, w, func(got *Note, err error) {
		if err != nil {
			h.t.Fatal(err)
		}
		n = got
	})
	return n, w
}

func (h *harness) holds(id notesapi.ID, want string) {
	h.t.Helper()
	if got, _ := h.Text(id); got != want {
		h.t.Errorf("%s holds %q, want %q", id, got, want)
	}
}

func (h *harness) all() []notesapi.Entry {
	h.t.Helper()
	all, err := h.List(h.t.Context(), notesapi.View{Kind: notesapi.All}, notesapi.Place{}, 100)
	if err != nil {
		h.t.Fatal(err)
	}
	return all
}

// typed replaces what the note shows.
func (n *Note) typed(text string) {
	n.Text.Revise(richtext.ReadMarkdown(text))
	n.changed()
}

func (n *Note) shows() string { return n.Text.Document().Markdown() }

func (n *Note) says(t *testing.T, key string) {
	t.Helper()
	if n.status.Visible() != (key != "") || key != "" && n.status.Text() != locale.T().Get(key) {
		t.Errorf("the note says %q, shown %t, want %q", n.status.Text(), n.status.Visible(), key)
	}
}

// What is done after an edit is saved cannot be overtaken by it.
func TestSettledWaitsForTheSavesOnTheirWay(t *testing.T) {
	h := newHarness(t)
	n, _ := h.open("one\n")
	ran := 0
	h.desk.Settled(func() { ran++ })
	if ran != 1 {
		t.Fatal("it waits for nothing")
	}
	h.held = true
	n.typed("two\n")
	h.desk.Settled(func() {
		ran++
		h.holds(note, "two\n")
	})
	if ran != 1 {
		t.Error("it did not wait for the save")
	}
	h.letGo()
	if ran != 2 {
		t.Errorf("it ran %d times", ran-1)
	}
}

func TestANoteThatIsGoneIsNotOpened(t *testing.T) {
	h := newHarness(t)
	h.desk.Open("gone.md", &window{}, func(n *Note, err error) {
		if n != nil || !errors.Is(err, notesapi.ErrNoSuchNote) {
			t.Errorf("opened %v, %v", n, err)
		}
	})
}

func TestANoteLookedAtIsNotWritten(t *testing.T) {
	const odd = "---\r\na: [b\r\n---\r\n*  x\r\n\r\n\r\n\xff <b>"
	h := newHarness(t)
	n, _ := h.open(odd)
	h.refused = errors.New("nothing is to be written")
	n.Close()
	if err := h.desk.Flush(t.Context()); err != nil || len(h.timers) != 0 {
		t.Errorf("a note that was only looked at is saved: %v", err)
	}
	h.holds(note, odd)
}

func TestEditsAreSavedOnceTheyRest(t *testing.T) {
	h := newHarness(t)
	n, w := h.open("draft\n")
	n.Text.SetCaret(len("draft"))
	n.Text.Insert(" more")
	n.Text.Insert(" text")
	h.holds(note, "draft\n")
	if ran := h.rest(); ran != 1 {
		t.Fatalf("%d saves ran, want one for both edits", ran)
	}
	h.holds(note, "draft more text\n")
	if n.Title() != "draft more text" || w.renamed == 0 {
		t.Errorf("the note goes by %q, told %d times", n.Title(), w.renamed)
	}
	n.typed("# Renamed")
	n.Close()
	h.holds(note, "# Renamed")
	if h.rest() != 0 {
		t.Error("it is saved once more after it closed")
	}
}

func TestSaveDoesNotWaitForTheEditsToRest(t *testing.T) {
	h := newHarness(t)
	n, _ := h.open("one\n")
	n.typed("two\n")
	h.desk.Save()
	h.holds(note, "two\n")
	if h.rest() != 0 {
		t.Error("it is saved once more")
	}
}

func TestANewNoteIsMadeWithItsFirstEdit(t *testing.T) {
	h := newHarness(t)
	h.Put("work/old.md", "old\n")
	h.desk.Begin("work", "", &window{}).Close()
	h.desk.Begin("work", "# A template\n", &window{}).Close()
	if got := h.all(); len(got) != 1 {
		t.Fatalf("notes nobody wrote in were made: %v", got)
	}
	w := &window{}
	n := h.desk.Begin("work", "", w)
	if n.Folder() != "work" || n.ID() != "" {
		t.Errorf("it is %q in %q", n.ID(), n.Folder())
	}
	h.held = true
	n.typed("fi\n")
	h.rest()
	n.typed("first\n")
	h.letGo()
	h.rest()
	if n.ID().Folder() != "work" || w.renamed == 0 {
		t.Fatalf("it became %q, told %d times", n.ID(), w.renamed)
	}
	h.holds(n.ID(), "first\n")
	if got := h.all(); len(got) != 2 {
		t.Errorf("%d notes, want the one beside the new one", len(got))
	}
}

func TestANoteBegunInAFolderThatIsGoneIsMadeAmongAllNotes(t *testing.T) {
	h := newHarness(t)
	n := h.desk.Begin("gone", "", &window{})
	n.typed("first\n")
	h.rest()
	n.says(t, "")
	if n.ID() == "" || n.ID().Folder() != "" {
		t.Fatalf("it is %q", n.ID())
	}
	h.holds(n.ID(), "first\n")
}

func TestFlushSavesWhatWasTypedLast(t *testing.T) {
	const other notesapi.ID = "other.md"
	for name, c := range map[string]func(h *harness, n *Note){
		"an edit just made": func(*harness, *Note) {},
		"while a save is on its way": func(h *harness, n *Note) {
			h.held = true
			n.typed("half\n")
			n.save()
			n.typed("last\n")
		},
		"of a note that closed": func(h *harness, n *Note) {
			h.held = true
			n.Close()
		},
		"that could not be saved before": func(h *harness, n *Note) {
			h.refused = errors.New("away")
			n.Close()
			h.refused = nil
		},
		"beside another": func(h *harness, _ *Note) {
			h.Put(other, "b\n")
			n, _ := h.opened(other)
			n.typed("bb\n")
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			n, _ := h.open("one\n")
			n.typed("last\n")
			c(h, n)
			h.ended = true
			h.letGo()
			if err := h.desk.Flush(t.Context()); err != nil {
				t.Fatal(err)
			}
			h.holds(note, "last\n")
			if text, there := h.Text(other); there && text != "bb\n" {
				t.Errorf("the other note holds %q", text)
			}
		})
	}
}

func TestFlushMakesANoteThatWasJustBegun(t *testing.T) {
	h := newHarness(t)
	n := h.desk.Begin("", "", &window{})
	n.typed("quick\n")
	h.ended = true
	if err := h.desk.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := h.all(); len(got) != 1 || got[0].Title != "quick" {
		t.Errorf("there are %v", got)
	}
}

func TestFlushSaysWhatItCouldNotSave(t *testing.T) {
	h := newHarness(t)
	n, _ := h.open("one\n")
	n.typed("two\n")
	h.ended, h.refused = true, errors.New("away")
	if err := h.desk.Flush(t.Context()); !errors.Is(err, h.refused) {
		t.Errorf("flushed: %v", err)
	}
	h = newHarness(t)
	n, _ = h.open("one\n")
	n.typed("two\n")
	h.ended, h.held = true, true
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := h.desk.Flush(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("a service that does not answer: %v", err)
	}
}

func TestASaveThatFailsSaysSoAndIsTriedAgain(t *testing.T) {
	h := newHarness(t)
	n, _ := h.open("one\n")
	h.refused = errors.New("no such service")
	n.typed("two\n")
	h.rest()
	n.says(t, "notes-not-saved")
	n.Close()
	h.refused = nil
	h.rest()
	h.holds(note, "two\n")
	n.says(t, "")
}

func TestAnEditMadeElsewhereShowsBesideOneNotSaved(t *testing.T) {
	h := newHarness(t)
	n, _ := h.open("one\n\ntwo\n\nthree\n")
	n.typed("one\n\ntwo\n\nthree here\n")
	h.Put(note, "one there\n\ntwo\n\nthree\n")
	if got := n.shows(); got != "one there\n\ntwo\n\nthree here\n" {
		t.Errorf("the note shows %q, want both edits", got)
	}
	h.rest()
	h.holds(note, "one there\n\ntwo\n\nthree here\n")
	n.says(t, "")
}

func TestEditsOfTheSameLineAreBothKept(t *testing.T) {
	h := newHarness(t)
	n, w := h.open("one\n")
	n.typed("one here\n")
	h.Put(note, "one there\n")
	h.rest()
	n.says(t, "notes-both-kept")
	h.holds(note, "one there\n")
	if n.ID() == note || w.renamed == 0 {
		t.Fatalf("it goes on as %s, told %d times; want a note of its own", n.ID(), w.renamed)
	}
	h.holds(n.ID(), "one here\n")
	n.typed("one here still\n")
	h.rest()
	h.holds(note, "one there\n")
	h.holds(n.ID(), "one here still\n")
}

func TestANoteOpenTwiceShowsTheSame(t *testing.T) {
	h := newHarness(t)
	n, _ := h.open("one\n")
	beside, _ := h.opened(note)
	n.typed("two\n")
	h.rest()
	if beside.shows() != "two\n" {
		t.Errorf("the other shows %q", beside.shows())
	}
	beside.typed("three\n")
	h.rest()
	if n.shows() != "three\n" {
		t.Errorf("the first shows %q", n.shows())
	}
	h.holds(note, "three\n")
}

func TestANoteIsFollowedToAnotherFolder(t *testing.T) {
	h := newHarness(t)
	n, _ := h.open("one\n")
	h.Put("work/other.md", "other")
	if err := os.Rename(filepath.Join(h.Dir, string(note)), filepath.Join(h.Dir, "work", string(note))); err != nil {
		t.Fatal(err)
	}
	if err := h.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	n.typed("two\n")
	h.rest()
	h.holds("work/note.md", "two\n")
	if _, there := h.Text(note); there {
		t.Error("the note was made again where it was before")
	}
}

func TestANoteDeletedIsSaidSoAndAnEditBringsItBack(t *testing.T) {
	h := newHarness(t)
	n, _ := h.open("short-lived\n")
	if _, err := h.Delete(t.Context(), []notesapi.ID{note}); err != nil {
		t.Fatal(err)
	}
	n.says(t, "notes-gone")
	if _, there := h.Text(note); there {
		t.Fatal("the note was made again with no edit")
	}
	n.typed("typed on\n")
	h.rest()
	h.holds(note, "typed on\n")
	n.says(t, "")
}

func picture(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, 4, 3))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestAPastedPictureIsKeptBesideTheNote(t *testing.T) {
	h := newHarness(t)
	data := picture(t)
	for _, c := range []struct {
		name string
		note func() *Note
	}{
		{"one in a folder", func() *Note {
			h.Put("work/plan.md", "plan\n")
			n, _ := h.opened("work/plan.md")
			return n
		}},
		{"one just begun", func() *Note { return h.desk.Begin("", "", &window{}) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			n := c.note()
			n.pastePicture(mediatype.PNG, data)
			h.rest()
			n.says(t, "")
			const name = "picture-20261215-093000.png"
			if got := n.shows(); !strings.Contains(got, "]("+name+")") {
				t.Fatalf("the note is %q, want the picture in it", got)
			}
			h.holds(n.ID(), n.shows())
			got, err := os.ReadFile(filepath.Join(h.Dir, n.ID().Folder(), name))
			if err != nil || !bytes.Equal(got, data) {
				t.Errorf("beside the note are %d bytes, %v", len(got), err)
			}
		})
	}
}

func TestAPictureOfAnotherKindIsNotKept(t *testing.T) {
	h := newHarness(t)
	n, _ := h.open("one\n")
	n.pastePicture("image/x-odd", []byte("odd"))
	n.says(t, "notes-picture-not-kept")
	h.rest()
	h.holds(note, "one\n")
}

func TestFlushKeepsAPictureOnItsWay(t *testing.T) {
	h := newHarness(t)
	n, _ := h.open("one\n")
	h.held = true
	n.pastePicture(mediatype.PNG, picture(t))
	h.ended = true
	h.letGo()
	if err := h.desk.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	if text, _ := h.Text(note); !strings.Contains(text, "](picture-20261215-093000.png)") {
		t.Errorf("the note holds %q", text)
	}
}

func TestADroppedFileIsLinkedAndADroppedPictureShown(t *testing.T) {
	h := newHarness(t)
	n, w := h.open("")
	dir := t.TempDir()
	shot := filepath.Join(dir, "shot.PNG")
	if err := os.WriteFile(shot, picture(t), 0o600); err != nil {
		t.Fatal(err)
	}
	n.Root.Arrange(render.Rect{W: 400, H: 300})
	n.drop([]string{"/srv/the report.pdf", shot, filepath.Join(dir, "gone.png")}, widget.Point{X: 5, Y: 5})
	h.rest()
	got, _ := h.Text(note)
	for _, want := range []string{"[the report.pdf](file:///srv/the%20report.pdf)", "![shot](shot.PNG)"} {
		if !strings.Contains(got, want) {
			t.Errorf("the note holds %q, want %s", got, want)
		}
	}
	n.says(t, "notes-picture-not-kept")
	if w.focused != widget.Widget(n.Text) {
		t.Errorf("the keyboard is on %T", w.focused)
	}
}

func TestADroppedLinkIsWrittenWithItsTitle(t *testing.T) {
	h := newHarness(t)
	n, w := h.open("")
	n.Root.Arrange(render.Rect{W: 400, H: 300})
	pane := treetest.First[*dropPane](t, n.Root)
	if got := pane.DragEnter([]string{mediatype.URIList, mediatype.TitledLink}, widget.Point{}); got != mediatype.TitledLink {
		t.Fatalf("it takes %q", got)
	}
	pane.Drop(mediatype.TitledLink, transfer.EncodeLinks([]transfer.Link{
		{Title: "Dinner [on] Friday", Address: "lys:message/work/a@x"},
		{Title: "Ada Lovelace", Address: "lys:contact/b7/ada"},
		{Title: "Kernel"},
		{Title: "Harmless", Address: "javascript:alert(1)"},
		{Title: "the report.pdf", Address: "file:///srv/the%20report.pdf"},
	}), widget.Point{X: 5, Y: 5})
	h.rest()
	got, _ := h.Text(note)
	for _, want := range []string{"](lys:message/work/a@x)", "[Ada Lovelace](lys:contact/b7/ada)", "Dinner", "Kernel", "Harmless", "[the report.pdf](file:///srv/the%20report.pdf)"} {
		if !strings.Contains(got, want) {
			t.Errorf("the note holds %q, want %s", got, want)
		}
	}
	if strings.Contains(got, "javascript") {
		t.Errorf("the note links to what it may not open: %q", got)
	}
	if w.focused != widget.Widget(n.Text) {
		t.Errorf("the keyboard is on %T", w.focused)
	}
}

func TestALinkIsFollowedByTheWindow(t *testing.T) {
	h := newHarness(t)
	n, w := h.open("[a](b.md)\n")
	l, err := richtext.LinkTo("b.md")
	if err != nil {
		t.Fatal(err)
	}
	n.Text.OnOpenLink(l)
	if len(w.followed) != 1 || w.followed[0] != "note.md b.md" {
		t.Errorf("followed %q", w.followed)
	}
}

func TestFindingAndReplacingInANote(t *testing.T) {
	h := newHarness(t)
	n, w := h.open("tea and Tea and milk\n")
	n.Find.Open()
	if !n.Find.Visible() || n.Find.replace.Visible() || w.focused != widget.Widget(n.Find.Query) {
		t.Fatal("the bar is not there with the keyboard in it")
	}
	n.Find.Query.SetText("tea")
	if got := n.Find.count.Text(); !strings.Contains(got, "1") || !strings.Contains(got, "2") {
		t.Errorf("it counts %q", got)
	}
	n.Find.InterceptKey(n.Find.Query, widget.KeyEnter, 0)
	if picked, _ := n.Text.SelectedText(); picked != "Tea" {
		t.Errorf("Enter goes to %q", picked)
	}
	n.Find.OpenReplace()
	n.Find.With.SetText("coffee")
	n.Find.InterceptKey(n.Find.With, widget.KeyEnter, 0)
	h.rest()
	h.holds(note, "tea and coffee and milk\n")
	n.Find.Query.SetText("juice")
	if got := n.Find.count.Text(); got != locale.T().Get("notes-find-none") {
		t.Errorf("what is not there counts as %q", got)
	}
	if !n.Dismiss() || n.Find.Visible() || w.focused != widget.Widget(n.Text) {
		t.Error("it does not close back to the text")
	}
	if n.Dismiss() {
		t.Error("something else stood over the text")
	}
}
