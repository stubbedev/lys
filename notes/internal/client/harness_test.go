package client

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stubbedev/lys/calendar/quickadd"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/emoji"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/settingspage"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/remember"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/shell/windowtest"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/pagetitle"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/notes/internal/client/editing"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/notes/notestest"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

// now is a Tuesday.
var now = time.Date(2026, 12, 15, 9, 30, 0, 0, time.UTC)

// served is a service of notes as the bus has it, which refuses what it is told
// to.
type served struct {
	*notestest.Notes
	// refused fails every change and every list.
	refused error
	// created is run once a note is made and before that is answered.
	created func()
}

func (s *served) Home(context.Context) (string, error) { return s.Dir, nil }

func (s *served) List(ctx context.Context, v notesapi.View, after notesapi.Place, limit uint32) ([]notesapi.Entry, error) {
	if s.refused != nil {
		return nil, s.refused
	}
	return s.Notes.List(ctx, v, after, limit)
}

func (s *served) Find(ctx context.Context, words string, limit uint32) (notesapi.Found, error) {
	if s.refused != nil {
		return notesapi.Found{}, s.refused
	}
	return s.Notes.Find(ctx, words, limit)
}

func (s *served) Create(ctx context.Context, folder string, text []byte) (notesapi.Created, error) {
	made, err := s.Notes.Create(ctx, folder, text)
	if s.created != nil {
		s.created()
	}
	return made, err
}

func (s *served) Delete(ctx context.Context, ids []notesapi.ID) (notesapi.Token, error) {
	if s.refused != nil {
		return "", s.refused
	}
	return s.Notes.Delete(ctx, ids)
}

// written puts the file of a note there as it was some time ago.
func (s *served) written(t *testing.T, id notesapi.ID, text string, ago time.Duration) {
	t.Helper()
	at := filepath.Join(s.Dir, string(id))
	if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(at, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(at, now.Add(-ago), now.Add(-ago)); err != nil {
		t.Fatal(err)
	}
	if err := s.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
}

// file puts a file that is no note there.
func (s *served) file(t *testing.T, name string, perm os.FileMode) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(s.Dir, name), []byte("%PDF-"), perm); err != nil {
		t.Fatal(err)
	}
}

// harness is the client in a window over a real service.
type harness struct {
	*windowtest.Host
	t       *testing.T
	c       *Client
	desk    *editing.Desk
	notes   *served
	surface *windowtest.Surface
	logged  *logtest.Log
	// small are the notes that were shown in a window of their own.
	small []notesapi.ID
	// pages are those of the web that were asked for their title.
	pages []string
	// settings are the settings that were opened.
	settings []settingspage.Setting
	// inFiles are the files that were shown in the file manager.
	inFiles []string
}

func (hs *harness) OpenSetting(s settingspage.Setting) {
	hs.Needs("OpenSetting")
	hs.settings = append(hs.settings, s)
}

func (hs *harness) ShowInFiles(path string) {
	hs.Needs("ShowInFiles")
	hs.inFiles = append(hs.inFiles, path)
}

func (hs *harness) Small(id notesapi.ID) {
	hs.Needs("Small")
	hs.small = append(hs.small, id)
}

// pageTitle tells the title of a page there is one of.
func (hs *harness) pageTitle(_ context.Context, address string) (string, error) {
	hs.Run(func() { hs.pages = append(hs.pages, address) })
	if address == soupPage {
		return "Leek soup", nil
	}
	return "", pagetitle.ErrNone
}

// soupPage is the one page of the web that has a title.
const soupPage = "https://example.org/soup"

// signals has the client follow the notes as the service's signals do.
type signals struct{ hs *harness }

func (s signals) Notes(e notesapi.NotesEvent) {
	if hs := s.hs; hs.c != nil {
		hs.Invoke(func() {
			hs.desk.Changed(e)
			hs.c.Changed()
		})
	}
}

type setup struct {
	style  func(*config.StylingConfig)
	memory Remembered
	// calendar and people are nil where there are none.
	calendar editing.Calendar
	people   editing.People
	// faces are what text is drawn in, those of treetest for none.
	faces widget.VariantFunc
}

