package settings

import (
	"context"
	"errors"
	"slices"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/shell/service/launcher/rowid"
	"github.com/stubbedev/lys/shell/service/launcheripc"
	"github.com/stubbedev/lys/ui/widget"
)

var holdsNoteWidget = holding(func(shown []string) bool { return slices.Contains(shown, string(config.WallpaperNote)) })

// chooseWallpaperNote is the launcher's list of the notes.
func chooseWallpaperNote() error {
	err := launcheripc.RunRow(context.Background(), string(rowid.New(config.SearchNotes, rowid.NoteOnWallpaper)))
	if errors.Is(err, dbusx.ErrCancelled) {
		return nil
	}
	return err
}

// wallpaperNoteRow is wallpaper.widgets.note: a button that says which note it
// is, and has the launcher ask for another.
func wallpaperNoteRow(r *rowSpec) {
	r.editor = func(k *kit, s valuePlace, _ config.FieldMeta) control { return newWallpaperNote(k, slotOf[string](s)) }
}

type wallpaperNote struct {
	onBox
	note    slot[string]
	face    *widget.ButtonContent
	outcome *inlineState
}

func newWallpaperNote(k *kit, note slot[string]) *wallpaperNote {
	n := &wallpaperNote{note: note, outcome: k.inlineState()}
	n.root = rootBox{gapBox(widget.Row), owned{n}}
	var choose *widget.Button
	choose, n.face = k.contentButton(rolePicker, symbolic.FileText, "", func() {
		async(k, k.chooseWallNote, func(err error) { n.outcome.Result(locale.T().Get("settings-wallpaper-note-failed"), err) })
	})
	n.root.AppendAligned(choose, false, widget.AlignCenter)
	n.root.Append(n.outcome.widget(), true)
	n.refresh()
	return n
}

func (n *wallpaperNote) refresh() {
	name := notesapi.ID(n.note.shown()).Stem()
	if name == "" {
		name = locale.T().Get("settings-wallpaper-note-choose")
	}
	n.face.SetLabel(name)
}
