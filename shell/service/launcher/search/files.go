package search

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/service/fileindex"
	"github.com/stubbedev/lys/shell/service/launcher"
)

const (
	// recentRank lifts a recent file over one merely indexed.
	recentRank = 24
	// pathRowsMax bounds a directory listing answered for a typed path.
	pathRowsMax = 30
)

// FileIndex is the index the files source reads (*fileindex.Index).
type FileIndex interface {
	Snapshot() *fileindex.Snapshot
	Changes() (ticks <-chan struct{}, stop func())
}

// FilesConfig is what Files reads and how it shows it.
type FilesConfig struct {
	Index FileIndex
	// Home abbreviates paths and resolves a leading ~.
	Home string
	// Previews asks for the side pane.
	Previews bool
	// Send sends a file by mail; nil offers no Send by Mail.
	Send     SendByMail
	SendFile FileSend
	// Ops moves, copies, trashes and compresses the files of the buffer;
	// nil offers none of them.
	Ops FileOps
	// Hash is the actions copying a file's hashes (FileHashActions); nil
	// offers none.
	Hash func(path string) []Action
}

// Files searches the recent files and the shell's file index, and
// answers a typed path with its directory's contents.
type Files struct {
	env Env
	cfg FilesConfig
}

// NewFiles builds the provider.
func NewFiles(env Env, cfg FilesConfig) *Files { return &Files{env: env, cfg: cfg} }

// Spec implements Provider.
func (*Files) Spec() Spec {
	return Spec{Section: SectionFiles, MinQuery: 2, Weight: -8}
}

// Stamp implements Stamped: the rows are the index snapshot they were
// built from, and a snapshot is never written again, so the index
// holding another one says they have moved on. It is read from the
// index rather than remembered, so a session's own provider names the
// same version as the one that loaded them.
func (f *Files) Stamp() any { return f.cfg.Index.Snapshot() }

// Load implements Provider.
func (f *Files) Load(ctx context.Context, publish func([]Entry)) { f.LoadStaged(ctx, publish) }

// LoadStaged implements Staged: the index as it stands, and once more
// when its first walk ends if it had not. Only the session's end before
// that cuts it short.
func (f *Files) LoadStaged(session context.Context, publish func([]Entry)) bool {
	return loadIndex(session, f.cfg.Index, func(snap *fileindex.Snapshot) { publish(f.entries(snap)) })
}

// loadIndex hands show the index as it stands, and once more when its
// first walk ends if it had not, reporting whether the session's end cut
// that short.
func loadIndex(session context.Context, index FileIndex, show func(*fileindex.Snapshot)) bool {
	ticks, stop := index.Changes()
	defer stop()
	snap := index.Snapshot()
	show(snap)
	for !snap.Ready {
		select {
		case <-session.Done():
			return false
		case _, open := <-ticks:
			if !open {
				return false
			}
		}
		snap = index.Snapshot()
		show(snap)
	}
	return true
}

// entries are the rows: recents first and only once. A row's path and
// its folder as shown live in one block the rows share, its title in
// the index's own name, so fifty thousand rows are a few allocations
// rather than a few per row.
func (f *Files) entries(snap *fileindex.Snapshot) []Entry {
	total := len(snap.Recent) + len(snap.Files)
	seen := make(map[string]struct{}, len(snap.Recent))
	out := make([]Entry, 0, total)
	data := make([]fileData, total)
	size := 0
	for _, p := range snap.Recent {
		size += len(p)
	}
	for _, file := range snap.Files {
		size += len(file.Folder) + 1 + len(file.Name)
	}
	var block strings.Builder
	block.Grow(size)
	icons := map[string]launcher.Icon{}
	add := func(path, title, shown string, dir bool, rank int) {
		d := &data[len(out)]
		*d = fileData{path: path, dir: dir}
		out = append(out, f.entry(d, fileRow{title: title, shown: shown, rank: rank}, icons))
	}
	for _, p := range snap.Recent {
		seen[p] = struct{}{}
		add(p, p[strings.LastIndexByte(p, '/')+1:], f.displayDir(folderOf(p), &block), false, recentRank)
	}
	folder, shown := "", ""
	for _, file := range snap.Files {
		if file.Folder != folder {
			folder, shown = file.Folder, f.displayDir(file.Folder, &block)
		}
		at := block.Len()
		block.WriteString(folder)
		if !strings.HasSuffix(folder, "/") {
			block.WriteByte('/')
		}
		block.WriteString(file.Name)
		path := block.String()[at:]
		if _, dup := seen[path]; dup {
			continue
		}
		add(path, file.Name, shown, file.Dir, 0)
	}
	return out
}

