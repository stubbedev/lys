package filechooser

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/vfs"
	"github.com/stubbedev/lys/lib/icons/stock"
	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/shell/internal/apptest"
	"github.com/stubbedev/lys/shell/internal/keytest"
	"github.com/stubbedev/lys/shell/service/filechooseripc"
	"github.com/stubbedev/lys/shell/shell/dialogsurface"
	"github.com/stubbedev/lys/shell/shell/filebrowser"
	"github.com/stubbedev/lys/shell/shell/filebrowser/browsertest"
	"github.com/stubbedev/lys/shell/shell/quicklook"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

// The chooser's keys on a real compositor, read through the keymap the
// keyboard sent: Ctrl with the key carrying h shows hidden files and
// with the one carrying l opens the location entry, each on the code a
// physical keyboard gives the other letter; Escape cancels from the
// code a physical keyboard gives Return, and that keymap's Return, on
// a physical keyboard's Escape code, does not. The chooser is closed
// once the loop has ended, as Close requires.
func TestHeadlessKeysFollowTheKeymap(t *testing.T) {
	var c *Chooser
	t.Cleanup(func() {
		if c != nil {
			c.Close()
		}
	})
	a := apptest.Run(t)
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, ".dot"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	c = headlessChooser(t, a, home)
	const handle = "/r/headless"
	t.Cleanup(func() { c.Dismiss(handle) })
	answers := make(chan filechooseripc.Result, 1)
	go func() {
		answers <- c.Open(portaldialogs.Caller{Handle: handle, Modal: true}, filechooseripc.OpenRequest{CurrentFolder: home})
	}()
	kb := keytest.Dial(t, a)
	keytest.AwaitFocus(t, a)

	kb.Tap(keytest.Return)
	apptest.Never(t, "Return on a physical keyboard's Escape code", answers)

	hidden := func() bool {
		return slices.ContainsFunc(c.b.Entries(), func(e filebrowser.Entry) bool { return e.Name() == ".dot" })
	}
	locating := func() bool {
		return widget.IsVisible(classed(t, c.b.Header(), "file-chooser-location").(widget.Widget))
	}
	kb.CtrlTap(keytest.H)
	apptest.Until(t, a, "Ctrl+H showed hidden files", hidden)
	if apptest.On(a, locating) {
		t.Fatal("Ctrl+H, on a physical keyboard's L, opened the location entry")
	}
	kb.CtrlTap(keytest.L)
	apptest.Until(t, a, "Ctrl+L opened the location entry", locating)

	kb.Tap(keytest.Escape)
	if r := apptest.Answer(t, "the chooser after Escape", answers); r.URIs != nil {
		t.Fatalf("Escape answered %v, want a cancel", r.URIs)
	}
}

// headlessChooser is a file chooser on a's compositor over home, with
// animations off.
func headlessChooser(t *testing.T, a *app.Application, home string) *Chooser {
	t.Helper()
	cfg := config.Defaults()
	cfg.Animations.Enabled = false
	return New(Deps{
		Config: func() *config.Config { return cfg },
		Open:   func(s dialogsurface.Spec) (Window, error) { return dialogsurface.Open(a, s) },
		KeySym: a.KeySym,
		Browser: filebrowser.Deps{
			Now:    time.Now,
			Invoke: a.Invoke,
			Font:   treetest.Font(t),
			MIME:   browsertest.MIME(t),
			Home:   home,
			Places: func() []filebrowser.Place {
				return []filebrowser.Place{{Label: "Home", Path: home, Icon: stock.UserHome}}
			},
			Locations:   func() []filebrowser.Place { return nil },
			QuickLook:   quicklook.Of(a, apptheme.New(cfg).Sheet, func() *app.Output { return nil }),
			Mounts:      vfs.NewMounts(),
			ForgetImage: a.ForgetImage,
		},
	})
}
