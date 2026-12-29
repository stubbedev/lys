package client

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

// mapped is a small window that is open; Close runs its OnClosed, as a
// toplevel's does, and it comes to the front unless kept says why not.
type mapped struct {
	cfg     app.WindowConfig
	title   string
	focused widget.Widget
	tokens  []string
	kept    error
	closed  bool
}

func (m *mapped) Close() {
	if !m.closed {
		m.closed = true
		m.cfg.OnClosed()
	}
}

func (m *mapped) SetTitle(title string) { m.title = title }

func (m *mapped) SetFocus(w widget.Widget) error {
	m.focused = w
	return nil
}

func (m *mapped) RequestActivationToken(done func(string, error)) { done("own", m.kept) }

func (m *mapped) Activate(token string) { m.tokens = append(m.tokens, token) }

// smalls are the small windows of a harness.
type smalls struct {
	*SmallWindows
	hs       *harness
	mapped   []*mapped
	followed []string
	// unmapped is why no window opens, nil where they do.
	unmapped error
}

func newSmalls(t *testing.T) *smalls {
	t.Helper()
	s := &smalls{hs: newHarness(t, three(t), setup{})}
	s.SmallWindows = NewSmallWindows(SmallConfig{
		Desk: s.hs.desk, Sheet: s.hs.c.cfg.Sheet, KeySym: treetest.KeySym,
		Open: func(cfg app.WindowConfig) (Window, error) {
			if s.unmapped != nil {
				return nil, s.unmapped
			}
			m := &mapped{cfg: cfg, title: cfg.Title}
			s.mapped = append(s.mapped, m)
			return m, nil
		},
		Toast:  s.hs.Toast,
		Follow: func(l richtext.Link, from notesapi.ID) { s.followed = append(s.followed, string(from)+" "+l.String()) },
	})
	return s
}

func (s *smalls) show(id notesapi.ID, token string) error {
	s.hs.t.Helper()
	got := errors.New("it was never answered")
	s.hs.Do(func() { s.Show(id, token, func(err error) { got = err }) })
	return got
}

func (s *smalls) shown(id notesapi.ID) (*mapped, *small) {
	s.hs.t.Helper()
	if err := s.show(id, ""); err != nil {
		s.hs.t.Fatal(err)
	}
	return s.mapped[len(s.mapped)-1], s.of(id)
}

func escape(m *mapped) bool { return m.cfg.KeyCapture(app.Accel{Sym: xkb.KeyEscape}) }

func TestANoteOpensInASmallWindowOfItsOwn(t *testing.T) {
	s := newSmalls(t)
	m, w := s.shown("bread.md")
	if m.cfg.AppID != wmipc.NoteAppID || m.title != "Bread" || m.focused != widget.Widget(w.note.Text) {
		t.Errorf("it is %q titled %q with the keyboard on %T", m.cfg.AppID, m.title, m.focused)
	}
	if err := s.show("gone.md", ""); !errors.Is(err, notesapi.ErrNoSuchNote) || len(s.mapped) != 1 {
		t.Errorf("a note that is gone: %v, %d windows", err, len(s.mapped))
	}
	s.unmapped = errors.New("no compositor")
	if err := s.show("tea.md", ""); !errors.Is(err, s.unmapped) || s.of("tea.md") != nil {
		t.Errorf("a window that does not open: %v", err)
	}
}

func TestASmallWindowThatIsOpenComesToTheFront(t *testing.T) {
	s := newSmalls(t)
	m, _ := s.shown("bread.md")
	if err := errors.Join(s.show("bread.md", ""), s.show("bread.md", "given")); err != nil {
		t.Fatal(err)
	}
	if len(s.mapped) != 1 || !slices.Equal(m.tokens, []string{"own", "given"}) {
		t.Errorf("%d windows, activated with %q", len(s.mapped), m.tokens)
	}
	m.kept = app.ErrActivationUnavailable
	if err := s.show("bread.md", ""); !errors.Is(err, app.ErrActivationUnavailable) {
		t.Errorf("one that cannot: %v", err)
	}
}

