package settings

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/settingspage"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	notesPageID = "notes"
	// responseLeave is the response of leaving the notes where they are.
	responseLeave = "leave"
	// usualNotes is the choice of the folder that notes are in unless another
	// was chosen.
	usualNotes = ""
)

// notesControl is what the page asks of lys-notes.
type notesControl interface {
	Home(ctx context.Context) (string, error)
	MoveHome(ctx context.Context, to string) (string, error)
	List(ctx context.Context, v notesapi.View, after notesapi.Place, limit uint32) ([]notesapi.Entry, error)
	Changes(ctx context.Context) (ticks <-chan struct{}, stop func() error, err error)
	Close() error
}

type notesConnection struct {
	notesapi.Client
	conn *dbus.Conn
}

// Close implements notesControl.
func (c notesConnection) Close() error { return c.conn.Close() }

func openNotes() (notesControl, error) {
	conn, err := dialSession()
	if err != nil {
		return nil, err
	}
	return notesConnection{notesapi.NewClient(conn), conn}, nil
}

func notesPage(*config.Config) pageSpec {
	const folder = "settings-section-notes-folder"
	return pageSpec{
		id: notesPageID, navKey: "settings-nav-notes", icon: symbolic.SquarePen,
		header:  "settings-page-notes",
		lead:    func(k *kit) widget.Widget { return newNotesPanel(k).widget() },
		panel:   []panelSetting{{settingspage.NotesPath, "settings-notes-folder", folder}},
		related: linksTo(pageLink{launcherSourcesPageID, "settings-notes-link-launcher"}),
	}
}

// notesPanel chooses the folder that the notes are in.
type notesPanel struct {
	onBox
	k       *kit
	live    followed[notesControl]
	user    string
	row     *settingRow
	badge   *widget.Badge
	usual   resetButton
	state   *cardState
	outcome *inlineState
	held    notesHeld
	// failed is why held was last not read, nil once it was.
	failed error
}

// notesHeld is where the notes are, and whether there are any.
type notesHeld struct {
	home string
	any  bool
}

func newNotesPanel(k *kit) *notesPanel {
	p := &notesPanel{k: k, state: k.cardState(), outcome: k.inlineState()}
	p.user, _ = k.host.env.Home()
	p.root = rootBox{sectionStack(), owned{p}}
	p.root.AddClass("notes-settings")
	p.usual = k.resetButton("settings-notes-usual", func() { p.choose(usualNotes) })
	change := k.iconTextButton(symbolic.FolderOpen, locale.T().Get("settings-notes-change"), func() {
		if k.pickers != nil {
			k.pickers.openFolder(p.choose)
		}
	})
	tools := gapBox(widget.Row)
	tools.AppendAligned(p.usual.button, false, widget.AlignCenter)
	tools.AppendAligned(change, false, widget.AlignCenter)
	p.row = k.row("", "").withControl(tools)
	p.badge = k.badge("")
	p.row.AddTitleSuffix(p.badge)
	p.row.SetMedia(k.icon(symbolic.Folder), widget.MediaTile)
	card := widget.NewItemGroup()
	card.Append(p.state.widget())
	card.Append(p.row)
	p.root.Append(p.outcome.widget(), false)
	p.root.Append(newSection(k, "settings-section-notes-folder", card), false)
	p.state.Loading(locale.T().Get("settings-notes-reading"))
	p.show(notesHeld{})
	p.open()
	return p
}

func (p *notesPanel) open() { p.live.open(p.k, p.k.notes, p.load, p.unread) }

func (p *notesPanel) close() { p.live.close() }

// configChanged shows where the notes are now that another folder may be chosen.
func (p *notesPanel) configChanged() {
	switch {
	case p.live.at != nil:
		p.load()
	case p.failed != nil:
		p.unread(p.failed)
	}
}

// chosen is the folder that was chosen.
func (p *notesPanel) chosen() string {
	at, _ := p.k.store.value(settingspage.NotesPath).(string)
	return at
}

