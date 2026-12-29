package client

import (
	"context"
	"errors"
	"path"
	"strings"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/notes/internal/client/locale"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// reasons are why the service refuses a change.
var reasons = []struct {
	err     error
	message string
}{
	{notesapi.ErrNotAFolder, "notes-refused-name"},
	{notesapi.ErrHiddenFolder, "notes-refused-hidden"},
	{notesapi.ErrNameTooLong, "notes-refused-long"},
	{notesapi.ErrFolderExists, "notes-refused-exists"},
	{notesapi.ErrFolderInItself, "notes-refused-itself"},
	{notesapi.ErrNoSuchFolder, "notes-refused-gone"},
	{notesapi.ErrPictureThere, "notes-refused-picture"},
	{notesapi.ErrNoSuchNote, "notes-gone-elsewhere"},
}

// reason says why a change was not made.
func reason(err error) string {
	for _, r := range reasons {
		if errors.Is(err, r.err) {
			return locale.T().Get(r.message)
		}
	}
	return locale.T().Get("notes-change-failed")
}

// question asks for a name under anchor. It stays open with the reason for as
// long as the name is refused.
type question struct {
	anchor widget.Boundser
	title  string
	verb   string
	was    string
	// answer makes the change of a name, and done goes on from it.
	answer func(ctx context.Context, name string) (notesapi.Token, error)
	done   func(name string, undo notesapi.Token)
}

func (c *Client) askName(q question) {
	cfg := c.cfg
	entry := widget.NewEntry(cfg.Face(styling.Body), 0)
	entry.SetText(q.was)
	entry.SelectAll()
	entry.SetAccessibleName(q.title)
	title := widget.NewLabel(cfg.Face(styling.Body), q.title, 0)
	title.AddClass(css.Heading)
	problem := widget.NewLabel(cfg.Face(styling.Caption), "", 0)
	problem.AddClass(css.Caption, css.Error)
	problem.SetWrap(true)
	problem.SetVisible(false)
	apply := widget.NewButton(widget.NewLabel(cfg.Face(styling.Body), q.verb, 0), 0, 0)
	apply.AddClass(css.SuggestedAction)
	line := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceSM), 0)
	line.AppendAligned(entry, true, widget.AlignCenter)
	line.AppendAligned(apply, false, widget.AlignCenter)
	card := widget.NewBox(widget.Column, cfg.Space(tokens.SpaceSM), cfg.Space(tokens.SpaceMD))
	card.AddClass("notes-question")
	card.SetSizeRequest(cfg.Px(promptW), 0)
	card.Append(title, false)
	card.Append(line, false)
	card.Append(problem, false)
	dismiss, err := cfg.Host.Popover(app.PopoverConfig{Anchor: q.anchor, Content: card, Focus: entry, Align: app.PopoverStart, Gap: widget.PopoverGap()})
	if err != nil {
		cfg.Log.Printf("notes: %v", err)
		return
	}
	asking := false
	submit := func() {
		name := strings.TrimSpace(entry.Text())
		if asking || name == "" {
			return
		}
		asking = true
		ask(c, func(ctx context.Context) (notesapi.Token, error) { return q.answer(ctx, name) }, func(t notesapi.Token, err error) {
			asking = false
			if err != nil {
				cfg.Log.Printf("notes: %v", err)
				problem.SetText(reason(err))
				problem.SetVisible(true)
				return
			}
			dismiss()
			q.done(name, t)
		})
	}
	entry.OnActivate = func(string) { submit() }
	apply.OnClick = submit
}

// createFolder makes a folder in the one that is listed.
func (c *Client) createFolder() {
	in, _ := c.side.picked()
	c.askFolder(in, func(string) {})
}

// askFolder makes a folder in another and then tells its path.
func (c *Client) askFolder(in string, made func(folder string)) {
	t := locale.T()
	title := t.Get("notes-new-folder")
	if in != "" {
		title = t.Get("notes-new-folder-in", i18n.Str("folder", path.Base(in)))
	}
	c.askName(question{
		anchor: c.side.anchor(), title: title, verb: t.Get("notes-create"),
		answer: func(ctx context.Context, name string) (notesapi.Token, error) {
			return c.cfg.Service.CreateFolder(ctx, path.Join(in, name))
		},
		done: func(name string, undo notesapi.Token) {
			folder := path.Join(in, name)
			c.history.Add(t.Get("notes-folder-made", i18n.Str("folder", name)), undo)
			c.show(Place{Kind: PlaceFolder, Name: folder})
			c.readPlaces()
			made(folder)
		},
	})
}

func (c *Client) renameFolder() {
	was, ok := c.side.picked()
	if !ok {
		return
	}
	renamed := func(name string) string { return path.Join(path.Dir(was), name) }
	t := locale.T()
	c.askName(question{
		anchor: c.side.anchor(), title: t.Get("notes-rename-folder"), verb: t.Get("notes-rename"), was: path.Base(was),
		answer: func(ctx context.Context, name string) (notesapi.Token, error) {
			c.cfg.Desk.Save()
			return c.cfg.Service.RenameFolder(ctx, was, renamed(name))
		},
		done: func(name string, undo notesapi.Token) {
			c.history.Add(t.Get("notes-folder-renamed", i18n.Str("folder", name)), undo)
			c.show(Place{Kind: PlaceFolder, Name: renamed(name)})
			c.readPlaces()
		},
	})
}

func (c *Client) deleteFolder() {
	folder, ok := c.side.picked()
	if !ok {
		return
	}
	c.cfg.Desk.Settled(func() {
		c.change(locale.T().Get("notes-folder-deleted", i18n.Str("folder", path.Base(folder))), func(ctx context.Context) (notesapi.Token, error) {
			return c.cfg.Service.DeleteFolder(ctx, folder)
		})
	})
}

// chooseFolder asks where to move the note to.
func (c *Client) chooseFolder() {
	e, ok := c.picked()
	if !ok {
		return
	}
	t := locale.T()
	ids := []notesapi.ID{e.ID}
	items := make([]widget.MenuItem, 0, len(c.folders)+3)
	add := func(label, folder string) {
		if folder != e.ID.Folder() {
			items = append(items, widget.MenuItem{Label: label, OnClick: func() { c.move(ids, folder) }})
		}
	}
	add(t.Get("notes-top-folder"), "")
	for _, f := range c.folders {
		add(f.Path, f.Path)
	}
	if len(items) > 0 {
		items = append(items, widget.MenuSeparator())
	}
	items = append(items, widget.MenuItem{Label: t.Get("notes-new-folder"), OnClick: func() {
		c.askFolder("", func(folder string) { c.move(ids, folder) })
	}})
	c.menuAt(c.list.anchor(), items)
}

func (c *Client) menuAt(anchor widget.Boundser, items []widget.MenuItem) {
	widget.OpenMenu(c.root, anchor, c.cfg.Face(styling.Body), items, widget.MenuOptions{Gap: widget.PopoverGap()})
}

func (c *Client) move(ids []notesapi.ID, folder string) {
	name := folder
	if name == "" {
		name = locale.T().Get("notes-top-folder")
	}
	c.cfg.Desk.Save()
	c.change(locale.T().Get("notes-moved", i18n.Str("folder", name)), func(ctx context.Context) (notesapi.Token, error) {
		m, err := c.cfg.Service.Move(ctx, ids, folder)
		return m.Undo, err
	})
}