func TestANoteAskedForTwiceHasOneSmallWindow(t *testing.T) {
	s := newSmalls(t)
	answered := 0
	s.hs.Do(func() {
		for range 2 {
			s.Show("bread.md", "", func(err error) {
				if err == nil {
					answered++
				}
			})
		}
	})
	if len(s.mapped) != 1 || answered != 2 {
		t.Errorf("%d windows for %d answers", len(s.mapped), answered)
	}
}

func TestAQuickNoteIsAnOrdinaryNote(t *testing.T) {
	s := newSmalls(t)
	s.hs.Do(func() {
		if err := s.Write("given"); err != nil {
			t.Fatal(err)
		}
	})
	m := s.mapped[0]
	if !slices.Equal(m.tokens, []string{"given"}) {
		t.Errorf("activated with %q", m.tokens)
	}
	s.hs.Do(func() { s.open[0].note.Text.Insert("Call the bank") })
	s.hs.lists("Call the bank", "Tea", "Plan", "Bread")
	if m.title != "Call the bank" {
		t.Errorf("it is titled %q", m.title)
	}
	s.hs.Do(func() {
		if err := s.Write(""); err != nil {
			t.Fatal(err)
		}
		escape(s.mapped[1])
	})
	s.hs.lists("Call the bank", "Tea", "Plan", "Bread")
}

func TestAnEditInASmallWindowIsSavedAsItIsLeft(t *testing.T) {
	for name, leave := range map[string]func(m *mapped){
		"by the keyboard": func(m *mapped) { m.cfg.OnKeyboardLeft() },
		"by Escape":       func(m *mapped) { escape(m) },
		"for good":        func(m *mapped) { m.Close() },
	} {
		t.Run(name, func(t *testing.T) {
			s := newSmalls(t)
			m, w := s.shown("bread.md")
			s.hs.Hold()
			s.hs.Do(func() { w.note.Text.Insert("Rye ") })
			s.hs.Do(func() { leave(m) })
			if text, _ := s.hs.notes.Text("bread.md"); !strings.Contains(text, "Rye Bread") {
				t.Errorf("the file holds %q", text)
			}
		})
	}
}

func TestEscapeClosesWhatStandsOverTheTextFirst(t *testing.T) {
	s := newSmalls(t)
	m, w := s.shown("bread.md")
	s.hs.Surface(m.cfg.Root)
	s.hs.Key(m.cfg.Root, w.note.Text, m.cfg.OnKey, 'f', app.ModCtrl)
	if !w.note.Find.Visible() {
		t.Fatal("Ctrl+F does not search")
	}
	s.hs.Do(func() { escape(m) })
	if w.note.Find.Visible() || m.closed {
		t.Fatal("Escape did not close the search alone")
	}
	s.hs.Do(func() {
		r := &widget.Router{Root: m.cfg.Root}
		if err := r.SetFocus(w.note.Text); err != nil {
			t.Fatal(err)
		}
		w.note.Text.SetCaret(0)
		widget.ArrangeOwn(m.cfg.Root, render.Rect{W: smallWidth, H: smallHeight})
		r.Type('/')
		escape(m)
	})
	if m.closed {
		t.Fatal("Escape closed the window under a menu")
	}
	for _, a := range []app.Accel{{Sym: 'b', Mods: app.ModCtrl}, {Sym: xkb.KeyEscape, Mods: app.ModCtrl}} {
		if m.cfg.KeyCapture(a) {
			t.Errorf("the window took %v from its text", a)
		}
	}
	s.hs.Do(func() { escape(m) })
	if !m.closed || s.of("bread.md") != nil {
		t.Error("Escape did not close the window")
	}
}

func TestALinkInASmallWindowIsFollowed(t *testing.T) {
	s := newSmalls(t)
	_, w := s.shown("bread.md")
	l, err := richtext.LinkTo("tea.md")
	if err != nil {
		t.Fatal(err)
	}
	s.hs.Do(func() { w.note.Text.OnOpenLink(l) })
	if !slices.Equal(s.followed, []string{"bread.md tea.md"}) {
		t.Errorf("followed %q", s.followed)
	}
}
