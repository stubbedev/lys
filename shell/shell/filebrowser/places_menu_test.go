package filebrowser

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/icons/stock"
	"github.com/stubbedev/lys/shell/service/udisks/udiskstest"
	"github.com/stubbedev/lys/shell/shell/filebrowser/browsertest"
	"github.com/stubbedev/lys/ui/menutest"
	"github.com/stubbedev/lys/ui/widget"
)

func TestASidebarPlaceOpensFromItsContextMenu(t *testing.T) {
	hs := newHarness(t, "")
	docs := filepath.Join(hs.root, "docs")
	hs.c.d.Places = func() []Place { return []Place{{Label: "Docs", Path: docs, Icon: stock.Folder}} }
	hs.open(t, openFile)
	hs.flush()
	var items []widget.MenuItem
	hs.do(func() {
		row := treetest.WithClass(hs.c.ui.favorites, "file-chooser-place")[0].(widget.Boundser)
		items = menutest.RightClick(t, hs.c.ui.favorites, row, widget.Size{W: defaultSidebarW, H: 200})
	})
	open := shelllocale.T("file-chooser-button-open")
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
	eject := shelllocale.T("file-chooser-eject", i18n.Str("volume", "STICK"))
	hs.waitButton(t, eject, true)
	var items []widget.MenuItem
	hs.do(func() {
		items = menutest.RightClick(t, hs.c.ui.locations, treetest.Button(t, hs.c.ui.locations, "STICK"), widget.Size{W: defaultSidebarW, H: 400})
	})
	if got, want := menutest.Labels(items), []string{shelllocale.T("file-chooser-button-open"), eject}; !slices.Equal(got, want) {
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

func TestACrumbOpensItsFolderFromItsContextMenu(t *testing.T) {
	hs := newHarness(t, "")
	deep := filepath.Join(hs.root, "docs", "deep-folder-name")
	browsertest.Touch(t, hs.root, "docs/deep-folder-name/")
	hs.open(t, openFile)
	hs.do(func() { hs.c.goTo(deep) })
	hs.flush()
	open := shelllocale.T("file-chooser-button-open")
	menu := func(i int) []widget.MenuItem {
		var items []widget.MenuItem
		hs.do(func() {
			crumb := treetest.WithClass(hs.c.ui.crumbs, "file-chooser-crumb")[i].(widget.Boundser)
			items = menutest.RightClick(t, hs.c.Header(), crumb, widget.Size{W: 2000, H: 60})
		})
		return items
	}
	if items := menu(2); !slices.Equal(menutest.Labels(items), []string{open}) || menutest.Entry(t, items, open).Enabled() {
		t.Errorf("the folder shown's crumb offers %q, enabled; want Open, disabled: it is open", menutest.Labels(items))
	}
	items := menu(1)
	hs.do(func() { menutest.Choose(t, items, open) })
	hs.flush()
	if got, want := hs.dir(), filepath.Join(hs.root, "docs"); got != want {
		t.Errorf("Open left the browser in %q, want %q", got, want)
	}
	hs.hide()
}

func TestTheColumnHeaderOpensTheSortMenu(t *testing.T) {
	hs := newHarness(t, "")
	hs.open(t, openFile)
	hs.flush()
	var items []widget.MenuItem
	hs.do(func() {
		items = menutest.RightClick(t, hs.c.Main(), hs.c.ui.colHeader, widget.Size{W: 900, H: 600})
	})
	want := []string{}
	for _, title := range columnTitles {
		want = append(want, shelllocale.T(title))
	}
	want = append(want, "", shelllocale.T("file-chooser-menu-ascending"), shelllocale.T("file-chooser-menu-descending"))
	if got := menutest.Labels(items); !slices.Equal(got, want) {
		t.Fatalf("the column header's menu = %q, want %q", got, want)
	}
	if e := menutest.Entry(t, items, shelllocale.T(columnTitles[SortName])); !e.IsChecked() {
		t.Error("the sort column in use is not checked")
	}
	hs.do(func() { menutest.Choose(t, items, shelllocale.T("file-chooser-menu-descending")) })
	if hs.c.s.view.order != (sortOrder{column: SortName, direction: descending}) {
		t.Errorf("Descending left the order %+v", hs.c.s.view.order)
	}
	hs.hide()
}
