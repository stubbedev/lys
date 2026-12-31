package settings

import (
	"context"
	"errors"
	"testing"

	"github.com/stubbedev/lys/desktop/settingspage"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/ui/app"
)

const (
	usualNotesDir = "/home/ada/.local/share/lys-shell/notes"
	otherNotesDir = "/home/ada/Documents/Notes"
)

type fakeNotes struct {
	home    string
	all     []notesapi.Entry
	readErr error
	moveErr error
	moved   []string
	closed  int
}

func (n *fakeNotes) Home(context.Context) (string, error) { return n.home, n.readErr }

func (n *fakeNotes) List(context.Context, notesapi.View, notesapi.Place, uint32) ([]notesapi.Entry, error) {
	return n.all, nil
}

func (n *fakeNotes) MoveHome(_ context.Context, to string) (string, error) {
	if n.moveErr != nil {
		return "", n.moveErr
	}
	n.moved = append(n.moved, to)
	n.home = to
	return to, nil
}

func (n *fakeNotes) Changes(context.Context) (<-chan struct{}, func() error, error) {
	return make(chan struct{}), func() error { return nil }, nil
}

func (n *fakeNotes) Close() error {
	n.closed++
	return nil
}

func someNotes() *fakeNotes {
	return &fakeNotes{home: usualNotesDir, all: []notesapi.Entry{{ID: "groceries.md"}}}
}

func notesPanelOf(t *testing.T, ctl *fakeNotes) (*notesPanel, *fakePickers) {
	t.Helper()
	k := testKit(t, "")
	k.host.env = atHome
	picked := &fakePickers{}
	k.pickers = picked
	k.notes = func() (notesControl, error) { return ctl, nil }
	return newNotesPanel(k), picked
}

func (p *notesPanel) shows() string { return p.row.Title() + ": " + p.row.Description() }

// pick has the folder chooser give at.
func (p *notesPanel) pick(from *fakePickers, at string) {
	p.k.pickers.openFolder(p.choose)
	from.folderFn(at)
}

func TestAnotherFolderAsksWhatBecomesOfTheNotes(t *testing.T) {
	for _, c := range []struct {
		answer string
		moved  int
		chosen string
	}{
		{responseConfirm, 1, ""},
		{responseLeave, 0, otherNotesDir},
		{app.ResponseCancel, 0, ""},
	} {
		t.Run(c.answer, func(t *testing.T) {
			ctl := someNotes()
			p, picked := notesPanelOf(t, ctl)
			if got, want := p.shows(), "notes: ~/.local/share/lys-shell/notes"; got != want {
				t.Errorf("it shows %q, want %q", got, want)
			}
			p.pick(picked, otherNotesDir)
			if len(picked.dialogs) != 1 {
				t.Fatalf("%d questions", len(picked.dialogs))
			}
			picked.respond(c.answer)
			if len(ctl.moved) != c.moved || p.chosen() != c.chosen {
				t.Errorf("moved %q and chose %q, want %d moved and %q", ctl.moved, p.chosen(), c.moved, c.chosen)
			}
		})
	}
}

func TestAFolderWithoutNotesIsLeftWithoutAsking(t *testing.T) {
	ctl := someNotes()
	ctl.all = nil
	p, picked := notesPanelOf(t, ctl)
	p.pick(picked, otherNotesDir)
	if len(picked.dialogs) != 0 || p.chosen() != otherNotesDir || !p.usual.shown() {
		t.Errorf("%d questions, %q chosen", len(picked.dialogs), p.chosen())
	}
	p.usual.button.OnClick()
	if p.chosen() != usualNotes || p.usual.shown() {
		t.Errorf("%q is chosen after going back to the usual folder", p.chosen())
	}
}

func TestTheSameFolderChangesNothing(t *testing.T) {
	ctl := someNotes()
	p, picked := notesPanelOf(t, ctl)
	p.pick(picked, usualNotesDir)
	if len(picked.dialogs) != 0 || len(ctl.moved) != 0 || p.chosen() != usualNotes {
		t.Errorf("%d questions, moved %q, chose %q", len(picked.dialogs), ctl.moved, p.chosen())
	}
}

func TestNotesThatWereNotMovedSayWhy(t *testing.T) {
	for err, says := range map[error]string{
		notesapi.ErrFilesThere:     "settings-notes-same-names",
		notesapi.ErrFolderInItself: "settings-notes-move-inside",
		notesapi.ErrNotWritable:    "settings-notes-not-writable",
		notesapi.ErrNoRoom:         "settings-notes-no-room",
		notesapi.ErrNotKept:        "settings-notes-not-kept",
		errors.New("disk full"):    "settings-notes-not-moved",
	} {
		ctl := someNotes()
		ctl.moveErr = err
		p, picked := notesPanelOf(t, ctl)
		p.pick(picked, otherNotesDir)
		picked.respond(responseConfirm)
		if p.outcome.Text() != worded(says) || p.held.home != usualNotesDir || p.chosen() != usualNotes {
			t.Errorf("%v: says %q of %s", err, p.outcome.Text(), p.held.home)
		}
	}
}

