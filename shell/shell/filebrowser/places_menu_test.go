package filebrowser

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/shell/service/udisks/udiskstest"
	"github.com/stubbedev/lys/shell/shell/menutest"
	"github.com/stubbedev/lys/ui/widget"
)

func TestASidebarPlaceOpensFromItsContextMenu(t *testing.T) {
	hs := newHarness(t, "")
	docs := filepath.Join(hs.root, "docs")
	hs.c.d.Places = func() []Place { return []Place{{Label: "Docs", Path: docs, Icon: "folder-symbolic"}} }
	hs.open(t, openFile)
	hs.flush()
	var items []widget.MenuItem
	hs.do(func() {
		row := treetest.WithClass(hs.c.ui.favorites, "file-chooser-place")[0].(widget.Boundser)
		items = menutest.RightClick(t, hs.c.ui.favorites, row, widget.Size{W: sidebarW, H: 200})
	})
	open := i18n.T("file-chooser-button-open")
	if got := menutest.Labels(items); !slices.Equal(got, []string{open}) {
		t.Fatalf("a place's menu = %q, want only %q", got, open)
	}
	hs.do(func() { menutest.Choose(t, items, open) })
	hs.flush()
	if got := hs.dir(); got != docs {
		t.Errorf("Open left the browser in %q, want %q", got, docs)
	}
	hs.hide()
}

func TestAMountedDriveEjectsFromItsContextMenu(t *testing.T) {
	hs, u := drivesHarness(t)
	hs.open(t, openFile)
	hs.waitButton(t, "STICK", true)
	hs.click(t, "STICK")
	eject := i18n.T("file-chooser-eject", i18n.Str("volume", "STICK"))
	hs.waitButton(t, eject, true)
	var items []widget.MenuItem
	hs.do(func() {
		items = menutest.RightClick(t, hs.c.ui.locations, treetest.Button(t, hs.c.ui.locations, "STICK"), widget.Size{W: sidebarW, H: 400})
	})
	if got, want := menutest.Labels(items), []string{i18n.T("file-chooser-button-open"), eject}; !slices.Equal(got, want) {
		t.Fatalf("the drive's menu = %q, want %q", got, want)
	}
	u.Calls.Store(nil)
	hs.do(func() { menutest.Choose(t, items, eject) })
	hs.waitButton(t, eject, false)
	if calls := u.Calls.Load(); !slices.Contains(calls, udiskstest.CallPowerOff+" "+string(stickDrive)) {
		t.Errorf("Eject called %v, want the drive powered off", calls)
	}
	hs.hide()
}
