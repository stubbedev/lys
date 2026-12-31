package client

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/i18n/i18ntest"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/settingspage"
	"github.com/stubbedev/lys/desktop/shell/panes"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/useraccount"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/urischeme"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/notes/internal/client/locale"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

func TestTheCataloguesAreComplete(t *testing.T) {
	i18ntest.CheckAssets(t, locale.Assets(), "notes-untitled")
}

func TestTheWindowOpensAtTheNoteChangedLast(t *testing.T) {
	hs := newHarness(t, three(t), setup{})
	hs.lists("Tea", "Plan", "Bread")
	hs.shows("# Tea\n\ngreen\n")
	if hs.Title != "Tea" {
		t.Errorf("the window is titled %q", hs.Title)
	}
	if hs.Focused != widget.Widget(hs.c.list.list) {
		t.Errorf("the keyboard is on %T", hs.Focused)
	}
}

func TestEveryPlaceListsItsNotes(t *testing.T) {
	hs := newHarness(t, three(t), setup{})
	for _, c := range []struct {
		place Place
		want  []string
	}{
		{Place{Kind: PlaceToday}, []string{"Tea", "Plan"}},
		{Place{Kind: PlacePinned}, []string{"Tea"}},
		{Place{Kind: PlaceFolder, Name: "work"}, []string{"Plan"}},
		{Place{Kind: PlaceTag, Name: "salt"}, []string{"Bread"}},
		{Place{}, []string{"Tea", "Plan", "Bread"}},
	} {
		hs.Do(func() {
			at, there := hs.c.side.Index(c.place)
			if !there {
				t.Fatalf("the sidebar has no %+v", c.place)
			}
			hs.c.side.List.Select(at)
		})
		hs.lists(c.want...)
		if got := hs.c.list.title.Text(); got != c.place.title() {
			t.Errorf("the list of %+v is titled %q", c.place, got)
		}
	}
}

func TestAnEmptyPlaceSaysWhatGoesThere(t *testing.T) {
	hs := newHarness(t, func(*served) {}, setup{})
	hs.shows("nothing")
	for kind, want := range map[PlaceKind]string{PlaceAll: "notes-none", PlaceToday: "notes-none-today", PlacePinned: "notes-none-pinned"} {
		hs.Do(func() { hs.c.show(Place{Kind: kind}) })
		if got := treetest.Labels(hs.c.list.empty); !slices.Contains(got, locale.T().Get(want)) {
			t.Errorf("%s says %q", placeNames[kind], got)
		}
	}
	hs.Do(func() { hs.c.show(Place{}) })
	hs.Do(treetest.Button(t, hs.c.list.empty, locale.T().Get(newName)).OnClick)
	hs.shows("#\n")
	hs.searches("zebra")
	if got := treetest.Labels(hs.c.list.empty); !slices.Contains(got, locale.T().Get("notes-nothing-found")) {
		t.Errorf("a search for what is not there says %q", got)
	}
}

func TestNotesThatCannotBeReadAreAskedForAgain(t *testing.T) {
	hs := newHarness(t, three(t), setup{})
	hs.notes.refused = errors.New("away")
	hs.Do(func() { hs.c.show(Place{Kind: PlacePinned}) })
	if got := treetest.Labels(hs.c.list.empty); !slices.Contains(got, locale.T().Get("notes-read-failed")) {
		t.Fatalf("it says %q", got)
	}
	hs.notes.refused = nil
	hs.Do(treetest.Button(t, hs.c.list.empty, locale.T().Get(readAgainName)).OnClick)
	hs.lists("Tea")
}

func TestANewNoteIsWrittenInTheFolderThatIsListed(t *testing.T) {
	hs := newHarness(t, three(t), setup{memory: Remembered{Place: Place{Kind: PlaceFolder, Name: "work"}}})
	hs.lists("Plan")
	hs.key('n', app.ModCtrl)
	if hs.Focused != widget.Widget(hs.c.page.note.Text) {
		t.Fatalf("the keyboard is on %T", hs.Focused)
	}
	hs.lists("Plan")
	hs.types("Ask Ana")
	hs.lists("Ask Ana", "Plan")
	if id := hs.c.page.id(); id.Folder() != "work" {
		t.Errorf("it is %q", id)
	}
	if hs.Title != "Ask Ana" {
		t.Errorf("the window is titled %q", hs.Title)
	}
	if e, ok := hs.c.picked(); !ok || e.ID != hs.c.page.id() {
		t.Errorf("the list has %v selected", e.ID)
	}
}

func TestANewNoteThatIsListedBeforeItIsAnsweredIsSelected(t *testing.T) {
	hs := newHarness(t, three(t), setup{memory: Remembered{Place: Place{Kind: PlaceFolder, Name: "work"}}})
	hs.notes.created = func() {
		waittest.Until(t, func() bool { return len(hs.listed()) == 2 }, "the new note in the list")
	}
	hs.key('n', app.ModCtrl)
	hs.types("Ask Ana")
	hs.lists("Ask Ana", "Plan")
	if e, ok := hs.c.picked(); !ok || e.ID != hs.c.page.id() {
		t.Errorf("the list has %q selected, want %q", e.ID, hs.c.page.id())
	}
}

