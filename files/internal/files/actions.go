package files

import (
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/fileops"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/vfs"
	"github.com/stubbedev/lys/files/internal/locale"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/shell/shell/filebrowser"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
)

// menu is the context menu for sel in t: what the place shown lets be
// done with the files selected, or with the folder itself, and the
// browser's selection commands: Select All alone off the files.
func (f *Files) menu(t *tab, sel []filebrowser.Entry) []widget.MenuItem {
	items := f.actions(t, sel)
	if len(sel) == 0 {
		return appendSection(items, t.b.SelectAllItem())
	}
	return appendSection(items, widget.MenuItem{Label: locale.T().Get("files-selection"), Items: t.b.SelectionItems()})
}

// appendSection is items with more after them, a separator between
// when items holds any.
func appendSection(items []widget.MenuItem, more ...widget.MenuItem) []widget.MenuItem {
	if len(items) > 0 {
		items = append(items, widget.MenuSeparator())
	}
	return append(items, more...)
}

// fileCommands are what the file view's menu and its keys run on the
// files of the tab showing, each enabled exactly while it applies there
// (syncFileCommands).
type fileCommands struct {
	cut, copy, paste, rename, trash, remove, newFolder, properties *widget.Action
}

func (f *Files) newFileCommands() fileCommands {
	on := func(name string, run func(*tab)) *widget.Action {
		return widget.NewAction(name, func() { run(f.active()) })
	}
	return fileCommands{
		cut:        on("cut", func(t *tab) { f.clip(t, transfer.ActionMove) }),
		copy:       on("copy", func(t *tab) { f.clip(t, transfer.ActionCopy) }),
		paste:      on("paste", f.paste),
		rename:     on("rename", f.rename),
		trash:      on("trash", func(t *tab) { f.trash(t, t.paths()) }),
		remove:     on("delete", func(t *tab) { f.askDelete(t, t.paths(), "files-delete-body") }),
		newFolder:  on("new-folder", func(t *tab) { t.prompt.ask(newFolder) }),
		properties: on("properties", func(t *tab) { f.properties(t.targets()) }),
	}
}

// syncFileCommands enables each file command exactly while it applies
// to t and what the clipboard holds now, which nothing announces, so
// the menu and the keys sync as they run.
func (f *Files) syncFileCommands(t *tab) {
	c, sel, virtual := f.fileCmd, len(t.b.Selected()), t.virtual()
	c.cut.SetEnabled(!virtual && sel > 0)
	c.copy.SetEnabled(sel > 0)
	c.paste.SetEnabled(!virtual && slices.ContainsFunc(pasteMimes, f.cfg.Host.Clipboard().Offers))
	c.rename.SetEnabled(!virtual && sel == 1)
	c.trash.SetEnabled(!virtual && sel > 0)
	c.remove.SetEnabled(sel > 0 && (!virtual || t.inTrash()))
	c.newFolder.SetEnabled(!virtual)
	c.properties.SetEnabled(len(t.targets()) > 0)
}

// actions is what the place t shows lets be done with sel, or with the
// folder itself.
func (f *Files) actions(t *tab, sel []filebrowser.Entry) []widget.MenuItem {
	f.syncFileCommands(t)
	tr := locale.T()
	c := f.fileCmd
	paths := entryPaths(sel)
	item := func(id string, do func()) widget.MenuItem { return widget.MenuItem{Label: tr.Get(id), OnClick: do} }
	command := func(id string, a *widget.Action) widget.MenuItem { return widget.ActionItem(tr.Get(id), a) }
	switch {
	case t.inTrash() && len(sel) == 0:
		return []widget.MenuItem{item("files-empty-trash", f.confirmEmptyTrash)}
	case t.inTrash():
		return []widget.MenuItem{
			item("files-restore", func() { f.restore(paths) }),
			command("files-delete", c.remove),
			widget.MenuSeparator(),
			item("files-copy-path", func() { f.copyPaths(paths) }),
		}
	case len(sel) == 0 && t.virtual():
		return nil
	case len(sel) == 0 && vfs.IsRemote(t.b.Dir()):
		return []widget.MenuItem{
			command("files-paste", c.paste),
			widget.MenuSeparator(),
			command("files-new-folder", c.newFolder),
			item("files-new-file", func() { t.prompt.ask(newFile) }),
			widget.MenuSeparator(),
			item("files-copy-path", func() { f.copyPaths([]string{t.b.Dir()}) }),
		}
	case len(sel) == 0:
		return []widget.MenuItem{
			command("files-paste", c.paste),
			widget.MenuSeparator(),
			command("files-new-folder", c.newFolder),
			item("files-new-file", func() { t.prompt.ask(newFile) }),
			widget.MenuSeparator(),
			item("files-terminal", func() { f.cfg.Host.OpenTerminal(t.b.Dir()) }),
			item("files-copy-path", func() { f.copyPaths([]string{t.b.Dir()}) }),
			command("files-properties", c.properties),
		}
	}
	items := []widget.MenuItem{item("files-open", func() { f.open(t, sel) })}
	if !slices.ContainsFunc(sel, func(e filebrowser.Entry) bool { return !e.IsDir }) {
		items = append(items, item("files-open-in-new-tab", func() {
			for _, p := range slices.Backward(paths) {
				f.openBehind(p)
			}
		}))
	}
	items = append(items, f.openWith(sel), widget.MenuSeparator())
	if !t.virtual() {
		items = append(items, command("files-cut", c.cut))
	}
	items = append(items, command("files-copy", c.copy))
	if !t.virtual() {
		items = append(items, command("files-rename", c.rename),
			widget.MenuSeparator(),
			command("files-trash", c.trash),
			command("files-delete", c.remove),
		)
	}
	if more := f.archiveItems(t, sel); len(more) > 0 {
		items = append(append(items, widget.MenuSeparator()), more...)
	}
	items = append(items, widget.MenuSeparator(), item("files-copy-path", func() { f.copyPaths(paths) }))
	if vfs.IsRemote(t.b.Dir()) {
		return items
	}
	if len(sel) == 1 && sel[0].IsDir {
		items = append(items, item("files-terminal", func() { f.cfg.Host.OpenTerminal(sel[0].Path) }))
	}
	return append(items, command("files-properties", c.properties))
}

