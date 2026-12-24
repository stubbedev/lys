package files

import (
	"bufio"
	"context"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"sync"

	"github.com/stubbedev/lys/desktop/fileops"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/vfs"
	"github.com/stubbedev/lys/files/internal/locale"
	"github.com/stubbedev/lys/lib/archive"
	"github.com/stubbedev/lys/shell/shell/filebrowser"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

// archiveType is the type of the file at path as its name says, its
// alias resolved, and the kind of archive it names; false for a file
// on a network location or of no archive type.
func (f *Files) archiveType(path string) (string, archive.Kind, bool) {
	if vfs.IsRemote(path) {
		return "", archive.Kind{}, false
	}
	db := f.cfg.Browser.MIME
	mimeType := db.Canonical(db.TypeByName(filepath.Base(path)))
	k, ok := archive.KindOfType(mimeType)
	return mimeType, k, ok
}

// opensAsArchive reports whether opening the file at path extracts it,
// rather than opening it in an app.
func (f *Files) opensAsArchive(path string) bool {
	mimeType, _, ok := f.archiveType(path)
	return ok && archive.OpensAsArchive(mimeType)
}

// archiveItems are what the context menu offers for sel in t: to
// extract the archives selected, each beside itself or one into a
// folder of its name, and to compress the files selected into an
// archive of a format picked from a list.
func (f *Files) archiveItems(t *tab, sel []filebrowser.Entry) []widget.MenuItem {
	tr := locale.T()
	var items []widget.MenuItem
	var archives []string
	single := archive.Kind{}
	for _, e := range sel {
		_, k, ok := f.archiveType(e.Path)
		if e.IsDir || !ok {
			archives = nil
			break
		}
		archives, single = append(archives, e.Path), k
	}
	if len(archives) > 0 {
		items = append(items, widget.MenuItem{Label: tr.Get("files-extract-here"), OnClick: func() {
			for _, p := range archives {
				f.extract(p, "")
			}
		}})
		if len(archives) == 1 && single.Format != archive.Stream {
			stem := archive.Stem(filepath.Base(archives[0]))
			items = append(items,
				widget.MenuItem{Label: tr.Get("files-extract-to", i18n.Str("name", stem)), OnClick: func() { f.extract(archives[0], stem) }},
				widget.MenuItem{Label: tr.Get("files-browse"), OnClick: func() { f.browse(archives[0]) }},
			)
		}
	}
	dir := t.b.Dir()
	if t.virtual() || vfs.IsRemote(dir) || len(sel) == 0 {
		return items
	}
	names := make([]string, len(sel))
	for i, e := range sel {
		names[i] = filepath.Base(e.Path)
	}
	base := filepath.Base(dir)
	if len(sel) == 1 {
		base = names[0]
	}
	formats := make([]widget.MenuItem, len(archive.Targets))
	for i, target := range archive.Targets {
		c := compression{name: base + target.Extension(), target: target, dir: dir, names: names}
		formats[i] = widget.MenuItem{Label: c.name, OnClick: func() { f.compress(c) }}
	}
	return append(items, widget.MenuItem{Label: tr.Get("files-compress"), Items: formats})
}

// browse opens the archive at path as a read-only folder in a tab of
// its own: what it holds is extracted into a private folder under the
// browse folder, made read-only, and removed at Close.
func (f *Files) browse(path string) { f.browseWith(archiveFile{path: path}) }

type archiveFile struct {
	path, password string
}

func (a archiveFile) name() string { return filepath.Base(a.path) }

func (a archiveFile) stem() string { return archive.Stem(a.name()) }

// browseWith is browse, the archive's encrypted entries decrypted with
// its password.
func (f *Files) browseWith(a archiveFile) {
	if f.cfg.BrowseDir == "" {
		log.Printf("files: browse %s: no browse folder", a.path)
		f.cfg.Host.Toast(locale.T().Get("files-extract-failed", i18n.Str("name", a.name())), nil)
		return
	}
	root := f.cfg.BrowseDir
	var private browseFolder
	f.jobs.run(work{
		kind: browsing,
		name: a.name(),
		begin: func(obs fileops.Observer) task {
			return startTask(func(s *staged) error {
				var err error
				private, err = browseInto(s.ctx, root, a, reporter(obs))
				return err
			})
		},
		done: func(*fileops.Undo) {
			f.browsed = append(f.browsed, private)
			f.newTab(filepath.Join(private.dir, a.stem()), nil)
		},
		handled: f.passwordRetry(a, f.browseWith),
	})
}

// browseInto extracts the archive a into the folder of its stem in a
// private folder under root, locked by this instance, and makes it
// read-only; on failure it leaves nothing.
func browseInto(ctx context.Context, root string, a archiveFile, report func(archive.Progress)) (_ browseFolder, err error) {
	private, err := newBrowseFolder(root)
	if err != nil {
		return browseFolder{}, err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, private.release())
		}
	}()
	into, err := makeFolder(private.dir, a.stem())
	if err != nil {
		return browseFolder{}, err
	}
	if err := a.extract(ctx, into, report); err != nil {
		return browseFolder{}, err
	}
	return private, readOnly(into)
}