func newHarness(t *testing.T, fill func(*served), s setup) *harness {
	t.Helper()
	treetest.Monospace(t)
	conf := config.Defaults()
	conf.Animations.Enabled = false
	if s.style != nil {
		s.style(&conf.Styling)
	}
	if s.faces == nil {
		s.faces = treetest.Variants(t)
	}
	theme := apptheme.New(conf)
	hs := &harness{t: t, logged: &logtest.Log{}}
	hs.notes = &served{Notes: notestest.New(t, now, signals{hs})}
	fill(hs.notes)
	hs.Host = windowtest.New(t, theme.Sheet, func() {
		hs.c.Close()
		if err := hs.desk.Flush(context.Background()); err != nil {
			t.Error(err)
		}
	})
	memory := remember.In[Remembered](t.TempDir())
	if err := memory.Keep(s.memory); err != nil {
		t.Fatal(err)
	}
	look, clock, logger := widgets.Metrics{Font: s.faces(false, false), Scale: float64(conf.Styling.Scale)}, func() time.Time { return now }, log.New(hs.logged, "", 0)
	hs.Run(func() {
		hs.desk = editing.New(editing.Config{Metrics: look, Variants: s.faces, Notes: hs.notes, Loop: hs, Now: clock, ReadFile: os.ReadFile, PageTitle: hs.pageTitle, Calendar: s.calendar, People: s.people, Reader: quickadd.For("en"), Log: logger})
		hs.c = New(Config{
			Metrics: look, Host: hs, Service: hs.notes, Desk: hs.desk, Sheet: theme.Sheet, KeySym: treetest.KeySym,
			Zone: time.UTC, Now: clock, ReadFile: os.ReadFile, WriteFile: writeFile, MakeFolder: makeFolder, Paper: app.PaperA4, OnPaper: theme.OnPaper, IsProgram: mime.Load(nil).IsProgram, Emoji: fewEmoji, Log: logger, Memory: memory,
		})
	})
	hs.surface = hs.Surface(hs.c.Root())
	hs.Open()
	hs.Use()
	hs.Do(hs.c.Start)
	return hs
}

// fewEmoji are those a note can have as its icon.
func fewEmoji() []emoji.Emoji {
	return []emoji.Emoji{{Glyph: "🚀", Name: "rocket", Keywords: []string{"launch"}}, {Glyph: "🍞", Name: "bread", Keywords: []string{"toast"}}}
}

// lay lays the window out at a size.
func (hs *harness) lay(w, h int) {
	hs.t.Helper()
	hs.Do(func() { widget.ArrangeOwn(hs.c.Root(), render.Rect{W: w, H: h}) })
}

// key presses sym with the keyboard where the client put it.
func (hs *harness) key(sym xkb.Keysym, mods app.Mods) {
	hs.t.Helper()
	hs.Key(hs.c.Root(), hs.Focused, hs.c.OnKey(), sym, mods)
}

// listed are the titles in the list.
func (hs *harness) listed() (out []string) {
	hs.Run(func() {
		for _, e := range hs.c.list.rows.All() {
			out = append(out, e.Title)
		}
	})
	return out
}

func (hs *harness) shows(want string) {
	hs.t.Helper()
	hs.Run(func() {
		got := "nothing"
		if hs.c.page.note != nil {
			got = hs.c.page.note.Text.Document().Markdown()
		}
		if got != want {
			hs.t.Errorf("the page shows %q, want %q", got, want)
		}
	})
}

func (hs *harness) lists(want ...string) {
	hs.t.Helper()
	if got := hs.listed(); fmt.Sprint(got) != fmt.Sprint(want) {
		hs.t.Errorf("the list has %q, want %q", got, want)
	}
}

// types puts text where the caret is and has the time go by that it rests.
func (hs *harness) types(text string) {
	hs.t.Helper()
	hs.Do(func() { hs.c.page.note.Text.Insert(text) })
}

// searches types text in the search and has the time go by that it rests.
func (hs *harness) searches(text string) {
	hs.t.Helper()
	hs.Do(func() {
		s := hs.c.list.search
		s.SetText(text)
		s.OnSearchChanged(text)
	})
}

// three are notes of a folder, a tag, and a pin.
func three(t *testing.T) func(*served) {
	return func(s *served) {
		s.written(t, "bread.md", "# Bread\n\nflour, water and #salt\n", 50*time.Hour)
		s.written(t, "work/plan.md", "# Plan\n\nship it\n", time.Hour)
		s.written(t, "tea.md", "---\npinned: true\n---\n# Tea\n\ngreen\n", time.Hour/2)
	}
}

// photo is a picture of w by h with something to tell it by.
func photo(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.NRGBA{0x6a, 0x9f, 0xb5, 0xff}), image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(0, 2*h/3, w, h), image.NewUniform(color.NRGBA{0x5b, 0x7d, 0x4a, 0xff}), image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(2*w/3, h/8, 5*w/6, h/3), image.NewUniform(color.NRGBA{0xf2, 0xd1, 0x6b, 0xff}), image.Point{}, draw.Src)
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