// open opens the folder of the first folder selected in t, and every
// file selected in its default app.
func (f *Files) open(t *tab, sel []filebrowser.Entry) {
	navigated := false
	for _, e := range sel {
		switch {
		case !e.IsDir:
			f.openFile(e.Path)
		case !navigated:
			navigated = true
			t.b.GoTo(e.Path)
		default:
			f.newTab(e.Path, nil)
		}
	}
}

// launch opens paths in a: a file on a network location as a followed
// copy (openRemote), each in a launch of its own once fetched, the
// local files together.
func (f *Files) launch(a desktopentry.App, paths []string) {
	var local []string
	for _, p := range paths {
		if !vfs.IsRemote(p) {
			local = append(local, p)
			continue
		}
		f.openRemote(p, func(copied string) { f.cfg.Host.Launch(a, []string{copied}) })
	}
	if len(local) > 0 {
		f.cfg.Host.Launch(a, local)
	}
}

// openWith is the Open With submenu: the apps that open the type of
// the files selected, which all share it, else none.
func (f *Files) openWith(sel []filebrowser.Entry) widget.MenuItem {
	tr := locale.T()
	sub := widget.MenuItem{Label: tr.Get("files-open-with")}
	mimeType := f.sharedType(sel)
	var apps []widget.MenuItem
	if mimeType != "" {
		paths := entryPaths(sel)
		for _, a := range f.cfg.Host.Apps(mimeType) {
			apps = append(apps, widget.MenuItem{Label: a.DisplayName(), OnClick: func() { f.launch(a, paths) }})
		}
	}
	if len(apps) == 0 {
		apps = []widget.MenuItem{{Label: tr.Get("files-no-apps"), Disabled: true}}
	}
	sub.Items = apps
	return sub
}

// sharedType is the type every entry of sel has, as its name says,
// "" when they differ.
func (f *Files) sharedType(sel []filebrowser.Entry) string {
	shared := ""
	for i, e := range sel {
		mimeType := mediatype.Directory
		if !e.IsDir {
			mimeType = f.cfg.Browser.MIME.TypeByName(e.Name())
		}
		if i > 0 && mimeType != shared {
			return ""
		}
		shared = mimeType
	}
	return shared
}

// clip puts the files selected in t on the clipboard, cut to move where
// they are pasted, or copied.
func (f *Files) clip(t *tab, action transfer.Action) {
	paths := t.paths()
	content := filebrowser.FilesContent(paths, action)
	if action != transfer.ActionMove {
		f.write(content)
		return
	}
	content.Replaced = func() { f.showCut(nil) }
	if f.write(content) {
		f.showCut(paths)
	}
}

// showCut shows the files at paths as cut in every tab, and no others.
func (f *Files) showCut(paths []string) {
	f.cut = paths
	for _, t := range f.tabs {
		t.b.SetCut(paths)
	}
}

// copyPaths puts paths on the clipboard as text, a line each.
func (f *Files) copyPaths(paths []string) { f.write(transfer.Text(strings.Join(paths, "\n"))) }

