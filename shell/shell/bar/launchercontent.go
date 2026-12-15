package bar

import (
	"fmt"
	"log"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/ui/app"

	"github.com/stubbedev/lys/shell/service/contentindex"
	"github.com/stubbedev/lys/shell/service/fileindex"
	"github.com/stubbedev/lys/shell/service/launcher/search"
)

// launcherContent is the shell's content index, opened by the first
// session whose sources read it and kept for the shell's lifetime, so it
// reads in the background between sessions; it is opened again once
// what it reads changes. The file index reaches it through Touched,
// whichever index is open.
type launcherContent struct {
	mu      sync.Mutex
	key     string
	index   *contentindex.Index
	current atomic.Pointer[contentindex.Index]
}

// get is the index the sessions of cfg read, nil while they read none
// or it cannot be opened, which is logged once for what it would read.
func (c *launcherContent) get(cfg *config.Config, getenv func(string) string, home string, types *mime.Database) search.ContentIndex {
	shots := []string{config.ScreenshotDirectory(cfg.Screenshot.OutputDirectory, xdg.Env(getenv))}
	ic, reads := search.ContentConfig(cfg.Launcher.Search, shots, home)
	c.mu.Lock()
	defer c.mu.Unlock()
	key := fmt.Sprintf("%t\x00%q\x00%q\x00%q\x00%t", reads, ic.Roots, ic.ShotDirs, ic.Rules.Exclude, types != nil)
	if key != c.key {
		c.closeLocked()
		c.key = key
		if reads && types != nil {
			warnUnfollowed(cfg.Launcher.Search, ic.Roots, getenv, home)
			c.openLocked(ic, getenv, types)
		}
	}
	if c.index == nil {
		return nil
	}
	return c.index
}

func (c *launcherContent) openLocked(ic contentindex.Config, getenv func(string) string, types *mime.Database) {
	path, err := contentindex.DefaultPath(xdg.Env(getenv))
	if err != nil {
		log.Printf("launcher: nothing is found by its text: %v", err)
		return
	}
	ic.Path, ic.Format = path, contentindex.FormatsOf(types)
	ic.Read = &contentindex.Readers{Open: dochelper.Opener(""), Faces: app.UnsharedFonts}
	ix, err := contentindex.Open(ic)
	if err != nil {
		log.Printf("launcher: nothing is found by its text: %v", err)
		return
	}
	c.index = ix
	c.current.Store(ix)
}

// warnUnfollowed logs each content root outside the file index's roots:
// its files are read once, and changes to them are not seen.
func warnUnfollowed(cfg config.LauncherSearchConfig, roots []string, getenv func(string) string, home string) {
	names, err := search.IndexConfig(cfg, getenv, home)
	if err != nil {
		log.Printf("launcher: the content roots' changes are not followed: %v", err)
		return
	}
	for _, root := range roots {
		if !slices.ContainsFunc(names.Roots, func(r string) bool { return contentindex.Within(r, root) }) {
			log.Printf("launcher: content root %s is outside launcher.search.file-roots: its files are read once and their changes not followed", root)
		}
	}
}

// Touched hands the file index's updates to the index open, if any.
func (c *launcherContent) Touched(t fileindex.Touched) {
	if ix := c.current.Load(); ix != nil {
		ix.Touched(t)
	}
}

// close closes the index open, if any.
func (c *launcherContent) close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closeLocked()
}

func (c *launcherContent) closeLocked() {
	if c.index == nil {
		return
	}
	c.current.Store(nil)
	c.index.Close()
	c.index = nil
}
