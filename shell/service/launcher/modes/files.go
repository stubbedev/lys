package modes

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/opener"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/shell/service/fileindex"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// FileRows is how many files the files mode lists for a query.
const FileRows = 20

// TrailRunes is how long a query is before file rows compete with the
// other modes' in a combined list; shorter, they come after.
const TrailRunes = 4

// FileIndex is what the files mode searches (*fileindex.Index).
type FileIndex interface {
	Snapshot() *fileindex.Snapshot
}

// FilesConfig is the files mode's knobs.
type FilesConfig struct {
	// Spawner starts what the mode runs.
	Spawner *spawn.Spawner
	Index   FileIndex
	// Home shortens the folders shown to ~.
	Home string
	// Terminal runs a Terminal=true opener (launcher.FindTerminal).
	Terminal launcher.TerminalFinder
	// Negate is the matcher's negation char, whose words the index leaves
	// to the matcher.
	Negate rune
	// ShowItem shows a file selected in its folder in the file manager
	// (launcher.ShowItem).
	ShowItem func(ctx context.Context, path string) error
	// Open opens a file in its default app; nil opens it with the
	// default app NewFiles' resolve gives, running a Terminal=true app
	// in Terminal.
	Open func(path string) error
}

// Files finds files by name in the index lys-shell keeps: recently used
// ones first, an empty query listing those alone. Enter opens a file in
// its default app; the alternate accept shows it in the file manager.
type Files struct {
	cfg  FilesConfig
	hits []fileindex.Hit
}

// NewFiles builds the mode over cfg.Index.
func NewFiles(cfg FilesConfig, resolve func() opener.Resolver) *Files {
	if cfg.Open == nil {
		ctx := launcher.AppContext(cfg.Spawner, cfg.Terminal, "")
		cfg.Open = func(path string) error { return openFile(resolve(), path, "", ctx) }
	}
	return &Files{cfg: cfg}
}

// Name is "files".
func (*Files) Name() string { return config.LauncherModeFiles }

// AllowsCustom refuses typed text: it names no file.
func (*Files) AllowsCustom() bool { return false }

// Trails holds for a query shorter than TrailRunes.
func (*Files) Trails(query string) bool {
	return utf8.RuneCountInString(strings.TrimSpace(query)) < TrailRunes
}

// Load lists the recent files.
func (f *Files) Load(context.Context) launcher.ModeState {
	recent := f.cfg.Index.Snapshot().Recent
	f.hits = make([]fileindex.Hit, 0, min(len(recent), FileRows))
	for _, p := range recent[:min(len(recent), FileRows)] {
		f.hits = append(f.hits, fileindex.Hit{Path: p, Name: filepath.Base(p), Recent: true})
	}
	return f.state()
}

// Query searches the index; the list changes only when the files found
// do, and a search a newer query ended leaves it.
func (f *Files) Query(ctx context.Context, query string) (launcher.ModeState, bool) {
	q := fileindex.ParseQuery(query, f.cfg.Negate)
	if q.Empty() {
		before := f.hits
		state := f.Load(ctx)
		return state, !slices.Equal(before, f.hits)
	}
	hits, err := fileindex.Search(ctx, f.cfg.Index.Snapshot(), q, FileRows)
	if err != nil || slices.Equal(hits, f.hits) {
		return launcher.ModeState{}, false
	}
	f.hits = hits
	return f.state(), true
}

func (f *Files) state() launcher.ModeState {
	items := make([]launcher.Item, len(f.hits))
	for i, h := range f.hits {
		items[i] = f.item(h)
	}
	return launcher.ModeState{Items: items, Prompt: config.LauncherModeFiles, NoCustom: true}
}

// item is a file's row: its name, then its folder as secondary text, a
// thumbnail drawn only once the row is, and the name to match.
func (f *Files) item(h fileindex.Hit) launcher.Item {
	var icon launcher.Icon = launcher.IconName(symbolic.Folder)
	if !h.Dir {
		icon = launcher.FileThumbnail(h.Path)
	}
	return launcher.Item{Display: h.Name, Secondary: f.folder(h.Path), MatchText: h.Name, Icon: icon, Info: &h.Path}
}

// folder is path's folder as shown: under the home directory, ~/.
func (f *Files) folder(path string) string {
	dir := filepath.Dir(path)
	if f.cfg.Home == "" {
		return dir
	}
	if dir == f.cfg.Home {
		return "~"
	}
	if rest, ok := strings.CutPrefix(dir, f.cfg.Home+"/"); ok {
		return "~/" + rest
	}
	return dir
}

// Activate opens the file, or shows it in the file manager on the
// alternate accept.
func (f *Files) Activate(ctx context.Context, target launcher.Target, kind launcher.ActivateKind, _ string) launcher.Action {
	i, ok := target.Row()
	if !ok || int(i) >= len(f.hits) {
		return launcher.ActionNothing{}
	}
	h := f.hits[i]
	if _, alt := kind.(launcher.ActivateAlt); alt {
		if err := f.cfg.ShowItem(ctx, h.Path); err != nil {
			return failed(f.state(), shelllocale.T("launcher-files-show-failed", i18n.Str("what", h.Name)), err)
		}
		return launcher.ActionClose{}
	}
	if err := f.cfg.Open(h.Path); err != nil {
		return failed(f.state(), RanFailed(h.Name, err), err)
	}
	return launcher.ActionClose{}
}

// RowActions open the row's file and show it in the file manager.
func (f *Files) RowActions(index uint32) []launcher.RowAction {
	if int(index) >= len(f.hits) {
		return nil
	}
	return []launcher.RowAction{
		{Label: shelllocale.T("launcher-action-open"), Verb: launcher.ActivateDefault{}},
		{Label: shelllocale.T("launcher-action-reveal"), Verb: launcher.ActivateAlt{}},
	}
}
