package client

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/notes/internal/client/locale"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

const (
	planFirst  = "# Weekend at the lake\n\nAsk Ana about the tent. The ferry leaves at nine, and the boots are in the cellar.\n"
	planSecond = "# Weekend at the lake\n\nAsk Ana about the tent. The ferry leaves at ten, and the boots are in the cellar.\n"
	planThird  = "# Weekend at the lake\n\nAna brings the tent. The ferry leaves at ten, and the boots are in the cellar.\n\n- [ ] Buy the tickets\n- [ ] Air the sleeping bags\n"
	planNow    = "# Weekend at the lake\n\nAna brings the big tent. The ferry leaves at ten, and the boots are in the cellar.\n\n- [ ] Buy the tickets\n- [x] Air the sleeping bags\n"
)

// planned is a note that was written on three days.
func planned(t *testing.T) func(*served) {
	return func(s *served) {
		s.written(t, "plan.md", planFirst, 50*time.Hour)
		file, at := filepath.Join(s.Dir, "plan.md"), s.Now
		for _, w := range []struct {
			from, to string
			ago      time.Duration
		}{{planFirst, planSecond, 26 * time.Hour}, {planSecond, planThird, 25 * time.Hour}, {planThird, planNow, time.Hour}} {
			s.Now = at.Add(-w.ago)
			if _, err := s.Write(t.Context(), "plan.md", []byte(w.from), []byte(w.to)); err != nil {
				t.Fatal(err)
			}
			if err := os.Chtimes(file, s.Now, s.Now); err != nil {
				t.Fatal(err)
			}
		}
		s.Now = at
		if err := s.Refresh(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
}

// marked is what the text on show has as added and as removed.
func (hs *harness) marked() (added, removed string) {
	var parts [3][]string
	hs.Run(func() {
		doc := hs.c.page.versions.text.Document()
		for i := range doc.Len() {
			for _, s := range doc.Block(i).Spans {
				parts[s.Style.Change] = append(parts[s.Style.Change], s.Text)
			}
		}
	})
	return strings.Join(parts[richtext.Added], "|"), strings.Join(parts[richtext.Removed], "|")
}

// history opens the history of the note.
func (hs *harness) history() *versions {
	hs.t.Helper()
	hs.Do(hs.c.showVersions)
	hs.Settle()
	if hs.c.page.versions == nil {
		hs.t.Fatalf("the history is not on show: %+v", hs.Offers)
	}
	return hs.c.page.versions
}

func TestTheHistoryListsVersionsByDay(t *testing.T) {
	hs := newHarness(t, planned(t), setup{})
	v := hs.history()
	var got []string
	hs.Run(func() {
		for i, was := range v.all {
			got = append(got, strings.TrimSpace(strings.Join([]string{v.dayOf(i), v.name(was), v.change(was)}, " ")))
		}
	})
	t0 := func(ago time.Duration) string { return shelllocale.Desktop().Time(now.Add(-ago)) }
	changed := func(n int64) string { return locale.T().Get("notes-version-changed", i18n.Int("count", n)) }
	want := []string{
		"Now " + changed(2),
		"Monday " + t0(25*time.Hour) + " " + changed(9),
		t0(26*time.Hour) + " " + changed(1),
		"Sunday " + t0(50*time.Hour) + " First version",
	}
	if !slices.Equal(got, want) {
		t.Errorf("the history lists\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestAVersionShowsWhatItChanged(t *testing.T) {
	hs := newHarness(t, planned(t), setup{})
	hs.Do(hs.c.focusNote)
	hs.key('h', app.ModCtrl|app.ModShift)
	hs.Settle()
	v := hs.c.page.versions
	if v == nil || hs.Focused != widget.Widget(v.list) {
		t.Fatalf("the history is %v, the keyboard in %T", v, hs.Focused)
	}
	for _, want := range []struct {
		added, removed string
		restores       bool
	}{
		{"big |Air the sleeping bags", "Air the sleeping bags", false},
		{"brings|Buy the tickets|Air the sleeping bags", "Ask |about", true},
		{"ten", "nine", true},
		{"", "", true},
	} {
		if added, removed := hs.marked(); added != want.added || removed != want.removed {
			t.Errorf("it shows %q added and %q removed, want %q and %q", added, removed, want.added, want.removed)
		}
		if got := v.restore.Visible(); got != want.restores {
			t.Errorf("a version with %q can be restored: %v", want.added, got)
		}
		hs.key(xkb.KeyDown, 0)
		hs.Settle()
	}
	hs.Named("the history", hs.c.page.root)
}

func TestTheChangesOfAVersionAreHidden(t *testing.T) {
	hs := newHarness(t, planned(t), setup{})
	v := hs.history()
	hs.Do(func() { v.list.Select(1) })
	hs.Do(v.changes.Toggle)
	hs.Settle()
	if added, removed := hs.marked(); added+removed != "" || v.text.Document().Markdown() != planThird {
		t.Errorf("it marks %q and %q in %q", added, removed, v.text.Document().Markdown())
	}
	hs.Do(v.changes.Toggle)
	hs.Settle()
	if added, _ := hs.marked(); added == "" {
		t.Error("the changes do not come back")
	}
}

func TestAVersionIsOnlyRead(t *testing.T) {
	hs := newHarness(t, planned(t), setup{})
	v := hs.history()
	hs.Do(func() { v.changes.Toggle() })
	hs.Settle()
	hs.Do(func() {
		v.text.Insert("no")
		v.text.Delete()
	})
	if got := v.text.Document().Markdown(); got != planNow {
		t.Errorf("the version holds %q", got)
	}
}

func TestAVersionIsRestored(t *testing.T) {
	hs := newHarness(t, planned(t), setup{})
	v := hs.history()
	hs.Do(func() { v.list.Select(3) })
	hs.Settle()
	hs.Do(func() { v.restore.OnClick() })
	hs.Settle()
	hs.shows(planFirst)
	if hs.c.page.versions != nil || !hs.c.page.bar.Visible() {
		t.Error("the history is still on show")
	}
	hs.Do(hs.Said().Do)
	hs.Settle()
	hs.shows(planNow)
}

func TestTheNoteAsItIsNowIsNotRestored(t *testing.T) {
	hs := newHarness(t, planned(t), setup{})
	v := hs.history()
	hs.Do(v.putBack)
	hs.Settle()
	if hs.c.page.versions != v || len(hs.Offers) != 0 {
		t.Errorf("it says %+v", hs.Offers)
	}
}

func TestANarrowHistoryIsPickedFromAMenu(t *testing.T) {
	hs := newHarness(t, planned(t), setup{})
	hs.lay(420, 700)
	hs.Do(func() { hs.c.Open("plan.md") })
	v := hs.history()
	hs.lay(420, 700)
	if !v.pick.Visible() || v.title.Visible() {
		t.Fatal("there is no menu of the versions")
	}
	hs.Do(func() { v.pick.OnClick() })
	var picked []widget.MenuItem
	hs.Run(func() {
		for _, it := range hs.surface.Menu {
			if it.Kind == widget.ItemRadio {
				picked = append(picked, it)
			}
		}
	})
	if len(picked) != 4 || !picked[0].Checked {
		t.Fatalf("the menu has %+v", picked)
	}
	hs.Do(picked[2].OnClick)
	hs.Settle()
	if added, removed := hs.marked(); added != "ten" || removed != "nine" {
		t.Errorf("it shows %q added and %q removed", added, removed)
	}
	if !v.marks.Visible() || v.marks.TooltipText() == "" {
		t.Error("nothing hides the changes")
	}
	hs.Do(func() { v.marks.OnClick() })
	hs.Settle()
	if added, removed := hs.marked(); added+removed != "" || v.changes.On() {
		t.Errorf("hidden it still marks %q and %q", added, removed)
	}
	hs.lay(windowWidth, windowHeight)
	if v.pick.Visible() || v.marks.Visible() || !v.title.Visible() {
		t.Error("a wide window has the menu")
	}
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

func TestAVersionThatIsGoneIsNotShown(t *testing.T) {
	hs := newHarness(t, planned(t), setup{})
	v := hs.history()
	hs.Do(func() {
		v.all[2].ID = 99
		v.list.Select(2)
	})
	hs.Settle()
	if said := hs.Said(); said.Text != locale.T().Get("notes-version-gone") {
		t.Errorf("it says %q", said.Text)
	}
	hs.Do(v.putBack)
	hs.Settle()
	hs.shows(planNow)
}

func TestTheHistoryLaysOut(t *testing.T) {
	treetest.BundledIcons(t)
	inGerman(t)
	for i, w := range []int{windowWidth, 420} {
		hs := newHarness(t, planned(t), setup{style: looks[i].style})
		win := hs.Frames(hs.c.Root(), w, 700)
		hs.Do(func() { hs.c.Open("plan.md") })
		v := hs.history()
		hs.Do(func() { v.list.Select(1) })
		hs.Settle()
		win.Draw()
		win.Within("versions", hs.c.Root())
		win.Shot(goldens, fmt.Sprintf("versions-%s-%d", looks[i].name, w))
	}
}