// readOnly takes the write permission off everything under dir, the
// folders last, so nothing in them is left writable; links are left
// as they are.
func readOnly(dir string) (err error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	var dirs []string
	err = fs.WalkDir(root.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir():
			dirs = append(dirs, p)
			return nil
		case d.Type()&fs.ModeSymlink != 0:
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		return root.Chmod(p, info.Mode().Perm()&^0o222)
	})
	for i := len(dirs) - 1; i >= 0 && err == nil; i-- {
		err = root.Chmod(dirs[i], 0o555)
	}
	return err
}

// closeBrowsed removes the private folders of the archives browsed.
func (f *Files) closeBrowsed() {
	for _, b := range f.browsed {
		if err := b.release(); err != nil {
			log.Printf("files: remove the archive browsed in %s: %v", b.dir, err)
		}
	}
	f.browsed = nil
}

// sweep removes, off the loop, the private folders a crashed instance
// left in the browse folder.
func (f *Files) sweep() {
	root := f.cfg.BrowseDir
	if root == "" {
		return
	}
	offLoop(f, func() error { return sweepBrowsed(root) }, func(err error) {
		if err != nil {
			log.Printf("files: sweep the archives browsed before: %v", err)
		}
	})
}

// extractOnOpen extracts the archive at path into a folder of its name
// beside it, or a compressed file beside itself: what opening an
// archive does.
func (f *Files) extractOnOpen(path string) {
	folder := archive.Stem(filepath.Base(path))
	if _, k, _ := f.archiveType(path); k.Format == archive.Stream {
		folder = ""
	}
	f.extract(path, folder)
}

// extract extracts the archive at path into the folder it is in: into
// a folder named folder there, or, with folder "", each thing it holds
// beside it. What is extracted is put in place as a move is, a name
// already taken there asking as a conflict.
func (f *Files) extract(path, folder string) { f.extractWith(archiveFile{path: path}, folder) }

// extractWith is extract, its encrypted entries decrypted with its
// password; an archive that needs one, or another, asks for it and
// extracts again with what is given, whatever was written before
// removed with the job's private folder.
func (f *Files) extractWith(a archiveFile, folder string) {
	f.jobs.run(work{
		kind: extracting,
		name: a.name(),
		begin: func(obs fileops.Observer) task {
			return startStaged(filepath.Dir(a.path), obs, func(ctx context.Context, stage string, report func(archive.Progress)) ([]string, error) {
				into, err := makeFolder(stage, folder)
				if err != nil {
					return nil, err
				}
				if err := a.extract(ctx, into, report); err != nil {
					return nil, err
				}
				return entryNames(stage)
			})
		},
		handled: f.passwordRetry(a, func(a archiveFile) { f.extractWith(a, folder) }),
	})
}

// passwordRetry is what an archive's job does on an error: when the
// archive needs a password, or another, it asks for one and hands the
// archive with it to retry.
func (f *Files) passwordRetry(a archiveFile, retry func(archiveFile)) func(error) bool {
	return func(err error) bool {
		var title string
		switch {
		case errors.Is(err, archive.ErrPassword):
			title = "files-password-wrong"
		case errors.Is(err, archive.ErrEncrypted):
			title = "files-password-title"
		default:
			return false
		}
		f.askPassword(a, title, retry)
		return true
	}
}

// The responses of the password dialog.
const answerExtract = "extract"

// askPassword asks for the password of the archive a under the message
// title, and hands a with the one given to retry.
func (f *Files) askPassword(a archiveFile, title string, retry func(archiveFile)) {
	tr := locale.T()
	name := a.name()
	entry := widget.NewEntry(widget.TextFace{Font: f.cfg.Browser.Font, Px: widgets.TextPx(styling.Body, 1)}, 0)
	entry.SetEcho(widget.EchoPassword)
	entry.SetPlaceholder(tr.Get("files-password"))
	entry.AddClass("files-password")
	f.cfg.Host.Ask(Question{
		Title:   tr.Get(title, i18n.Str("name", name)),
		Body:    tr.Get("files-password-body"),
		Content: entry,
		Buttons: []app.DialogButton{
			{Label: tr.Get("files-cancel"), Response: app.ResponseCancel, Role: app.ButtonRoleCancel},
			{Label: tr.Get("files-extract"), Response: answerExtract, Role: app.ButtonRoleDefault},
		},
		Default: answerExtract, Cancel: app.ResponseCancel,
		Answer: func(response string) {
			if response == answerExtract {
				retry(archiveFile{path: a.path, password: entry.Text()})
			}
		},
	})
	if err := f.cfg.Host.Focus(entry); err != nil && !errors.Is(err, widget.ErrNotInTree) {
		log.Printf("files: focus the password of %s: %v", name, err)
	}
}

// extract extracts the archive a into the folder into.
func (a archiveFile) extract(ctx context.Context, into string, report func(archive.Progress)) (err error) {
	r, err := archive.OpenWithPassword(a.path, a.password)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, r.Close()) }()
	free, err := archive.FreeSpace(into)
	if err != nil {
		return err
	}
	return archive.Extract(ctx, r, into, archive.Options{Limits: archive.DefaultLimits, Free: free, Progress: report})
}