// folderOf is the folder path is in.
func folderOf(path string) string { return path[:max(strings.LastIndexByte(path, '/'), 1)] }

// displayDir is dir as shown: under the home directory, ~/. Outside it
// dir's own bytes serve, and within it the shortened form goes in the
// shared block.
func (f *Files) displayDir(dir string, block *strings.Builder) string {
	rest, ok := xdg.CutHome(dir, f.cfg.Home)
	if !ok {
		return dir
	}
	start := block.Len()
	block.WriteByte('~')
	block.WriteString(rest)
	return block.String()[start:]
}

// fileRow is how a file's row reads: its title, the folder shown under
// it, and its rank.
type fileRow struct {
	title, shown string
	rank         int
}

// entry is d's row; icons keeps each extension's icon once looked up,
// nil keeps none.
func (f *Files) entry(d *fileData, row fileRow, icons map[string]launcher.Icon) Entry {
	path := d.path
	e := Entry{ID: path, Learn: path, Title: row.title, Subtitle: row.shown, Data: d, Rank: row.rank}
	if d.dir {
		e.Icon = iconFolder
		e.Completion = strings.TrimSuffix(e.Subtitle, "/") + "/" + e.Title + "/"
		return e
	}
	ext := e.Title[max(strings.LastIndexByte(e.Title, '.'), 0):]
	icon, ok := icons[ext]
	if !ok {
		icon = launcher.IconMime(path)
		if icons != nil && strings.HasPrefix(ext, ".") {
			icons[ext] = icon
		}
	}
	e.Icon = icon
	if f.cfg.Previews {
		e.Preview = launcher.Preview{Path: path}
	}
	return e
}

type fileData struct {
	path string
	dir  bool
}

// Answer implements Answerer: a query that is a path lists its directory
// filtered by the name being typed. It is one directory read, on the
// engine goroutine.
func (f *Files) Answer(query string) []Entry {
	q := strings.TrimSpace(query)
	if !strings.HasPrefix(q, "/") && q != "~" && !strings.HasPrefix(q, "~/") {
		return nil
	}
	full := xdg.ExpandHome(q, f.cfg.Home)
	dir, prefix := full, ""
	if !strings.HasSuffix(full, "/") {
		dir, prefix = filepath.Dir(full), filepath.Base(full)
	}
	if q == "~" {
		dir, prefix = f.cfg.Home, ""
	}
	listing, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	folded := strings.ToLower(prefix)
	var block strings.Builder
	shown := f.displayDir(filepath.Clean(dir), &block)
	out := make([]Entry, 0, min(len(listing), pathRowsMax))
	for _, d := range listing {
		name := d.Name()
		if strings.HasPrefix(name, ".") && !strings.HasPrefix(prefix, ".") {
			continue
		}
		if !strings.HasPrefix(strings.ToLower(name), folded) {
			continue
		}
		data := &fileData{path: filepath.Join(dir, name), dir: d.IsDir()}
		out = append(out, f.entry(data, fileRow{title: name, shown: shown}, nil))
		if len(out) == pathRowsMax {
			break
		}
	}
	return out
}