func TestANoteFromAPlaceThatIsNoFolderGoesToAllNotes(t *testing.T) {
	hs := newHarness(t, three(t), setup{memory: Remembered{Place: Place{Kind: PlacePinned}}})
	hs.Do(func() { hs.c.Write("") })
	hs.types("Loose")
	if id := hs.c.page.id(); id.Folder() != "" {
		t.Errorf("it is %q", id)
	}
	hs.lists("Loose", "Tea", "Plan", "Bread")
}

func TestAnEditThatWaitsIsSavedAsTheKeyboardLeavesAndAsTheWindowCloses(t *testing.T) {
	for name, leave := range map[string]func(*Client){"the keyboard leaves": (*Client).Left, "the window closes": (*Client).Close} {
		t.Run(name, func(t *testing.T) {
			hs := newHarness(t, three(t), setup{})
			hs.Hold()
			hs.types("Iced ")
			if text, _ := hs.notes.Text("tea.md"); strings.Contains(text, "Iced") {
				t.Fatal("it did not wait")
			}
			hs.Do(func() { leave(hs.c) })
			if text, _ := hs.notes.Text("tea.md"); !strings.Contains(text, "Iced") {
				t.Errorf("the file holds %q", text)
			}
		})
	}
}

func TestADeletedNoteGivesWayToTheNextAndComesBack(t *testing.T) {
	hs := newHarness(t, three(t), setup{})
	hs.key(xkb.KeyDelete, 0)
	hs.lists("Plan", "Bread")
	hs.shows("# Plan\n\nship it\n")
	if got := hs.Said(); got.Text != locale.T().Get("notes-deleted") {
		t.Fatalf("it says %q", got.Text)
	}
	hs.key('z', app.ModCtrl)
	hs.lists("Tea", "Plan", "Bread")
	hs.key('z', app.ModCtrl|app.ModShift)
	hs.lists("Plan", "Bread")
	hs.Do(hs.Said().Do)
	hs.lists("Tea", "Plan", "Bread")
}

// An edit that is on its way as its note is deleted goes with it.
func TestAnEditDoesNotBringBackANoteDeletedAfterIt(t *testing.T) {
	hs := newHarness(t, three(t), setup{})
	hs.Hold()
	hs.types("Iced ")
	hs.Do(hs.c.delete)
	hs.Elapse()
	if text, there := hs.notes.Text("tea.md"); there {
		t.Errorf("the file is there and holds %q", text)
	}
	hs.key('z', app.ModCtrl)
	if text, _ := hs.notes.Text("tea.md"); !strings.Contains(text, "Iced") {
		t.Errorf("undone it holds %q", text)
	}
}

func TestANoteThatCannotBeDeletedStays(t *testing.T) {
	hs := newHarness(t, three(t), setup{})
	hs.notes.refused = errors.New("away")
	hs.Do(hs.c.delete)
	hs.lists("Tea", "Plan", "Bread")
	got := hs.Said()
	if got.Text != locale.T().Get("notes-change-failed") {
		t.Fatalf("it says %q", got.Text)
	}
	hs.notes.refused = nil
	hs.Do(got.Do)
	hs.lists("Plan", "Bread")
}

func TestUndoInATextIsOfWhatWasTyped(t *testing.T) {
	hs := newHarness(t, three(t), setup{})
	hs.Do(hs.c.togglePin)
	hs.Do(hs.c.focusNote)
	hs.types("Iced ")
	hs.key('z', app.ModCtrl)
	if e, _ := hs.notes.Entry(t.Context(), "tea.md"); e.Pinned {
		t.Error("the pin was undone from within the text")
	}
}

func TestANoteIsPinnedAndLetGo(t *testing.T) {
	hs := newHarness(t, three(t), setup{memory: Remembered{Place: Place{Kind: PlaceFolder, Name: "work"}}})
	pinned := func() bool {
		e, err := hs.notes.Entry(t.Context(), "work/plan.md")
		if err != nil {
			t.Fatal(err)
		}
		return e.Pinned
	}
	hs.Do(hs.c.focusNote)
	for _, want := range []bool{true, false} {
		hs.key('d', app.ModCtrl)
		if pinned() != want {
			t.Errorf("pinned %t, want %t", !want, want)
		}
	}
}

func TestSearchFindsAndLeadsToTheNote(t *testing.T) {
	hs := newHarness(t, three(t), setup{})
	hs.key('f', app.ModCtrl|app.ModShift)
	if hs.Focused != widget.Widget(hs.c.list.search) {
		t.Fatalf("the keyboard is on %T", hs.Focused)
	}
	hs.searches("flour")
	hs.lists("Bread")
	hs.shows("# Tea\n\ngreen\n")
	hs.Do(func() {
		if !hs.c.list.searchKeys.InterceptKey(hs.c.list.search, widget.KeyDown, 0) {
			t.Error("Down does nothing in the search")
		}
	})
	hs.shows("# Bread\n\nflour, water and #salt\n")
	if hs.Focused != widget.Widget(hs.c.list.list) {
		t.Errorf("the keyboard is on %T", hs.Focused)
	}
	hs.searches("")
	hs.lists("Tea", "Plan", "Bread")
}

func TestAMistypedSearchSaysWhatItFound(t *testing.T) {
	hs := newHarness(t, three(t), setup{})
	line := hs.c.list.instead
	hs.searches("fluor")
	hs.lists("Bread")
	if got := treetest.Labels(line); !line.Visible() || !slices.Equal(got, []string{shelllocale.InsteadOf("flour")}) {
		t.Errorf("it says %q", got)
	}
	for _, words := range []string{"flour", ""} {
		hs.searches("fluor")
		hs.searches(words)
		if line.Visible() {
			t.Errorf("for %q it says %q", words, treetest.Labels(line))
		}
	}
}

