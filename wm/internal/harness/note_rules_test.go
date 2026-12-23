package harness

import (
	"testing"

	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/wm/internal/testclient"
)

var noteWindowColor = [3]byte{0xff, 0xff, 0}

func openNoteOverTiledFiles(t *testing.T, h *Harness) *testclient.Client {
	t.Helper()
	c := testclient.Connect(t, h.Socket())
	c.Window("files", fill(launcherColor)).AwaitMapped("the file manager to map")
	h.Eventually("the file manager tiled", tiled("files"))
	note := c.WindowWith("note", fill(noteWindowColor), func(w *testclient.Window) error {
		return w.Toplevel.SetAppID(wmipc.NoteAppID)
	})
	note.AwaitMapped("the note to map")
	return c
}

func TestANoteWindowFloatsPinnedToEveryWorkspaceOfItsOutput(t *testing.T) {
	t.Parallel()
	h := Start(t, small)
	c := openNoteOverTiledFiles(t, h)
	h.settled(c, "the note floating and pinned", func(w wmipc.WindowDetails) bool { return w.Floating && w.Pinned }, "note")
	h.settled(c, "the file manager tiled and not pinned", func(w wmipc.WindowDetails) bool { return !w.Floating && !w.Pinned }, "files")
	h.dispatch("workspace 2")
	h.settled(c, "the note on workspace 2 with it", func(w wmipc.WindowDetails) bool { return w.Workspace == 2 && w.Floating && w.Pinned }, "note")
	h.settled(c, "the file manager left on workspace 1", func(w wmipc.WindowDetails) bool { return w.Workspace == 1 }, "files")
}

func TestAUserRuleAfterTheBuiltInOneKeepsANoteWindowUnpinned(t *testing.T) {
	t.Parallel()
	h := StartWith(t, withUserRules(t, steamRules+"- app_id: ^dev\\.stubbe\\.lys\\.Note$\n  pin: false\n"), small)
	c := openNoteOverTiledFiles(t, h)
	h.settled(c, "the note floating, unpinned by the user's rule", func(w wmipc.WindowDetails) bool { return w.Floating && !w.Pinned }, "note")
	h.dispatch("workspace 2")
	h.settled(c, "the note left on workspace 1", func(w wmipc.WindowDetails) bool { return w.Workspace == 1 }, "note")
}