// write puts content on the clipboard and reports whether it is there,
// saying so when it is not.
func (f *Files) write(content transfer.Content) bool {
	if err := f.cfg.Host.Clipboard().Write(content); err != nil {
		log.Printf("files: write the clipboard: %v", err)
		f.cfg.Host.Toast(locale.T().Get("files-clipboard-failed"), nil)
		return false
	}
	return true
}

// pasteMimes are the clipboard types a paste reads, best first: GNOME's
// form, which says whether the files were cut, then a plain uri list.
var pasteMimes = []string{filebrowser.GnomeCopiedFiles, mediatype.URIList}

// errNothingToPaste is a clipboard that holds no local file.
var errNothingToPaste = errors.New("the clipboard holds no file")

// clipped is what a paste found on the clipboard: the files, and
// whether they move, cut, or are copied.
type clipped struct {
	paths  []string
	action transfer.Action
}

// parseClipped reads the files a clipboard payload of mime names.
func parseClipped(mime string, data []byte) (clipped, error) {
	switch mime {
	case filebrowser.GnomeCopiedFiles:
		op, rest, _ := strings.Cut(string(data), "\n")
		c := clipped{action: transfer.ActionCopy}
		switch strings.TrimSpace(op) {
		case "cut":
			c.action = transfer.ActionMove
		case "copy":
		default:
			return clipped{}, fmt.Errorf("%s names the operation %q", mime, op)
		}
		c.paths = filebrowser.URILocations(transfer.ParseURIList([]byte(rest)))
		if len(c.paths) == 0 {
			return clipped{}, errNothingToPaste
		}
		return c, nil
	case mediatype.URIList:
		paths := filebrowser.URILocations(transfer.ParseURIList(data))
		if len(paths) == 0 {
			return clipped{}, errNothingToPaste
		}
		return clipped{paths: paths, action: transfer.ActionCopy}, nil
	}
	return clipped{}, fmt.Errorf("the clipboard offers %q, no file type", mime)
}

// paste copies the files on the clipboard into the folder t shows, or
// moves them when they were cut.
func (f *Files) paste(t *tab) {
	dir := t.b.Dir()
	f.cfg.Host.Clipboard().Read(pasteMimes, func(data []byte, mime string, err error) {
		f.cfg.Host.Invoke(func() {
			if err == nil {
				var got clipped
				if got, err = parseClipped(mime, data); err == nil {
					if got.action == transfer.ActionMove {
						f.showCut(nil)
					}
					f.transfer(got.paths, dir, got.action)
					return
				}
			}
			log.Printf("files: paste into %s: %v", dir, err)
			f.cfg.Host.Toast(locale.T().Get("files-paste-empty"), nil)
		})
	})
}

// transfer copies paths into dir, or moves them.
func (f *Files) transfer(paths []string, dir string, action transfer.Action) {
	if action == transfer.ActionMove {
		f.jobs.start(moving, fileops.Move{Sources: paths, Dest: dir, Mounts: f.mounts()}, f.pushUndo)
		return
	}
	f.jobs.start(copying, fileops.Copy{Sources: paths, Dest: dir, Mounts: f.mounts()}, f.pushUndo)
}

// dragActions are what rows dragged out of a tab offer: to be copied
// or moved.
const dragActions = transfer.ActionCopy | transfer.ActionMove

// drop copies or moves files dropped into the folder into. A drag from
// another app goes as the drop finished: its modifiers reach that app,
// and through it the compositor's negotiation. A drag of the file
// manager's own rows, whose modifiers it holds itself, goes as
// dropAction picks from them.
func (f *Files) drop(paths []string, into string, how widget.Dropped) {
	if filebrowser.VirtualLocation(into) {
		return
	}
	if !how.Own {
		f.transfer(paths, into, how.Action)
		return
	}
	mods := f.cfg.Host.HeldMods()
	offLoop(f, func() bool { return sameVolume(into, paths) }, func(same bool) {
		f.transfer(paths, into, dropAction(mods, same))
	})
}

// dropAction is what a drop of the file manager's own rows does: Shift
// moves and Ctrl copies, as GTK file managers do, and with neither the
// files move within one filesystem and copy across.
func dropAction(mods app.Mods, same bool) transfer.Action {
	switch {
	case mods&app.ModShift != 0 && mods&app.ModCtrl == 0:
		return transfer.ActionMove
	case mods&app.ModCtrl != 0:
		return transfer.ActionCopy
	case same:
		return transfer.ActionMove
	}
	return transfer.ActionCopy
}