// makeFolder makes the folder named folder in dir and returns its
// path; with folder "", dir itself.
func makeFolder(dir, folder string) (string, error) {
	if folder == "" {
		return dir, nil
	}
	into := filepath.Join(dir, folder)
	if err := os.Mkdir(into, 0o755); err != nil { //nolint:gosec // a folder the user's files go in
		return "", err
	}
	return into, nil
}

// entryNames are the names of what dir holds.
func entryNames(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Name()
	}
	return names, nil
}

// compression is the archive name, of target, holding names in dir
// and written there.
type compression struct {
	name   string
	target archive.Target
	dir    string
	names  []string
}

// compress writes the archive c; a name already taken in its folder
// asks as a conflict.
func (f *Files) compress(c compression) {
	f.jobs.run(work{kind: compressing, name: c.name, begin: func(obs fileops.Observer) task {
		return startStaged(c.dir, obs, func(ctx context.Context, stage string, report func(archive.Progress)) ([]string, error) {
			return []string{c.name}, c.write(ctx, filepath.Join(stage, c.name), report)
		})
	}})
}

// write writes the archive at path.
func (c compression) write(ctx context.Context, path string, report func(archive.Progress)) (err error) {
	out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644) //nolint:gosec // an archive the user asked for
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, out.Close()) }()
	w := bufio.NewWriterSize(out, 1<<16)
	if err := archive.Create(ctx, w, c.target, c.dir, c.names, report); err != nil {
		return err
	}
	if err := w.Flush(); err != nil {
		return err
	}
	return out.Sync()
}

// extractFailure is the message an extraction stopped on err shows.
func extractFailure(err error) string {
	switch {
	case errors.Is(err, archive.ErrUnsupported):
		return "files-extract-unsupported"
	case errors.Is(err, archive.ErrCorrupt):
		return "files-extract-corrupt"
	case errors.Is(err, archive.ErrUnsafePath), errors.Is(err, archive.ErrUnsafeLink):
		return "files-extract-unsafe"
	case errors.Is(err, archive.ErrNoSpace):
		return "files-extract-no-space"
	case errors.Is(err, archive.ErrBomb):
		return "files-extract-bomb"
	}
	return "files-extract-failed"
}

// staged is an archive's extraction or compression: it writes into a
// private folder beside where its result goes, then moves what it made
// into place as a move does, conflicts asked of the observer, and
// removes the folder, so a failed or cancelled one leaves nothing half
// written.
type staged struct {
	ctx    context.Context
	cancel context.CancelFunc
	done   chan struct{}
	err    error
	mu     sync.Mutex
	move   *fileops.Job
}

// startStaged runs work into a private folder in dir, then moves the
// names it returns from there into dir.
func startStaged(dir string, obs fileops.Observer, work func(ctx context.Context, stage string, report func(archive.Progress)) ([]string, error)) *staged {
	return startTask(func(s *staged) error { return s.run(dir, obs, work) })
}

// startTask runs run in the background as a task, cancelled through
// the context it gives.
func startTask(run func(s *staged) error) *staged {
	ctx, cancel := context.WithCancel(context.Background())
	s := &staged{ctx: ctx, cancel: cancel, done: make(chan struct{})}
	go func() {
		defer close(s.done)
		defer cancel()
		s.err = run(s)
	}()
	return s
}

// reporter tells obs how far an archive's extraction or creation is.
func reporter(obs fileops.Observer) func(archive.Progress) {
	return func(p archive.Progress) {
		obs.Progress(fileops.Progress{Files: p.Entries, Bytes: p.Done, TotalBytes: p.Total, Current: p.Current})
	}
}

func (s *staged) run(dir string, obs fileops.Observer, work func(context.Context, string, func(archive.Progress)) ([]string, error)) (err error) {
	stage, err := os.MkdirTemp(dir, ".lys-files-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, removeStage(stage)) }()
	names, err := work(s.ctx, stage, reporter(obs))
	if err != nil {
		return err
	}
	sources := make([]string, len(names))
	for i, n := range names {
		sources[i] = filepath.Join(stage, n)
	}
	s.mu.Lock()
	if err := s.ctx.Err(); err != nil {
		s.mu.Unlock()
		return err
	}
	s.move = fileops.Start(fileops.Move{Sources: sources, Dest: dir}, obs)
	s.mu.Unlock()
	_, err = s.move.Wait()
	return err
}

// Cancel stops the work, or the move once it started.
func (s *staged) Cancel() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cancel()
	if s.move != nil {
		s.move.Cancel()
	}
}

// Wait waits for the end; what was moved into place is not undone.
func (s *staged) Wait() (*fileops.Undo, error) {
	<-s.done
	return nil, s.err
}

// removeStage removes a private folder whatever the folders extracted
// into it forbid: they are made writable first.
func removeStage(stage string) error {
	err := filepath.WalkDir(stage, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return err
		}
		return os.Chmod(p, 0o700) //nolint:gosec // the job's own folder, searchable so it can be emptied
	})
	return errors.Join(err, os.RemoveAll(stage))
}
