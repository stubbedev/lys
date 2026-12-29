package client

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/diff"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/notes/internal/client/locale"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	planFirst  = "# Plan\n\nAsk Ana about the tent. The ferry leaves at nine, and the boots are in the cellar.\n"
	planSecond = "# Plan\n\nAsk Ana about the tent. The ferry leaves at ten, and the boots are in the cellar.\n"
	planNow    = "# Plan\n\nAna brings the tent. The ferry leaves at ten, and the boots are in the cellar.\n\n- [ ] Buy the tickets\n"
)

// planned is a note that was written three times, an hour apart.
func planned(t *testing.T) func(*served) {
	return func(s *served) {
		s.written(t, "plan.md", planFirst, 5*time.Hour)
		at := s.Now
		s.Now = at.Add(-2 * time.Hour)
		for _, w := range [][2]string{{planFirst, planSecond}, {planSecond, planNow}} {
			if _, err := s.Write(t.Context(), "plan.md", []byte(w[0]), []byte(w[1])); err != nil {
				t.Fatal(err)
			}
			s.Now = s.Now.Add(time.Hour)
		}
		s.Now = at
		file := filepath.Join(s.Dir, "plan.md")
		if err := os.Chtimes(file, now.Add(-time.Hour), now.Add(-time.Hour)); err != nil {
			t.Fatal(err)
		}
		if err := s.Refresh(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
}

func (hs *harness) removed() (out []string) {
	hs.Run(func() {
		d := hs.c.page.versions.diff.Text().Diff()
		for _, c := range d.Changes {
			out = append(out, d.Old[c.Old.From:c.Old.To]...)
		}
	})
	return out
}

func TestAVersionIsComparedAndRestored(t *testing.T) {
	hs := newHarness(t, planned(t), setup{})
	hs.Do(hs.c.focusNote)
	hs.key('h', app.ModCtrl|app.ModShift)
	hs.Settle()
	if hs.c.page.versions == nil || len(hs.c.page.versions.rows.All()) != 2 {
		t.Fatalf("the history is not on show: %+v", hs.Offers)
	}
	if hs.Focused != widget.Widget(hs.c.page.versions.list) {
		t.Errorf("the keyboard is in %T", hs.Focused)
	}
	if got, want := hs.removed(), []string{"Ask Ana about the tent. \n"}; !slices.Equal(got, want) {
		t.Errorf("since the last version %q went, want %q", got, want)
	}
	hs.key(xkb.KeyDown, 0)
	hs.Settle()
	if got := hs.removed(); len(got) != 2 {
		t.Errorf("since the first version %q went", got)
	}
	hs.Named("the history", hs.c.page.root)
	hs.Do(func() { hs.c.page.versions.restore.OnClick() })
	hs.Settle()
	hs.shows(planFirst)
	if hs.c.page.versions != nil {
		t.Error("the history is still on show")
	}
	hs.Do(hs.Said().Do)
	hs.Settle()
	hs.shows(planNow)
}

func TestTheHistoryClosesFromTheKeyboard(t *testing.T) {
	hs := newHarness(t, planned(t), setup{})
	for _, k := range []struct {
		sym  xkb.Keysym
		mods app.Mods
	}{{xkb.KeyEscape, 0}, {'h', app.ModCtrl | app.ModShift}} {
		hs.Do(hs.c.showVersions)
		hs.Settle()
		if hs.c.page.versions == nil {
			t.Fatal("the history is not on show")
		}
		hs.key(k.sym, k.mods)
		if hs.c.page.versions != nil || hs.Focused != widget.Widget(hs.c.page.note.Text) {
			t.Errorf("the history is %v and the keyboard in %T", hs.c.page.versions, hs.Focused)
		}
	}
	hs.shows(planNow)
}

func TestANoteWithoutVersionsSaysSo(t *testing.T) {
	hs := newHarness(t, three(t), setup{})
	hs.Do(hs.c.showVersions)
	hs.Settle()
	if said := hs.Said(); said.Text != locale.T().Get("notes-no-versions") || hs.c.page.versions != nil {
		t.Errorf("it says %+v", said)
	}
}

func TestAVersionThatIsGoneIsNotRestored(t *testing.T) {
	hs := newHarness(t, planned(t), setup{})
	hs.Do(hs.c.showVersions)
	hs.Settle()
	hs.Do(func() {
		hs.c.page.versions.rows.Reset([]notesapi.Version{{ID: 99}})
		hs.c.page.versions.list.Select(0)
	})
	hs.Settle()
	hs.Do(func() { hs.c.page.versions.putBack() })
	hs.Settle()
	if said := hs.Said(); said.Text != locale.T().Get("notes-version-gone") {
		t.Errorf("it says %q", said.Text)
	}
	hs.shows(planNow)
}

func TestTextIsSetApartForComparing(t *testing.T) {
	for text, want := range map[string]string{
		"":                             "",
		"One. Two! Three\n":            "One. \nTwo! \nThree\n",
		"1. First\n2. Second\n":        "1. First\n2. Second\n",
		"See p. 4 of v1.2.\nNext\n":    "See p. 4 of v1.2.\nNext\n",
		"    code stays\n\n\nas it is": "    code stays\n\n\nas it is",
		"aaaaaaaaaaaaaaaaaaa bbbbbbbbbbbbbbbbbbb ccccccccccccccccccc": "aaaaaaaaaaaaaaaaaaa bbbbbbbbbbbbbbbbbbb \nccccccccccccccccccc",
	} {
		if got := apart(text); got != want {
			t.Errorf("%q is set as %q, want %q", text, got, want)
		}
	}
	if d := diff.Lines(apart(planFirst), apart(planSecond)); len(d.Changes) != 1 {
		t.Errorf("one word changed and the lines differ in %d places", len(d.Changes))
	}
}

func TestTheHistoryLaysOut(t *testing.T) {
	treetest.BundledIcons(t)
	inGerman(t)
	for i, w := range []int{windowWidth, 420} {
		hs := newHarness(t, planned(t), setup{style: looks[i].style})
		win := hs.Frames(hs.c.Root(), w, 700)
		hs.Do(func() { hs.c.Open("plan.md") })
		hs.Do(hs.c.showVersions)
		hs.Settle()
		win.Draw()
		win.Within("versions", hs.c.Root())
		win.Shot(goldens, fmt.Sprintf("versions-%s-%d", looks[i].name, w))
	}
}