// rename edits the name of the one file selected in t in its row.
func (f *Files) rename(t *tab) {
	path, mounts := t.paths()[0], f.mounts()
	t.b.Rename(path, func(name string) {
		offLoop(f, func() renamed {
			u, err := fileops.Rename(mounts, path, name)
			return renamed{u, err}
		}, func(r renamed) {
			if r.err != nil {
				log.Printf("files: %v", r.err)
				f.cfg.Host.Toast(locale.T().Get("files-rename-failed", i18n.Str("name", vfs.Base(path))), nil)
				return
			}
			f.pushUndo(r.undo)
			t.b.Reveal(vfs.Dir(path), []string{vfs.Join(vfs.Dir(path), name)})
		})
	})
}

// renamed is how a rename went.
type renamed struct {
	undo *fileops.Undo
	err  error
}

// trash moves paths to the trash, saying so with an Undo; a network
// location has none, so files there are deleted for good once the user
// agrees, as the dialog asking says.
func (f *Files) trash(t *tab, paths []string) {
	if slices.ContainsFunc(paths, vfs.IsRemote) {
		f.askDelete(t, paths, "files-delete-no-trash-body")
		return
	}
	f.jobs.start(trashing, fileops.Trash{Bin: f.cfg.Bin, Paths: paths}, func(u *fileops.Undo) {
		f.pushUndo(u)
		f.cfg.Host.Toast(locale.T().Get("files-trashed", i18n.Int("count", int64(len(paths))), i18n.Str("name", vfs.Base(paths[0]))), func() { f.runUndo(u) })
	})
}

// The delete dialogs' responses.
const (
	answerDelete = "delete"
	answerEmpty  = "empty"
)

// askDelete asks, saying body, before removing paths for good.
func (f *Files) askDelete(t *tab, paths []string, body string) {
	tr := locale.T()
	shown := map[string]string{}
	for _, e := range t.b.Selected() {
		shown[e.Path] = e.Name()
	}
	name, ok := shown[paths[0]]
	if !ok {
		name = vfs.Base(paths[0])
	}
	f.cfg.Host.Ask(Question{
		Title: tr.Get("files-delete-title", i18n.Int("count", int64(len(paths))), i18n.Str("name", name)),
		Body:  tr.Get(body),
		Buttons: []app.DialogButton{
			{Label: tr.Get("files-cancel"), Response: app.ResponseCancel, Role: app.ButtonRoleCancel},
			{Label: tr.Get("files-delete-confirm"), Response: answerDelete, Role: app.ButtonRoleDefault, Appearance: app.AppearanceDestructive},
		},
		Default: app.ResponseCancel, Cancel: app.ResponseCancel,
		Answer: func(response string) {
			if response == answerDelete {
				f.jobs.start(deleting, fileops.Delete{Paths: slices.Clone(paths), Mounts: f.mounts()}, nil)
			}
		},
	})
}

// confirmEmptyTrash asks before emptying the trash.
func (f *Files) confirmEmptyTrash() {
	tr := locale.T()
	f.cfg.Host.Ask(Question{
		Title: tr.Get("files-empty-title"),
		Body:  tr.Get("files-delete-body"),
		Buttons: []app.DialogButton{
			{Label: tr.Get("files-cancel"), Response: app.ResponseCancel, Role: app.ButtonRoleCancel},
			{Label: tr.Get("files-empty-trash"), Response: answerEmpty, Role: app.ButtonRoleDefault, Appearance: app.AppearanceDestructive},
		},
		Default: app.ResponseCancel, Cancel: app.ResponseCancel,
		Answer: func(response string) {
			if response == answerEmpty {
				f.jobs.start(emptying, fileops.EmptyTrash{Dirs: f.trashDirs()}, nil)
			}
		},
	})
}

// trashDirs are the trash directories the Trash place lists.
func (f *Files) trashDirs() []string {
	if f.cfg.Browser.TrashDirs == nil {
		return nil
	}
	return f.cfg.Browser.TrashDirs()
}

// restore puts the trashed files at paths back where they were.
func (f *Files) restore(paths []string) {
	dirs := f.trashDirs()
	offLoop(f, func() error { return restoreTrashed(dirs, paths) }, func(err error) {
		if err != nil {
			log.Printf("files: %v", err)
			f.cfg.Host.Toast(locale.T().Get("files-restore-failed"), nil)
		}
	})
}

// restoreTrashed restores the items of the trash dirs whose files are
// at paths; a path no item has is an error.
func restoreTrashed(dirs, paths []string) error {
	items, err := fileops.List(dirs)
	if err != nil {
		return fmt.Errorf("restore from the trash: %w", err)
	}
	trashed := make(map[string]fileops.Item, len(items))
	for _, it := range items {
		trashed[it.Path()] = it
	}
	var errs []error
	for _, p := range paths {
		it, ok := trashed[p]
		if !ok {
			errs = append(errs, fmt.Errorf("restore %s: the trash holds no such file", p))
			continue
		}
		errs = append(errs, fileops.Restore(it))
	}
	return errors.Join(errs...)
}
