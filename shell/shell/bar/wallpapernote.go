package bar

import (
	"context"
	"slices"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/preview"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/link"
	"github.com/stubbedev/lys/lib/logutil"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/shell/service/launcher/rowid"
	"github.com/stubbedev/lys/shell/service/wallnote"
	uidoc "github.com/stubbedev/lys/ui/document"
	"github.com/stubbedev/lys/ui/widget"
)

// startWallNote follows the note on the wallpaper on the session bus conn, none
// without one.
func startWallNote(ctx *ModuleContext, conn *dbus.Conn) func() {
	if conn == nil {
		return func() {}
	}
	failed := logutil.Logged("the note on the wallpaper")
	write := ctx.WriteConfig
	ctx.WallNote = wallnote.Follow(notesapi.NewClient(conn), func(r notesapi.Renamed) {
		if write != nil {
			write([]config.Change{renamedOnWall(r)}, func(err error) {
				if err != nil {
					failed(err)
				}
			})
		}
	}, failed)
	ctx.NoteWindow = notesapi.NewApp(conn)
	return ctx.WallNote.Close
}

// renamedOnWall has the config go on with the new name of the note.
func renamedOnWall(r notesapi.Renamed) config.Change {
	return config.Change{Path: config.WallpaperWidgetNotePath, To: func(cur *config.Config) (any, bool) {
		return string(r.To), cur.Wallpaper.Widgets.Note == string(r.From)
	}}
}

// noteWall has a note on the wallpaper through the config.
type noteWall struct {
	current func() *config.Config
	write   configWrite
}

// Shown implements search.NoteWall.
func (w noteWall) Shown() notesapi.ID { return notesapi.ID(w.current().Wallpaper.Widgets.NoteShown()) }

// Put implements search.NoteWall.
func (w noteWall) Put(ctx context.Context, id notesapi.ID) error {
	return writeConfig(ctx, w.write, config.Set(config.WallpaperWidgetNotePath, string(id)), widgetsChange(func(shown []config.WallpaperWidget) []config.WallpaperWidget {
		if slices.Contains(shown, config.WallpaperNote) {
			return shown
		}
		return append(slices.Clone(shown), config.WallpaperNote)
	}))
}

// TakeOff implements search.NoteWall.
func (w noteWall) TakeOff(ctx context.Context) error {
	return writeConfig(ctx, w.write, config.Set(config.WallpaperWidgetNotePath, ""), widgetsChange(func(shown []config.WallpaperWidget) []config.WallpaperWidget {
		return slices.DeleteFunc(slices.Clone(shown), func(k config.WallpaperWidget) bool { return k == config.WallpaperNote })
	}))
}

func widgetsChange(next func([]config.WallpaperWidget) []config.WallpaperWidget) config.Change {
	return config.Change{Path: config.WallpaperWidgetsPath, To: func(cur *config.Config) (any, bool) {
		return config.Encode(next(cur.Wallpaper.Widgets.Show)), true
	}}
}

// noteTextMaxRem is how much of a note the wallpaper shows at once; the rest
// scrolls.
const noteTextMaxRem = 20

func (w *dayWidgets) noteCard(n wallnote.Note) widget.Widget {
	title := n.Title
	switch {
	case n.State != wallnote.There:
		title = n.ID.Stem()
	case title == "":
		title = shelllocale.T("launcher-note-untitled")
	}
	switch {
	case n.State == wallnote.Deleted:
		return w.card(symbolic.FileText, title, dropdownGroup(w.deletedNote()...))
	case n.State == wallnote.Unreadable:
		return w.card(symbolic.FileText, title, w.empty(shelllocale.T("wallpaper-note-unreadable")))
	case n.State == wallnote.There && n.Text == "":
		return w.card(symbolic.FileText, title, w.empty(shelllocale.T("wallpaper-note-empty")), w.openNoteButton(n.ID))
	case n.State == wallnote.There:
		return w.card(symbolic.FileText, title, w.noteText(n), w.openNoteButton(n.ID))
	}
	return w.card(symbolic.FileText, title, dropdownGroup())
}

func (w *dayWidgets) deletedNote() []widget.Widget {
	face := widget.NewButtonContent(widget.TextFace{Font: w.rows.font, Px: w.rows.px}, symbolic.FileText, shelllocale.T("wallpaper-note-choose"))
	choose := dropdownButton(face, func() { w.ctx.RunRow(rowid.New(config.SearchNotes, rowid.NoteOnWallpaper)) })
	return []widget.Widget{w.empty(shelllocale.T("wallpaper-note-deleted")), choose}
}

func (w *dayWidgets) openNoteButton(id notesapi.ID) widget.Widget {
	return iconButton(widget.NewThemeIcon(symbolic.ExternalLink, dropdownHeaderIconPx), shelllocale.T("wallpaper-note-open"), func() { w.openNote(id) })
}

// openNote opens the note in a small window of Notes.
func (w *dayWidgets) openNote(id notesapi.ID) {
	w.open(func(token string) error {
		return boundedWrite(w.ctx, func(ctx context.Context) error { return w.ctx.NoteWindow.OpenSmall(ctx, id, token) })
	})
}

func (w *dayWidgets) open(ask func(token string) error) {
	w.rows.opener.open("wallpaper-note-open-failed", ask)
}

// noteText is the text of n as Notes sets it. A press opens the note, one on a
// link what that leads to.
func (w *dayWidgets) noteText(n wallnote.Note) widget.Widget {
	view := preview.NewDocumentView(widget.TextFace{Font: w.rows.font, Px: w.rows.px}, "day-note")
	view.SetDocument(uidoc.Compose([]*uidoc.Section{uidoc.NewSection(uidoc.SectionSpec{Name: string(n.ID), Blocks: preview.ProseBlocks(n.Text)})}))
	view.OnSectionClick(func(uidoc.Mark) { w.openNote(n.ID) })
	view.OnLinkClick(func(destination string) {
		if !link.Safe(destination) {
			w.openNote(n.ID)
			return
		}
		w.open(func(token string) error { return w.ctx.OpenTarget(destination, token) })
	})
	view.Scroll().SetMaxContentHeight(int(noteTextMaxRem * styling.RemBase * float64(w.ctx.Config.Styling.Scale)))
	return view.Widget()
}
