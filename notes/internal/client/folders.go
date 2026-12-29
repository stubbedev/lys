package client

import (
	"context"
	"errors"
	"path"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/asking"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/notes/internal/client/locale"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/ui/widget"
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
	{notesapi.ErrNoSuchVersion, "notes-version-gone"},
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

// question asks for the name of a folder.
type question = asking.Name[notesapi.Token]

func (c *Client) askName(q question) {
	q.Refused = reason
	asking.ForName(asking.Asker{Metrics: c.cfg.Metrics, Host: c.cfg.Host, Life: c.ctx, Timeout: callTimeout, Log: c.cfg.Log}, q)
}

// createFolder makes a folder in the one that is listed.
func (c *Client) createFolder() {
	in, _ := c.listedFolder()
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
		Anchor: c.side.anchor(), Title: title, Verb: t.Get("notes-create"),
		Answer: func(ctx context.Context, name string) (notesapi.Token, error) {
			return c.cfg.Service.CreateFolder(ctx, path.Join(in, name))
		},
		Done: func(name string, undo notesapi.Token) {
			folder := path.Join(in, name)
			c.history.Add(t.Get("notes-folder-made", i18n.Str("folder", name)), undo)
			c.show(Place{Kind: PlaceFolder, Name: folder})
			c.readPlaces()
			made(folder)
		},
	})
}

func (c *Client) renameFolder() {
	was, ok := c.listedFolder()
	if !ok {
		return
	}
	renamed := func(name string) string { return path.Join(path.Dir(was), name) }
	t := locale.T()
	c.askName(question{
		Anchor: c.side.anchor(), Title: t.Get("notes-rename-folder"), Verb: t.Get("notes-rename"), Was: path.Base(was),
		Answer: func(ctx context.Context, name string) (notesapi.Token, error) {
			c.cfg.Desk.Save()
			return c.cfg.Service.RenameFolder(ctx, was, renamed(name))
		},
		Done: func(name string, undo notesapi.Token) {
			c.history.Add(t.Get("notes-folder-renamed", i18n.Str("folder", name)), undo)
			c.show(Place{Kind: PlaceFolder, Name: renamed(name)})
			c.readPlaces()
		},
	})
}

func (c *Client) deleteFolder() {
	folder, ok := c.listedFolder()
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
			items = append(items, widget.MenuItem{Label: label, Icon: c.cfg.Icon(symbolic.Folder), OnClick: func() { c.move(ids, folder) }})
		}
	}
	add(t.Get("notes-top-folder"), "")
	for _, f := range c.folders {
		add(f.Path, f.Path)
	}
	if len(items) > 0 {
		items = append(items, widget.MenuSeparator())
	}
	items = append(items, widget.MenuItem{Label: t.Get("notes-new-folder"), Icon: c.cfg.Icon(symbolic.FolderPlus), OnClick: func() {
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