func TestFoldersAreMadeRenamedAndDeleted(t *testing.T) {
	hs := newHarness(t, three(t), setup{memory: Remembered{Place: Place{Kind: PlaceFolder, Name: "work"}}})
	answer := func(name string) {
		t.Helper()
		content := hs.Asked().Content
		hs.Do(func() {
			entry := treetest.First[*widget.Entry](t, content)
			entry.SetText(name)
			entry.OnActivate(name)
		})
	}
	hs.key('d', app.ModCtrl|app.ModShift)
	for name, want := range map[string]string{"..": "notes-refused-name", ".secret": "notes-refused-hidden", strings.Repeat("x", 300): "notes-refused-long"} {
		answer(name)
		if got := treetest.Labels(hs.Asked().Content); !slices.Contains(got, locale.T().Get(want)) {
			t.Errorf("%q is answered with %q", name, got)
		}
	}
	answer("2026")
	if len(hs.Popovers) != 0 {
		t.Error("it is still asked for")
	}
	if got := hs.c.place(); got != (Place{Kind: PlaceFolder, Name: "work/2026"}) {
		t.Errorf("listed is %+v", got)
	}
	hs.Do(func() { hs.c.show(Place{Kind: PlaceFolder, Name: "work"}) })
	hs.key(xkb.KeyF2, 0)
	answer("office")
	hs.lists("Plan")
	hs.Do(func() { hs.c.page.note.Text.Insert("Big ") })
	if text, _ := hs.notes.Text("office/plan.md"); !strings.Contains(text, "Big Plan") {
		t.Errorf("the note that is open is written to %q", text)
	}
	hs.Do(hs.c.deleteFolder)
	hs.lists("Tea", "Bread")
	if got := hs.c.place(); got != (Place{}) {
		t.Errorf("listed is %+v, which is gone", got)
	}
	hs.Do(hs.Said().Do)
	hs.lists("Big Plan", "Tea", "Bread")
}

// place is a row of the sidebar.
type place interface {
	widget.Widget
	widget.DragEnterer
	widget.Dropper
}

func TestANoteIsMovedByTheMenuAndByDroppingIt(t *testing.T) {
	hs := newHarness(t, three(t), setup{})
	hs.key('m', app.ModCtrl)
	hs.surface.Choose("work")
	if _, there := hs.notes.Text("work/tea.md"); !there {
		t.Fatal("it is not in the folder")
	}
	if hs.c.page.id() != "work/tea.md" {
		t.Errorf("open is %q", hs.c.page.id())
	}
	hs.Do(func() {
		taking := func() (out []place) {
			for _, p := range treetest.All[place](hs.c.side.Root) {
				if p.DragEnter([]string{mediatype.URIList}, widget.Point{}) != "" {
					out = append(out, p)
				}
			}
			return out
		}
		if n := len(taking()); n != 0 {
			t.Errorf("%d places take a file from elsewhere", n)
		}
		if hs.c.list.drag([]int{0}) == nil {
			t.Fatal("a note is not dragged")
		}
		all := taking()
		if len(all) != 2 {
			t.Fatalf("%d places take notes", len(all))
		}
		all[0].Drop("", nil, widget.Point{})
	})
	if _, there := hs.notes.Text("tea.md"); !there {
		t.Error("it is not back")
	}
}

func TestANoteBeginsAsATemplate(t *testing.T) {
	hs := newHarness(t, three(t), setup{})
	hs.Do(hs.c.makeTemplate)
	hs.key('n', app.ModCtrl|app.ModShift)
	hs.surface.Choose(locale.T().Get("notes-meeting-note"))
	hs.Run(func() {
		if got := hs.c.page.note.Text.Text(); !strings.Contains(got, "2026") || strings.Contains(got, dateWord) {
			t.Errorf("it begins as %q", got)
		}
	})
	hs.key('n', app.ModCtrl|app.ModShift)
	hs.surface.Choose("Tea")
	hs.shows("# Tea\n\ngreen\n")
	if hs.c.page.id() != "" {
		t.Errorf("it is %q before anything was written", hs.c.page.id())
	}
}

func TestATemplateIsFilledWithTheTime(t *testing.T) {
	got := filled("# {date}\n{time} {other}", now)
	if strings.Contains(got, dateWord) || strings.Contains(got, timeWord) || !strings.HasSuffix(got, " {other}") {
		t.Errorf("it is %q", got)
	}
}

func TestALinkLeadsToABlock(t *testing.T) {
	hs := newHarness(t, func(s *served) {
		three(t)(s)
		s.written(t, "long.md", "# Long\n\none\n\ntwo steps\n", 60*time.Hour)
	}, setup{})
	caret := func() (at string) {
		hs.Run(func() {
			b, _ := hs.c.page.note.Text.CaretBlock()
			at = b.Text()
		})
		return at
	}
	for _, c := range []struct{ to, want string }{
		{"lys:note/long.md#two", "two steps"},
		{"lys:note/long.md#gone", "Long"},
		{"lys:note/long.md", "Long"},
	} {
		hs.Do(func() { hs.c.Open("tea.md") })
		l, err := richtext.LinkTo(c.to)
		if err != nil {
			t.Fatal(err)
		}
		hs.Do(func() { hs.c.follow(l, "tea.md") })
		if got := caret(); got != c.want {
			t.Errorf("%s leads to %q, want %q", c.to, got, c.want)
		}
	}
	hs.Do(func() { hs.c.page.CopyBlockLink("two steps") })
	if got := hs.copied(transfer.TextMimes()[0]); got != "lys:note/long.md#two%20steps" {
		t.Errorf("the link to a block is %q", got)
	}
}

