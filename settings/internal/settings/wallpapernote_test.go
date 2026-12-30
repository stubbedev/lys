package settings

import (
	"errors"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

func TestTheNoteOfTheWallpaperIsChosenInTheLauncher(t *testing.T) {
	for note, want := range map[string]string{"": locale.T().Get("settings-wallpaper-note-choose"), "Trips/Cabin.md": "Cabin"} {
		k := testKit(t, "")
		asked, refusal := 0, error(nil)
		k.chooseWallNote = func() error { asked++; return refusal }
		slot := slotAt[string](k.store, config.WallpaperWidgetNotePath)
		if err := slot.set(note); err != nil {
			t.Fatal(err)
		}
		n := newWallpaperNote(k, slot)
		choose := treetest.All[*widget.Button](n.widget())[0]
		if got := widget.Describe(choose).Name; got != want {
			t.Errorf("with the note %q the button says %q, want %q", note, got, want)
		}
		choose.OnClick()
		if asked != 1 || n.outcome.root.Visible() {
			t.Errorf("a press asked %d times and says %q", asked, n.outcome.Text())
		}
		refusal = errors.New("lys-shell is not running")
		choose.OnClick()
		if !failedWith(n.outcome, locale.T().Get("settings-wallpaper-note-failed"), refusal.Error()) {
			t.Errorf("a shell that is not there says %q", n.outcome.Text())
		}
	}
}
