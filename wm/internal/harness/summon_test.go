package harness

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stubbedev/lys/lib/waittest"

	"github.com/stubbedev/lys/wm/internal/testclient"
	"github.com/stubbedev/lys/wm/internal/wm"
)

const mailAppID = "dev.example.mail"

func mailWindow(c *testclient.Client, title string) *testclient.Window {
	w := c.WindowWith(title, quadrants, func(w *testclient.Window) error { return w.Toplevel.SetAppID(mailAppID) })
	c.DispatchUntil(title+" to map", w.Mapped)
	return w
}

func onWorkspace(t *testing.T, h *Harness, title string, ws wm.WorkspaceID, focused bool) {
	t.Helper()
	waittest.Until(t, func() bool {
		w, ok := windowTitled(h, title)
		return ok && w.Workspace == ws && w.Focused == focused
	}, fmt.Sprintf("%s on workspace %d, focused %t", title, ws, focused))
}

func TestSummonBringsTheAppsLastUsedWindowHereInsteadOfRunningItsCommand(t *testing.T) {
	t.Parallel()
	h := Start(t, small)
	c := testclient.Connect(t, h.Socket())
	mailWindow(c, "mail-b")
	mailWindow(c, "mail-a")
	used, ok := windowTitled(h, "mail-a")
	if !ok {
		t.Fatal("mail-a is not listed")
	}
	h.dispatch("focuswindow " + strconv.FormatUint(uint64(used.ID), 10))
	h.dispatch("workspace 2")
	other := c.Window("other", quadrants)
	c.DispatchUntil("other to map", other.Mapped)
	onWorkspace(t, h, "other", 2, true)

	ran := filepath.Join(t.TempDir(), "ran")
	h.dispatch(`summon ^dev\.example\.mail$ echo ran > ` + ran)
	onWorkspace(t, h, "mail-a", 2, true)
	onWorkspace(t, h, "mail-b", 1, false)
	h.Eventually("workspace 2 still shown", showingWorkspace(2))
	execsSettled(h)
	if _, err := os.Stat(ran); !os.IsNotExist(err) {
		t.Fatalf("summon ran its command beside a running window: %v", err)
	}
}

func TestSummonRunsTheCommandWhenNoWindowMatches(t *testing.T) {
	t.Parallel()
	h := Start(t, small)
	c := testclient.Connect(t, h.Socket())
	mailWindow(c, "mail")
	h.dispatch("workspace 2")
	ran := filepath.Join(t.TempDir(), "ran")
	h.dispatch(`summon ^dev\.example\.calendar$ echo ran > ` + ran)
	waittest.Until(t, func() bool {
		got, err := os.ReadFile(ran)
		return err == nil && string(got) == "ran\n"
	}, "summon to run its command")
	onWorkspace(t, h, "mail", 1, false)
	h.Eventually("workspace 2 still shown", showingWorkspace(2))
}
