package modes

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/opener"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shlex"
	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/service/fileindex"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// maxEntries caps the collected entries: a recursive walk of a home
// directory is unbounded otherwise.
const maxEntries = 50_000

// FileSort is the file browser's ordering.
type FileSort uint8

// File orderings; the time orders are newest first.
const (
	FileSortName FileSort = iota
	FileSortMtime
	FileSortAtime
	FileSortCtime
)

// FileOrder is how the file browser orders a listing.
type FileOrder struct {
	By               FileSort
	DirectoriesFirst bool
}

// FileBrowserConfig is the file browser's knobs.
type FileBrowserConfig struct {
	// Spawner starts what the mode runs.
	Spawner *spawn.Spawner
	// Home is the home directory ~ stands for.
	Home string
	// Directory is the start directory; empty is Home.
	Directory  string
	Order      FileOrder
	ShowHidden bool
	// Command opens a picked file; empty is the built-in opener.
	Command string
	// Terminal runs a Terminal=true opener (launcher.FindTerminal).
	Terminal launcher.TerminalFinder
}

// DefaultFileBrowserConfig is the file browser without any flag or
// config, starting at home and what it opens through sp, in the
// terminal term finds when an opener asks for one.
func DefaultFileBrowserConfig(sp *spawn.Spawner, home string, term launcher.TerminalFinder) FileBrowserConfig {
	return FileBrowserConfig{Spawner: sp, Home: home, Terminal: term, Order: FileOrder{DirectoriesFirst: true}}
}

type fileEntryKind uint8

const (
	entryParent fileEntryKind = iota
	entryDir
	entryFile
)

type fileEntry struct {
	kind fileEntryKind
	path string
}

// FileBrowser is filebrowser and recursivebrowser.
type FileBrowser struct {
	cfg     FileBrowserConfig
	listing fileListing
	resolve func() opener.Resolver
	current string
	entries []fileEntry
}

// NewFileBrowser browses one directory at a time from the configured
// one, opening a file with the default app resolve gives.
func NewFileBrowser(cfg FileBrowserConfig, resolve func() opener.Resolver) *FileBrowser {
	return newFileBrowser(cfg, directoryListing{showHidden: cfg.ShowHidden}, resolve)
}

// NewRecursiveBrowser lists every file below the configured directory,
// opening one with the default app resolve gives.
func NewRecursiveBrowser(cfg FileBrowserConfig, resolve func() opener.Resolver) *FileBrowser {
	return newFileBrowser(cfg, recursiveListing{rules: fileindex.Rules{ShowHidden: cfg.ShowHidden}}, resolve)
}

func newFileBrowser(cfg FileBrowserConfig, listing fileListing, resolve func() opener.Resolver) *FileBrowser {
	current := cfg.Home
	if cfg.Directory != "" {
		current = xdg.ExpandHome(cfg.Directory, cfg.Home)
	}
	return &FileBrowser{cfg: cfg, listing: listing, resolve: resolve, current: current}
}

// Name is filebrowser or recursivebrowser.
func (f *FileBrowser) Name() string { return f.listing.name() }

type listed struct {
	path  string
	isDir bool
}

type fileListing interface {
	name() string
	list(ctx context.Context, dir string) []listed
	parent(dir string) (string, bool)
	display(path, dir string) string
}

type directoryListing struct{ showHidden bool }

func (directoryListing) name() string { return config.LauncherModeFileBrowser }

func (directoryListing) parent(dir string) (string, bool) {
	parent := filepath.Dir(dir)
	return parent, parent != dir
}

func (directoryListing) display(path, _ string) string { return filepath.Base(path) }

type recursiveListing struct{ rules fileindex.Rules }

func (recursiveListing) name() string { return config.LauncherModeRecursiveBrowser }

func (recursiveListing) parent(string) (string, bool) { return "", false }

func (recursiveListing) display(path, dir string) string {
	if rel, err := filepath.Rel(dir, path); err == nil {
		return rel
	}
	return filepath.Base(path)
}

func (f *FileBrowser) state(ctx context.Context) launcher.ModeState {
	entries := f.listing.list(ctx, f.current)
	f.cfg.Order.sort(entries)
	f.entries = f.entries[:0]
	items := make([]launcher.Item, 0, len(entries)+1)
	if parent, ok := f.listing.parent(f.current); ok {
		f.entries = append(f.entries, fileEntry{kind: entryParent, path: parent})
		items = append(items, launcher.Item{Display: "..", MatchText: "..", Icon: launcher.IconName(symbolic.Folder)})
	}
	for _, e := range entries {
		items = append(items, entryItem(e, f.listing.display(e.path, f.current)))
		kind := entryFile
		if e.isDir {
			kind = entryDir
		}
		f.entries = append(f.entries, fileEntry{kind: kind, path: e.path})
	}
	return launcher.ModeState{Items: items, Prompt: xdg.CollapseHome(f.current, f.cfg.Home)}
}

func (f *FileBrowser) open(ctx context.Context, path string) launcher.Action {
	if err := openFile(f.resolve(), path, f.cfg.Command, launcher.AppContext(f.cfg.Spawner, f.cfg.Terminal, "")); err != nil {
		return failed(f.state(ctx), RanFailed(filepath.Base(path), err), err)
	}
	return launcher.ActionClose{}
}