// Actions implements Provider.
func (f *Files) Actions(e Entry) []Action {
	d, ok := e.Data.(*fileData)
	if !ok {
		return nil
	}
	open := f.env.openPathAction(i18n.T("launcher-action-open"), d.path)
	terminalAt := filepath.Dir(d.path)
	if d.dir {
		terminalAt = d.path
	}
	terminal := Action{Title: i18n.T("launcher-action-open-terminal-here"), Icon: "ld-terminal-symbolic", Run: func(context.Context) Outcome {
		return f.env.terminalAt(i18n.T("launcher-action-open-terminal-here"), terminalAt)
	}}
	actions := append([]Action{open}, f.env.revealAction(d.path)...)
	if f.env.FileApps != nil && !d.dir {
		actions = append(actions, f.env.openWith(d.path))
	}
	actions = append(actions,
		terminal,
		copyAction(i18n.T("launcher-action-copy-path"), d.path),
		copyAction(i18n.T("launcher-action-copy-name"), filepath.Base(d.path)),
	)
	if f.cfg.Hash != nil && !d.dir {
		actions = append(actions, f.cfg.Hash(d.path)...)
	}
	if f.cfg.Send != nil && !d.dir {
		actions = append(actions, f.cfg.Send([]string{d.path}))
	}
	if f.cfg.SendFile != nil && !d.dir {
		actions = append(actions, f.cfg.SendFile(d.path))
	}
	return actions
}

// openWith is Open With…: a level of the apps that open path, read as
// it opens.
func (env Env) openWith(path string) Action {
	title := i18n.T("launcher-action-open-with")
	there := func() Outcome { return pathGone(path) }
	return Action{Title: title, Icon: "ld-app-window-symbolic", Run: func(context.Context) Outcome {
		if gone := there(); gone != nil {
			return gone
		}
		apps, err := env.FileApps(path)
		if err != nil {
			return failed(title, err)
		}
		return appsLevel(title, filepath.Base(path), apps, there)
	}}
}

// appsLevel is a level of apps to open what is called name with, titled
// title; gone says it has gone (nil while it is there) before an app is
// started. No apps stays, saying so.
func appsLevel(title, name string, apps []FileApp, gone func() Outcome) Outcome {
	if len(apps) == 0 {
		return Stay{Message: i18n.T("launcher-open-with-none", i18n.Str("name", name))}
	}
	entries := make([]Entry, len(apps))
	for i, app := range apps {
		entries[i] = Entry{ID: strconv.Itoa(i), Title: app.Name, Icon: appIcon(app.Icon, appFallbackIcon), Data: Action{
			Title: app.Name, Icon: "ld-external-link-symbolic", Run: func(context.Context) Outcome {
				if o := gone(); o != nil {
					return o
				}
				if err := app.Open(); err != nil {
					return failed(app.Name, err)
				}
				return Close{}
			},
		}}
	}
	return Push{Level: &Level{Title: name, Placeholder: title, Providers: []Provider{&fixedProvider{entries: entries}}}}
}

// fileSet acts on the files of the buffer.
func (f *Files) fileSet() FileSet {
	return FileSet{Env: f.env, Home: f.cfg.Home, Ops: f.cfg.Ops, Send: f.cfg.Send, SendFile: f.cfg.SendFile}
}

// Markable implements Marker: a file, not a folder, into the file buffer
// while there is something to do with the files in it.
func (f *Files) Markable(e Entry) bool {
	d, ok := e.Data.(*fileData)
	return ok && !d.dir && f.fileSet().acts()
}

// MarkedActions implements Marker: what the file buffer's files can be
// moved, copied, trashed, compressed or sent by mail with, together.
func (f *Files) MarkedActions(marked []Entry) []Action {
	paths := make([]string, 0, len(marked))
	for _, e := range marked {
		if d, ok := e.Data.(*fileData); ok {
			paths = append(paths, d.path)
		}
	}
	return f.fileSet().Actions(paths)
}
