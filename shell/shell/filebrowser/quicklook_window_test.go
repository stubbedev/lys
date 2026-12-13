package filebrowser

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/vfs"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/app"

	"github.com/stubbedev/lys/shell/shell/quicklook"
)

// Space opens Quick Look in a window of its own, lys-wm's Quick Look,
// fitted to the output the browser shows on, titled for the file; the
// browser's own tree never holds it.
func TestSpaceOpensQuicklooksOwnWindowFittedToTheOutput(t *testing.T) {
	hs := newHarness(t, "")
	hs.lookOutput = &app.Output{Name: "DP-1", LogicalW: 2560, LogicalH: 1440}
	dir := filepath.Join(hs.root, "docs")
	writeFile(t, filepath.Join(dir, "note.txt"), []byte("a note\n"))
	hs.quicklookOn(t, dir, "note.txt")
	w := hs.look()
	if w == nil || len(hs.looks) != 1 {
		t.Fatalf("Space opened %d Quick Look windows", len(hs.looks))
	}
	if w.cfg.AppID != wmipc.QuickLookAppID || w.title != "note.txt" {
		t.Errorf("the window is %q titled %q", w.cfg.AppID, w.title)
	}
	if got := int(w.cfg.Height); got < 1440*7/10 || got > 1440 || int(w.cfg.Width) > 2560*7/10 {
		t.Errorf("text on a 2560x1440 output opens %dx%d, want a page across and 70%% of the output tall", w.cfg.Width, w.cfg.Height)
	}
	var inside bool
	hs.run(func() { inside = treetest.Contains(hs.cfg.Root, hs.c.ui.ql.View().Root()) })
	if inside {
		t.Error("Quick Look shows inside the browser's window")
	}
	hs.key(xkb.KeySpace, 0, nil)
	if !w.closed || hs.look() != nil {
		t.Error("Space in the browser did not close Quick Look's window")
	}
	hs.hide()
}

// Keys pressed in Quick Look's own window act as in the browser: the
// arrows step the view's selection and Quick Look follows it in the
// same window, Space closes it, and the browser knows it closed.
func TestQuicklooksWindowStepsTheViewAndClosesBySpace(t *testing.T) {
	hs := newHarness(t, "")
	dir := filepath.Join(hs.root, "docs")
	for i := range 5 {
		writeFile(t, filepath.Join(dir, fmt.Sprintf("note%d.txt", i)), []byte("note"))
	}
	hs.quicklookOn(t, dir, "note1.txt")
	w := hs.look()
	hs.lookKey(t, xkb.KeyDown)
	if got := hs.quicklookIndex(t); got != 2 {
		t.Errorf("Down in Quick Look's window shows item %d, want 2", got)
	}
	hs.lookKey(t, xkb.KeyLeft)
	hs.lookKey(t, xkb.KeyLeft)
	if got := hs.quicklookIndex(t); got != 0 {
		t.Errorf("Left twice shows item %d, want 0", got)
	}
	if got := hs.selectedNames(); len(got) != 1 || got[0] != "note0.txt" {
		t.Errorf("the view's selection is %v, want note0.txt", got)
	}
	if len(hs.looks) != 1 || w.title != "note0.txt" {
		t.Errorf("stepping opened %d windows, the window titled %q", len(hs.looks), w.title)
	}
	hs.lookKey(t, xkb.KeySpace)
	var open bool
	hs.run(func() { open = hs.c.quicklookOpen() })
	if !w.closed || open {
		t.Errorf("Space in Quick Look's window: closed %v, the browser has it open %v", w.closed, open)
	}
	hs.key(xkb.KeySpace, 0, nil)
	hs.waitPreview(t, "note0.txt")
	if len(hs.looks) != 2 {
		t.Errorf("Space in the browser after Quick Look closed opened %d windows in all, want a second", len(hs.looks))
	}
	hs.hide()
}

// Closing the browse, or the compositor closing the window, takes Quick
// Look down, and Space before its content landed and again closes it
// before any window opens.
func TestQuicklookGoesWithItsBrowseAndClosesBeforeItOpens(t *testing.T) {
	hs := newHarness(t, "")
	dir := filepath.Join(hs.root, "docs")
	writeFile(t, filepath.Join(dir, "note.txt"), []byte("a note\n"))
	hs.quicklookOn(t, dir, "note.txt")
	w := hs.look()
	hs.do(func() { w.cfg.OnClosed() })
	var open bool
	hs.run(func() { open = hs.c.quicklookOpen() })
	if open {
		t.Error("the compositor closing the window left Quick Look open")
	}
	hs.key(xkb.KeySpace, 0, nil)
	hs.waitPreview(t, "note.txt")
	hs.hide()
	if !hs.looks[len(hs.looks)-1].closed {
		t.Error("closing the browse left Quick Look's window open")
	}

	slow := newHarness(t, "")
	watch := watchLoads(t, slow)
	watch.hold = make(chan struct{})
	slow.open(t, in(openFile, dir))
	slow.pick(t, "note.txt")
	slow.key(xkb.KeySpace, 0, nil)
	slow.key(xkb.KeySpace, 0, nil)
	close(watch.hold)
	slow.flush()
	if len(slow.looks) != 0 {
		t.Errorf("Quick Look closed before its content landed opened %d windows", len(slow.looks))
	}
	slow.hide()
}

// A host that offers no Quick Look passes quicklook.None, and Space then
// does nothing; one that passes nothing is refused.
func TestNoneOffersNoQuicklookAndNothingIsRefused(t *testing.T) {
	hs := newHarnessWith(t, "", func(d *Deps) { d.QuickLook = quicklook.None })
	dir := filepath.Join(hs.root, "docs")
	writeFile(t, filepath.Join(dir, "note.txt"), []byte("a note\n"))
	hs.open(t, in(openFile, dir))
	hs.pick(t, "note.txt")
	hs.key(xkb.KeySpace, 0, nil)
	var open bool
	hs.run(func() { open = hs.c.quicklookOpen() })
	if open || len(hs.looks) != 0 {
		t.Errorf("Space with quicklook.None opened Quick Look (%v, %d windows)", open, len(hs.looks))
	}
	hs.hide()
	defer func() {
		if recover() == nil {
			t.Error("New took Deps without QuickLook")
		}
	}()
	New(Deps{Mounts: vfs.NewMounts()}, nil)
}

// A host that passes no mounts is refused at construction, not handed
// a set of its own.
func TestNewRefusesDepsWithoutMounts(t *testing.T) {
	defer func() {
		r := recover()
		if msg, ok := r.(string); !ok || !strings.Contains(msg, "Deps.Mounts") {
			t.Errorf("New without Mounts: recovered %v, want a panic naming Deps.Mounts", r)
		}
	}()
	New(Deps{QuickLook: quicklook.None}, nil)
}