// openFile opens path with command, or in its default app of r when
// command is blank, started in ctx.
func openFile(r opener.Resolver, path, command string, ctx desktopentry.LaunchContext) error {
	if strings.TrimSpace(command) != "" {
		launcher.RunShell(ctx.Spawner, command+" "+shlex.MustQuote(path))
		return nil
	}
	return r.Open(path, ctx)
}

// Load lists the current directory.
func (f *FileBrowser) Load(ctx context.Context) launcher.ModeState { return f.state(ctx) }

// Activate enters a directory, opens a file, or follows a typed path.
func (f *FileBrowser) Activate(ctx context.Context, target launcher.Target, kind launcher.ActivateKind, _ string) launcher.Action {
	if i, ok := target.Row(); ok && int(i) < len(f.entries) {
		e := f.entries[i]
		if e.kind == entryFile {
			return f.open(ctx, e.path)
		}
		f.current = e.path
		return launcher.ActionReload{State: f.state(ctx)}
	}
	custom, ok := kind.(launcher.ActivateCustom)
	if !ok {
		return launcher.ActionNothing{}
	}
	path := xdg.ExpandHome(strings.TrimSpace(custom.Text), f.cfg.Home)
	st, err := os.Stat(path)
	switch {
	case err != nil:
		return launcher.ActionNothing{}
	case st.IsDir():
		f.current = path
		return launcher.ActionReload{State: f.state(ctx)}
	case st.Mode().IsRegular():
		return f.open(ctx, path)
	}
	return launcher.ActionNothing{}
}

func isHidden(path string) bool { return strings.HasPrefix(filepath.Base(path), ".") }

func (l directoryListing) list(_ context.Context, dir string) []listed {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []listed
	for _, e := range entries {
		path := filepath.Join(dir, e.Name())
		if !l.showHidden && isHidden(path) {
			continue
		}
		if len(out) >= maxEntries {
			break
		}
		st, err := os.Stat(path)
		out = append(out, listed{path: path, isDir: err == nil && st.IsDir()})
	}
	return out
}

// list lists the files under root as the file index walks
// (fileindex.Walk): breadth first, no symlinks, no dependency or build
// trees, at most fileindex.MaxDepth deep and maxEntries entries in all,
// hidden names only as the rules show them.
func (l recursiveListing) list(ctx context.Context, root string) []listed {
	var out []listed
	end := fileindex.Walk(ctx, []string{root}, fileindex.Bound{Rules: l.rules, Limit: maxEntries}, func(d fileindex.Dir) {
		for _, c := range d.All() {
			if !c.Dir {
				out = append(out, listed{path: filepath.Join(d.Path, c.Name)})
			}
		}
	})
	if end == fileindex.Full {
		log.Printf("launcher: recursive browser hit the %d entry cap; listing truncated", maxEntries)
	}
	return out
}

// fileTime is the sort key for the time orders; unreadable is the
// epoch. Creation time comes from statx's birth time.
func fileTime(path string, sorting FileSort) time.Time {
	switch sorting {
	case FileSortMtime:
		if st, err := os.Stat(path); err == nil {
			return st.ModTime()
		}
	case FileSortAtime, FileSortCtime:
		var sx unix.Statx_t
		if err := unix.Statx(unix.AT_FDCWD, path, 0, unix.STATX_ATIME|unix.STATX_BTIME, &sx); err == nil {
			ts := sx.Atime
			if sorting == FileSortCtime {
				if sx.Mask&unix.STATX_BTIME == 0 {
					return time.Unix(0, 0)
				}
				ts = sx.Btime
			}
			return time.Unix(ts.Sec, int64(ts.Nsec))
		}
	}
	return time.Unix(0, 0)
}

func (o FileOrder) sort(entries []listed) {
	slices.SortStableFunc(entries, func(a, b listed) int {
		if o.DirectoriesFirst && a.isDir != b.isDir {
			if a.isDir {
				return -1
			}
			return 1
		}
		if o.By == FileSortName {
			return strings.Compare(asciiLower(filepath.Base(a.path)), asciiLower(filepath.Base(b.path)))
		}
		return fileTime(b.path, o.By).Compare(fileTime(a.path, o.By))
	})
}

// asciiLower folds ASCII case only.
func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}

// entryItem is a row named name: a folder icon for a directory, a
// thumbnail request (generated lazily, only for the rows drawn) for a
// file.
func entryItem(e listed, name string) launcher.Item {
	var icon launcher.Icon = launcher.IconName(symbolic.Folder)
	if !e.isDir {
		icon = launcher.FileThumbnail(e.path)
	}
	return launcher.Item{Display: name, MatchText: name, Icon: icon}
}

// RowActions open the row: a file in its app, a directory here.
func (f *FileBrowser) RowActions(index uint32) []launcher.RowAction {
	if int(index) >= len(f.entries) {
		return nil
	}
	return []launcher.RowAction{{Label: shelllocale.T("launcher-action-open"), Verb: launcher.ActivateDefault{}}}
}