func (p *notesPanel) load() {
	ask(p.k, &p.live, func(ctx context.Context, ctl notesControl) (notesHeld, error) {
		home, err := ctl.Home(ctx)
		if err != nil {
			return notesHeld{}, err
		}
		some, err := ctl.List(ctx, notesapi.View{Kind: notesapi.All}, notesapi.Place{}, 1)
		return notesHeld{home, len(some) > 0}, err
	}, func(held notesHeld, err error) {
		if err != nil {
			p.unread(err)
			return
		}
		p.failed = nil
		p.state.Clear()
		p.show(held)
	})
}

// unread offers another folder only where the one that was chosen is gone, which
// is why there are no notes to read or to move.
func (p *notesPanel) unread(err error) {
	p.failed = err
	retry := p.load
	if p.live.at == nil {
		retry = p.open
	}
	chosen, says := xdg.ExpandHome(p.chosen(), p.user), "settings-notes-unread"
	if chosen != usualNotes {
		if _, gone := p.k.host.files.Stat(chosen); errors.Is(gone, fs.ErrNotExist) {
			says = "settings-notes-gone"
		} else {
			chosen = ""
		}
	}
	p.state.Error(locale.T().Get(says), err, retry)
	p.show(notesHeld{home: chosen})
}

func (p *notesPanel) show(held notesHeld) {
	p.held = held
	p.row.SetVisible(held.home != "")
	p.row.SetTitle(filepath.Base(held.home))
	p.row.SetDescription(p.k.homePath(held.home))
	src := p.k.store.source(settingspage.NotesPath)
	src.showOn(p.badge)
	p.usual.show(src.reset)
}

// choose has the notes be in the folder of a choice, once the user said what
// becomes of those there are.
func (p *notesPanel) choose(to string) {
	switch {
	case to == p.held.home:
		return
	case !p.held.any:
		p.leave(to)
		return
	}
	t := locale.T()
	called := t.Get("settings-notes-usual-folder")
	if to != usualNotes {
		called = p.k.homePath(to)
	}
	_, err := p.k.openDialog("move the notes", dialogSpec{
		title:       t.Get("settings-notes-move-title"),
		description: t.Get("settings-notes-move-description", i18n.Str("from", p.k.homePath(p.held.home)), i18n.Str("to", called)),
		actions:     []dialogAction{{label: t.Get("settings-notes-leave"), response: responseLeave, kind: actionPlain}},
		apply:       t.Get("settings-notes-move-confirm"), applyIcon: symbolic.FolderOpen,
		onResponse: func(r string) {
			switch r {
			case responseConfirm:
				p.move(to)
			case responseLeave:
				p.leave(to)
			}
		},
	})
	if err != nil {
		p.outcome.Result(t.Get("settings-notes-not-moved"), err)
	}
}

// leave has other notes be shown, those in the folder of a choice.
func (p *notesPanel) leave(to string) {
	p.outcome.Result(locale.T().Get("settings-notes-not-changed"), p.k.store.set(settingspage.NotesPath, to))
	p.load()
}

func (p *notesPanel) move(to string) {
	p.outcome.Loading(locale.T().Get("settings-notes-moving"))
	askWithin(p.k, &p.live, notesapi.MoveTimeout, func(ctx context.Context, ctl notesControl) (string, error) { return ctl.MoveHome(ctx, to) }, func(_ string, err error) {
		p.outcome.Result(locale.T().Get(notMoved(err)), err)
		p.load()
	})
}

// refusals are the messages of why notes are not moved.
var refusals = []struct {
	err  error
	says string
}{
	{notesapi.ErrFilesThere, "settings-notes-same-names"},
	{notesapi.ErrFolderInItself, "settings-notes-move-inside"},
	{notesapi.ErrNotWritable, "settings-notes-not-writable"},
	{notesapi.ErrNoRoom, "settings-notes-no-room"},
	{notesapi.ErrNotKept, "settings-notes-not-kept"},
}

// notMoved is the message of why the notes were not moved.
func notMoved(err error) string {
	for _, r := range refusals {
		if errors.Is(err, r.err) {
			return r.says
		}
	}
	return "settings-notes-not-moved"
}