func TestANoteIsGivenAnIcon(t *testing.T) {
	hs := newHarness(t, three(t), setup{})
	icon := func(id notesapi.ID) string {
		e, err := hs.notes.Entry(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		return e.Icon
	}
	pick := func(words string) {
		t.Helper()
		hs.Do(func() { hs.c.chooseIcon(hs.c.page.anchor()) })
		var card widget.Widget
		hs.Run(func() { card = hs.Popovers[len(hs.Popovers)-1].Content })
		hs.Named("the choice of an icon", card)
		hs.Do(func() {
			search := treetest.First[*widget.Entry](t, card)
			search.SetText(words)
			search.OnChanged(words)
			treetest.First[*widget.GridView](t, card).OnActivate(0)
		})
	}
	pick("launch")
	if got := icon("tea.md"); got != "🚀" {
		t.Errorf("the icon is %q", got)
	}
	hs.shows("# Tea\n\ngreen\n")
	hs.Run(func() {
		if got := hs.c.page.note.Icon(); got != "🚀" {
			t.Errorf("the note shows %q", got)
		}
	})
	hs.Do(hs.Said().Do)
	if got := icon("tea.md"); got != "" {
		t.Errorf("undone the icon is %q", got)
	}
	hs.Do(func() { hs.c.Write("") })
	pick("toast")
	if id := hs.c.page.id(); id == "" || icon(id) != "🍞" {
		t.Errorf("a new note is %q", id)
	}
}

func TestLinksLeadOn(t *testing.T) {
	hs := newHarness(t, three(t), setup{})
	hs.notes.written(t, "work/links.md", "[a](plan.md)\n", time.Minute)
	hs.notes.file(t, "work/report.pdf", 0o600)
	for _, c := range []struct {
		to     string
		opened string
		id     notesapi.ID
	}{
		{to: "https://example.org/a", opened: "https://example.org/a"},
		{to: "report.pdf", opened: urischeme.File + hs.notes.Dir + "/work/report.pdf"},
		{to: "plan.md", id: "work/plan.md"},
		{to: "../bread.md", id: "bread.md"},
		{to: "lys:note/tea.md", id: "tea.md"},
		{to: "lys:note/gone/tea.md", id: "tea.md"},
		{to: "lys:event/1", opened: "lys:event/1"},
		{to: "[[PLAN]]", id: "work/plan.md"},
		{to: "[[bread]]", id: "bread.md"},
	} {
		l, err := richtext.LinkTo(c.to)
		if name, named := strings.CutPrefix(c.to, "[["); named {
			l, err = richtext.NoteLink(strings.TrimSuffix(name, "]]"))
		}
		if err != nil {
			t.Fatal(err)
		}
		hs.Do(func() {
			hs.Opened = nil
			hs.c.Open("work/links.md")
		})
		hs.Do(func() { hs.c.follow(l, "work/links.md") })
		want := c.id
		if want == "" {
			want = "work/links.md"
		}
		if got := strings.Join(hs.Opened, " "); got != c.opened || hs.c.page.id() != want {
			t.Errorf("%s opens %q and shows %q", c.to, got, hs.c.page.id())
		}
	}
}

func TestALinkStartsNothing(t *testing.T) {
	hs := newHarness(t, three(t), setup{})
	hs.notes.file(t, "run.pdf", 0o700)
	hs.notes.file(t, "Free Money.desktop", 0o600)
	hs.notes.file(t, "fine.pdf", 0o600)
	outside := filepath.Join(t.TempDir(), "secret.pdf")
	if err := os.WriteFile(outside, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for name, to := range map[string]string{"away.pdf": outside, "near.pdf": "fine.pdf", "folder": filepath.Dir(outside)} {
		if err := os.Symlink(to, filepath.Join(hs.notes.Dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	for to, want := range map[string]struct{ says, opens string }{
		"file:///etc/passwd":       {says: "notes-link-refused"},
		"FILE:/etc/passwd":         {says: "notes-link-refused"},
		"javascript:alert(1)":      {says: "notes-link-refused"},
		"smb://server/share/a.exe": {says: "notes-link-refused"},
		"steam://run/1":            {says: "notes-link-refused"},
		"x-app:start":              {says: "notes-link-refused"},
		useraccount.PasswdPath:     {says: "notes-link-refused"},
		"//server/share":           {says: "notes-link-refused"},
		"../../etc/passwd":         {says: "notes-link-refused"},
		"%2e%2e/%2e%2e/etc/passwd": {says: "notes-link-refused"},
		"run.pdf":                  {says: "notes-file-program"},
		"Free%20Money.desktop":     {says: "notes-file-program"},
		"away.pdf":                 {says: "notes-file-outside"},
		"folder/secret.pdf":        {says: "notes-file-outside"},
		"gone.pdf":                 {says: "notes-file-gone"},
		"near.pdf":                 {opens: urischeme.File + hs.notes.Dir + "/fine.pdf"},
		"work":                     {opens: urischeme.File + hs.notes.Dir + "/work"},
		"example.org/a:b":          {says: "notes-link-refused"},
		"https://example.org/a?b":  {opens: "https://example.org/a?b"},
		"mailto:ana@example.org":   {opens: "mailto:ana@example.org"},
	} {
		l, err := richtext.LinkTo(to)
		if err != nil {
			t.Fatal(err)
		}
		hs.Do(func() { hs.Opened, hs.Offers, hs.inFiles = nil, nil, nil })
		hs.Do(func() { hs.c.follow(l, "tea.md") })
		if got := strings.Join(hs.Opened, " "); got != want.opens {
			t.Errorf("%s opens %q, want %q", to, got, want.opens)
		}
		if want.says == "" {
			if len(hs.Offers) != 0 {
				t.Errorf("%s says %q", to, hs.Offers[0].Text)
			}
			continue
		}
		said := hs.Said()
		if said.Text != locale.T().Get(want.says) {
			t.Errorf("%s says %q, want %s", to, said.Text, want.says)
		}
		if there := want.says == "notes-file-program" || want.says == "notes-file-outside"; there != (said.Do != nil) {
			t.Errorf("%s: it offers to show the file: %t", to, !there)
		} else if there {
			hs.Do(said.Do)
			if len(hs.inFiles) != 1 || filepath.Dir(hs.inFiles[0]) != filepath.Join(hs.notes.Dir, filepath.Dir(to)) {
				t.Errorf("%s shows %q", to, hs.inFiles)
			}
		}
	}
}

func TestALinkToNoNoteOrToMoreThanOne(t *testing.T) {
	hs := newHarness(t, three(t), setup{})
	hs.notes.written(t, "plan.md", "# Other\n\nplan\n", time.Minute)
	follow := func(l richtext.Link, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		hs.Do(func() { hs.c.follow(l, "tea.md") })
	}
	follow(richtext.NoteLink("PLAN"))
	hs.lists("Plan", "Other")
	follow(richtext.LinkTo("lys:note/none.md"))
	if got := hs.Said(); got.Text != locale.T().Get("notes-gone-elsewhere") {
		t.Errorf("a link to a note that is gone says %q", got.Text)
	}
	follow(richtext.NoteLink("New idea"))
	hs.shows("# New idea\n\n")
	if _, there := hs.notes.Text("New idea.md"); there {
		t.Error("a note that nobody wrote in is made")
	}
}

func TestThePageOfAPastedLinkIsAskedForItsTitleOnlyWhenThatIsWanted(t *testing.T) {
	const other = "https://example.org/none"
	hs := newHarness(t, func(s *served) { s.written(t, "tea.md", "Tea\n", time.Hour) }, setup{})
	hs.lay(windowWidth, windowHeight)
	text := hs.c.page.note.Text
	paste := func(address string) {
		t.Helper()
		hs.Do(func() {
			r := &widget.Router{Root: hs.c.Root()}
			if err := r.SetFocus(text); err != nil {
				t.Fatal(err)
			}
			text.SetCaret(len(text.Text()))
			text.Insert(" ")
			text.PasteContent(transfer.TextMimes()[0], []byte(address))
		})
	}
	tab := func() { hs.Do(func() { text.TrapTab(widget.FocusForward) }) }
	paste(soupPage)
	if len(hs.pages) != 0 || len(hs.surface.Shown) != 1 {
		t.Fatalf("pasting asks %q and opens %d lists", hs.pages, len(hs.surface.Shown))
	}
	tab()
	hs.shows("Tea [Leek soup](" + soupPage + ")\n")
	paste(other)
	tab()
	hs.shows("Tea [Leek soup](" + soupPage + ") " + other + "\n")
	hs.Named("a note whose page tells no title", hs.c.page.root)
	if want := []string{soupPage, other}; !slices.Equal(hs.pages, want) {
		t.Errorf("it asked %q, want %q", hs.pages, want)
	}
	said := false
	hs.Run(func() {
		treetest.Walk(hs.c.page.root, func(w widget.Widget) {
			if l, ok := w.(*widget.Label); ok && l.Visible() && l.Text() == locale.T().Get("notes-no-page-title") {
				said = true
			}
		})
	})
	if !said {
		t.Error("it does not say that there is no title")
	}
}

func TestALinkPastedOnALineOfItsOwnIsOfferedAsACard(t *testing.T) {
	for address, want := range map[string]string{
		soupPage:                   "[Leek soup](" + soupPage + " \"card\")\n",
		"https://example.org/none": "[https://example.org/none](https://example.org/none \"card\")\n",
	} {
		hs := newHarness(t, func(s *served) { s.written(t, "tea.md", "Tea\n", time.Hour) }, setup{})
		hs.lay(windowWidth, windowHeight)
		text := hs.c.page.note.Text
		hs.Do(func() {
			r := &widget.Router{Root: hs.c.Root()}
			if err := r.SetFocus(text); err != nil {
				t.Fatal(err)
			}
			text.SetCaret(len(text.Text()))
			r.KeyAction(widget.KeyEnter, 0)
			text.PasteContent(transfer.TextMimes()[0], []byte(address))
		})
		if len(hs.pages) != 0 || len(hs.surface.Shown) != 1 {
			t.Fatalf("pasting asks %q and opens %d lists", hs.pages, len(hs.surface.Shown))
		}
		hs.Do(func() { text.TrapTab(widget.FocusForward) })
		hs.shows("Tea\n\n" + want)
	}
}

func TestTheLinkOfANotePastesWithItsTitle(t *testing.T) {
	hs := newHarness(t, three(t), setup{})
	hs.Do(func() { hs.c.Open("work/plan.md") })
	hs.Do(hs.c.list.mark)
	hs.Do(hs.c.copyLink)
	for mime, want := range map[string]string{mediatype.Markdown: "[Plan](lys:note/work/plan.md)\n", transfer.TextMimes()[0]: "lys:note/work/plan.md"} {
		if got, err := hs.Copied.Bytes(mime); err != nil || string(got) != want {
			t.Errorf("as %s it is %q, %v, want %q", mime, got, err, want)
		}
	}
}

func TestANoteThatIsGoneIsSaidSo(t *testing.T) {
	hs := newHarness(t, three(t), setup{})
	hs.Do(func() { hs.c.Open("gone.md") })
	if got := hs.Said(); got.Text != locale.T().Get("notes-gone-elsewhere") {
		t.Errorf("it says %q", got.Text)
	}
}

func TestTheListReadsOnAsItIsScrolled(t *testing.T) {
	const all = 3 * pageSize
	hs := newHarness(t, func(s *served) {
		for i := range all {
			s.Put(notesapi.ID(strings.Repeat("n", i/50+1)+string(rune('a'+i%50/26))+string(rune('a'+i%26))+".md"), "note\n")
		}
	}, setup{})
	if got := len(hs.listed()); got != pageSize {
		t.Fatalf("%d notes were read", got)
	}
	for range 3 {
		hs.Do(hs.c.list.more)
	}
	if got := len(hs.listed()); got != all || !hs.c.list.done {
		t.Errorf("%d of %d notes were read, done %t", got, all, hs.c.list.done)
	}
}

// Rows are as high as what they hold, only those in view are made, and one
// stays where it is as others of another height come in above and below it.
func TestTheListScrollsEvenlyThroughRowsOfAnyHeight(t *testing.T) {
	hs := newHarness(t, func(s *served) {
		if err := os.WriteFile(filepath.Join(s.Dir, "p.png"), photo(t, 60, 60), 0o600); err != nil {
			t.Fatal(err)
		}
		for i := range pageSize {
			text := "# Note\n\n" + strings.Repeat("a long line of text ", i%4*10)
			if i%5 == 0 {
				text += "\n\n![](p.png)"
			}
			s.Put(notesapi.ID(fmt.Sprintf("%02d.md", i)), text)
		}
	}, setup{})
	hs.lay(windowWidth, windowHeight)
	list := hs.c.list.list
	heights := map[int]bool{}
	for _, down := range []bool{true, false} {
		for range 200 {
			before := map[int]render.Rect{}
			var was int
			hs.Do(func() {
				for i := range pageSize {
					if b, in := list.ItemBounds(i); in {
						before[i], heights[b.H] = b, true
					}
				}
				was = list.AxisRange(widget.Column).Offset
				step := 37
				if !down {
					step = -37
				}
				list.SetAxisOffset(widget.Column, was+step)
			})
			hs.lay(windowWidth, windowHeight)
			hs.Run(func() {
				if n := len(list.Children()); n > 30 {
					t.Fatalf("%d rows are made", n)
				}
				moved, one := 0, false
				for i, b := range before {
					now, in := list.ItemBounds(i)
					if !in {
						continue
					}
					if by := now.Y - b.Y; one && by != moved {
						t.Fatalf("row %d moved by %d, another by %d", i, by, moved)
					} else if moved, one = by, true; by > 37 || by < -37 {
						t.Fatalf("row %d jumps by %d", i, by)
					}
				}
			})
		}
	}
	if len(heights) < 3 {
		t.Errorf("the rows are %v high", heights)
	}
}

func TestANoteWithoutMoreTextSaysSo(t *testing.T) {
	hs := newHarness(t, func(s *served) {
		s.written(t, "tea.md", "Tea to try again\n", time.Hour)
		s.written(t, "bread.md", "Bread\n\nflour\n", 2*time.Hour)
	}, setup{})
	hs.lay(windowWidth, windowHeight)
	var boxes [2]render.Rect
	hs.Run(func() {
		for i := range boxes {
			boxes[i], _ = hs.c.list.list.ItemBounds(i)
		}
	})
	if boxes[0].H == 0 || boxes[0].H != boxes[1].H {
		t.Errorf("a row without more text is %d high, one of a line %d", boxes[0].H, boxes[1].H)
	}
	says := 0
	hs.Run(func() {
		for _, text := range treetest.Labels(hs.c.list.list) {
			if text == locale.T().Get("notes-no-more-text") {
				says++
			}
		}
	})
	if says != 1 {
		t.Errorf("%d rows say that there is no more text", says)
	}
}

func TestThePanesFollowTheWidthAndFoldAway(t *testing.T) {
	hs := newHarness(t, three(t), setup{})
	shown := func(side, list, page bool) {
		t.Helper()
		hs.Run(func() {
			p := hs.c.panes
			if p.SidebarShows() != side || p.ListShows() != list || p.PageShows() != page {
				t.Errorf("shown are the sidebar %t, the list %t and the note %t", p.SidebarShows(), p.ListShows(), p.PageShows())
			}
		})
	}
	hs.lay(windowWidth, windowHeight)
	shown(true, true, true)
	hs.key(xkb.KeyF9, 0)
	shown(false, true, true)
	hs.key(xkb.KeyF9, 0)
	hs.key(xkb.KeyF9, app.ModShift)
	shown(false, false, true)
	if hs.Focused != widget.Widget(hs.c.page.note.Text) {
		t.Errorf("the keyboard is left on %T", hs.Focused)
	}
	hs.key(xkb.KeyF9, app.ModShift)
	shown(true, true, true)
	hs.lay(640, windowHeight)
	shown(false, true, true)
	hs.key(xkb.KeyF9, 0)
	shown(true, true, true)
	hs.key(xkb.KeyEscape, 0)
	shown(false, true, true)
	hs.lay(400, windowHeight)
	shown(false, true, false)
	hs.Do(func() { hs.c.Open("bread.md") })
	shown(false, false, true)
	hs.key(xkb.KeyLeft, app.ModAlt)
	shown(false, true, false)
}

func TestTheKeyboardGoesRoundThePanes(t *testing.T) {
	hs := newHarness(t, three(t), setup{})
	hs.lay(windowWidth, windowHeight)
	for _, want := range []widget.Widget{hs.c.page.note.Text, hs.c.side.List, hs.c.list.list} {
		hs.key(xkb.KeyF6, 0)
		if hs.Focused != want {
			t.Fatalf("it is on %T, want %T", hs.Focused, want)
		}
	}
}

func TestTheWindowRemembersItsPlaceAndPanes(t *testing.T) {
	hs := newHarness(t, three(t), setup{memory: Remembered{Place: Place{Kind: PlaceTag, Name: "salt"}, Remembered: panes.Remembered{List: panes.PaneHidden}}})
	hs.lists("Bread")
	hs.Run(func() {
		if hs.c.panes.ListShows() {
			t.Error("the list shows")
		}
	})
	if err := (Remembered{Place: Place{Kind: PlaceFolder}}).Valid(); err == nil {
		t.Error("a folder without a name is remembered")
	}
}

func TestKeysListWhatTheyDo(t *testing.T) {
	hs := newHarness(t, three(t), setup{})
	hs.key('?', 0)
	if len(hs.Sheets) != 1 || len(hs.Sheets[0]) != len(keySections) {
		t.Fatalf("the sheet has %d sections", len(hs.Sheets))
	}
	hs.Do(hs.c.focusNote)
	hs.key('?', 0)
	if len(hs.Sheets) != 1 {
		t.Error("a question mark in a text shows the keys")
	}
	hs.key(xkb.KeyF1, 0)
	if len(hs.Sheets) != 2 {
		t.Error("F1 in a text does not show the keys")
	}
}

func TestFindingInTheNoteFromTheKeyboard(t *testing.T) {
	hs := newHarness(t, three(t), setup{})
	hs.Do(hs.c.focusNote)
	hs.key('f', app.ModCtrl)
	if hs.Focused != widget.Widget(hs.c.page.note.Find.Query) {
		t.Errorf("the keyboard is on %T", hs.Focused)
	}
	hs.key('h', app.ModCtrl)
	if !hs.c.page.note.Find.With.Visible() {
		t.Error("there is nowhere to say what is to stand there instead")
	}
}

func TestTheNoteOpensInASmallWindow(t *testing.T) {
	hs := newHarness(t, three(t), setup{})
	hs.key('o', app.ModCtrl|app.ModShift)
	if !slices.Equal(hs.small, []notesapi.ID{"tea.md"}) {
		t.Errorf("small are %q", hs.small)
	}
}

func TestEveryItemOfAMenuHasAnIcon(t *testing.T) {
	hs := newHarness(t, three(t), setup{})
	hs.Do(func() { hs.c.Open("bread.md") })
	hs.lay(windowWidth, windowHeight)
	var check func(items []widget.MenuItem)
	check = func(items []widget.MenuItem) {
		for _, it := range items {
			if it.Kind != widget.ItemSeparator && it.Icon == nil {
				t.Errorf("%q has no icon", it.Label)
			}
			check(it.Items)
		}
	}
	for name, open := range map[string]func(){
		"the note":     func() { hs.c.page.more.OnClick() },
		"the folders":  func() { hs.c.chooseFolder() },
		"the template": func() { hs.c.chooseTemplate(hs.c.root) },
	} {
		hs.surface.Menu = nil
		hs.Do(open)
		hs.Settle()
		if len(hs.surface.Menu) == 0 {
			t.Errorf("there is no menu of %s", name)
		}
		hs.Do(func() { check(hs.surface.Menu) })
	}
}

func TestCtrlCommaOpensThePageOfTheNotesInSettings(t *testing.T) {
	hs := newHarness(t, three(t), setup{})
	hs.key(',', app.ModCtrl)
	if want := []settingspage.Setting{{Path: settingspage.NotesPath}}; !reflect.DeepEqual(hs.settings, want) {
		t.Errorf("it opened %+v, want %+v", hs.settings, want)
	}
}

// soups are more notes than the list shows at once, each other one with a leek,
// and two in a folder.
func soups(t *testing.T) func(*served) {
	return func(s *served) {
		for i := range 40 {
			s.written(t, notesapi.ID(fmt.Sprintf("soup%02d.md", i)), fmt.Sprintf("# Soup %02d\n\nwith a %s\n", i, []string{"leek", "bean"}[i%2]), time.Duration(i+1)*time.Hour)
		}
		s.written(t, "work/plan.md", "# Plan\n\nship it\n", 100*time.Hour)
		s.written(t, "work/list.md", "# List\n\nbuy it\n", 101*time.Hour)
	}
}

// inView are the rows of the list on screen, by what they are of.
func (hs *harness) inView() map[notesapi.ID]widget.Widget {
	hs.lay(windowWidth, windowHeight)
	out := map[notesapi.ID]widget.Widget{}
	hs.Run(func() {
		widget.CollectDamage(hs.c.Root())
		for _, w := range hs.c.list.list.Children() {
			at, _ := w.(widget.AccessibleItem).AccessibleItem()
			out[hs.c.list.rows.All()[at-1].ID] = w
		}
	})
	return out
}

// redraws reports whether anything of the list is drawn after do.
func (hs *harness) redraws(do func()) (drawn bool) {
	hs.inView()
	hs.Do(do)
	hs.lay(windowWidth, windowHeight)
	hs.Run(func() {
		rects, _ := widget.CollectDamage(hs.c.Root())
		drawn = slices.ContainsFunc(rects, func(r render.Rect) bool { return !r.Intersect(hs.c.list.list.Bounds()).Empty() })
	})
	return drawn
}

func (hs *harness) offset() (y int) {
	hs.Run(func() { y = hs.c.list.list.AxisRange(widget.Column).Offset })
	return y
}

func TestASearchDrawsOnlyWhatItChanges(t *testing.T) {
	hs := newHarness(t, soups(t), setup{})
	hs.Do(func() { hs.c.list.find("so") })
	was := hs.inView()
	if len(was) == 0 {
		t.Fatal("nothing is found")
	}
	if hs.redraws(func() { hs.c.list.find("soup") }) {
		t.Error("a search that finds the same draws the list again")
	}
	if now := hs.inView(); !maps.Equal(now, was) {
		t.Error("a search that finds the same makes rows again")
	}
	for _, words := range []string{"soup leek", "soup"} {
		was := hs.inView()
		hs.Do(func() { hs.c.list.find(words) })
		now, stay := hs.inView(), 0
		for id, w := range now {
			if before, stood := was[id]; stood {
				stay++
				if before != w {
					t.Errorf("the search for %q makes the row of %v again", words, id)
				}
			}
		}
		if stay == 0 || len(now) == stay && len(now) == len(was) {
			t.Errorf("the search for %q has %d rows in view, %d of them from before", words, len(now), stay)
		}
	}
}

func TestAnotherPlaceStartsAtItsTop(t *testing.T) {
	hs := newHarness(t, soups(t), setup{})
	hs.inView()
	hs.Do(func() { hs.c.list.list.Select(30) })
	hs.inView()
	if hs.offset() == 0 {
		t.Fatal("the list is not scrolled")
	}
	hs.Do(func() { hs.c.show(Place{Kind: PlaceFolder, Name: "work"}) })
	hs.inView()
	hs.Run(func() {
		if e, any := hs.c.list.rows.Selected(); any {
			t.Errorf("%v is selected", e.ID)
		}
	})
	if y := hs.offset(); y != 0 || len(hs.listed()) != 2 {
		t.Errorf("the list is at %d of %q", y, hs.listed())
	}
}

func TestTheListShowsTheLastAnswerUntilTheNext(t *testing.T) {
	hs := newHarness(t, soups(t), setup{})
	was, focused := hs.listed(), hs.Focused
	asks := func(words string, waits func()) {
		t.Helper()
		hs.Do(func() {
			hs.c.list.find(words)
			waits()
		})
	}
	asks("zebra", func() {
		if got := len(hs.c.list.rows.All()); got != len(was) || hs.c.list.empty.Visible() {
			t.Errorf("before the answer the list has %d rows of %d", got, len(was))
		}
		for _, key := range []widget.KeyAction{widget.KeyDown, widget.KeyEnter} {
			field := &searchField{l: hs.c.list}
			if !field.InterceptKey(hs.c.list.search, key, 0) || hs.Focused != focused {
				t.Error("a key goes to a row that is not an answer")
			}
		}
	})
	says := func() (out []string) {
		hs.Run(func() { out = treetest.Labels(hs.c.list.empty) })
		return out
	}
	if got := says(); len(hs.listed()) != 0 || !slices.Contains(got, locale.T().Get("notes-nothing-found")) {
		t.Errorf("nothing is found and it says %q", got)
	}
	var page widget.Widget
	hs.Run(func() { page = hs.c.list.empty.Children()[0] })
	hs.searches("zebras")
	hs.Run(func() {
		if hs.c.list.empty.Children()[0] != page {
			t.Error("nothing is found again and it is said anew")
		}
	})
	hs.searches("")
	hs.notes.refused = errors.New("away")
	hs.searches("soup")
	if got := says(); len(hs.listed()) != 0 || !slices.Contains(got, locale.T().Get("notes-read-failed")) {
		t.Errorf("a search that fails leaves %q and says %q", hs.listed(), got)
	}
	hs.notes.refused = nil
	hs.Do(hs.c.Changed)
	if len(hs.listed()) == 0 {
		t.Error("the search is not made again")
	}
}