func TestNotesOutOfReachAreNeitherMovedNorLeft(t *testing.T) {
	ctl := someNotes()
	ctl.readErr = errors.New("no such service")
	p, _ := notesPanelOf(t, ctl)
	if !p.state.kind.failed() || p.row.Visible() {
		t.Errorf("another folder is offered in place of %q", p.shows())
	}
	k := testKit(t, "")
	k.notes = func() (notesControl, error) { return nil, errors.New("no bus") }
	if p := newNotesPanel(k); !p.state.kind.failed() || p.row.Visible() {
		t.Errorf("another folder is offered in place of %q without a bus", p.shows())
	}
}

func TestAFolderSetInTheConfigFileSaysSo(t *testing.T) {
	k := testKit(t, "notes:\n  folder: "+otherNotesDir+"\n")
	k.host.env = atHome
	k.pickers = &fakePickers{}
	ctl := someNotes()
	ctl.home, ctl.all = otherNotesDir, nil
	k.notes = func() (notesControl, error) { return ctl, nil }
	p := newNotesPanel(k)
	says := func() string {
		if !p.badge.Visible() {
			return ""
		}
		return p.badge.Text()
	}
	if says() != worded("settings-source-config") {
		t.Errorf("the row says %q", says())
	}
	p.choose(usualNotesDir)
	if says() != worded("settings-source-override") {
		t.Errorf("changed, the row says %q", says())
	}
}

func TestAFolderThatIsGoneCanBeChanged(t *testing.T) {
	ctl := someNotes()
	ctl.readErr = errors.New("no such folder")
	k := testKit(t, "notes:\n  folder: ~/Gone\n")
	k.host.env = atHome
	k.notes = func() (notesControl, error) { return ctl, nil }
	p := newNotesPanel(k)
	if !p.state.kind.failed() || !p.row.Visible() || p.row.Description() != "~/Gone" {
		t.Errorf("it shows %q, %v", p.shows(), p.row.Visible())
	}
	p.choose(otherNotesDir)
	if p.chosen() != otherNotesDir {
		t.Errorf("%q is chosen", p.chosen())
	}
	ctl.readErr = nil
	p.state.runAction()
	if p.state.kind.shown() {
		t.Error("tried again, the page still fails")
	}
	p.close()
	if ctl.closed != 1 {
		t.Errorf("closed the connection %d times", ctl.closed)
	}
}

func TestTheNotesPageFollowsAFolderChosenElsewhere(t *testing.T) {
	const goneDir = "/home/ada/Gone"
	for _, c := range []struct {
		name        string
		dial, read  error
		chosen      string
		says, shows string
	}{
		{"a folder that is there", nil, nil, otherNotesDir, "", "Notes: ~/Documents/Notes"},
		{"a folder that is gone", nil, errors.New("no such folder"), goneDir, "settings-notes-gone", "Gone: ~/Gone"},
		{"without the service", errors.New("no bus"), nil, goneDir, "settings-notes-gone", "Gone: ~/Gone"},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctl := someNotes()
			k := testKit(t, "")
			k.host.env = atHome
			k.notes = func() (notesControl, error) { return ctl, c.dial }
			page := layoutPage(t, k, notesPageID)
			p := firstPart[*notesPanel](t, page)
			was := p.shows()
			if err := k.store.svc.SetByPath(foreignKey, "Asia/Tokyo"); err != nil {
				t.Fatal(err)
			}
			page.refresh()
			if p.shows() != was || p.badge.Visible() || p.usual.shown() {
				t.Errorf("after a change of %s it shows %q, not %q", foreignKey, p.shows(), was)
			}
			ctl.home, ctl.readErr = c.chosen, c.read
			if err := k.store.svc.SetByPath(settingspage.NotesPath, c.chosen); err != nil {
				t.Fatal(err)
			}
			page.refresh()
			if p.shows() != c.shows || !p.row.Visible() || !p.badge.Visible() || !p.usual.shown() {
				t.Errorf("it shows %q, badge %t, want %q", p.shows(), p.badge.Visible(), c.shows)
			}
			if failed := c.says != ""; p.state.kind.failed() != failed || failed && p.state.root.Title() != worded(c.says) {
				t.Errorf("its state says %q", p.state.root.Title())
			}
		})
	}
}

func TestTheFolderOfTheNotesIsFoundOnItsPage(t *testing.T) {
	k := testKit(t, "")
	k.notes = func() (notesControl, error) { return someNotes(), nil }
	win := laidOutPageOf(k, "overview", windowWidth)
	win.request(launch{setting: settingspage.NotesPath})
	if win.pageID != notesPageID {
		t.Errorf("it opens on %q", win.pageID)
	}
}

func TestTheNotesPageMatchesItsGolden(t *testing.T) {
	checkPageGolden(t, notesPageID, func(k *kit) {
		k.host.env = atHome
		k.notes = func() (notesControl, error) {
			n := someNotes()
			n.home = otherNotesDir
			return n, nil
		}
		if err := k.store.set(settingspage.NotesPath, otherNotesDir); err != nil {
			t.Fatal(err)
		}
	})
}
