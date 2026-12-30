// Package contentindex finds files by the text in them: the text files,
// Markdown, PDFs and office documents under the roots it is given, and
// the text OCR reads in the screenshots of the screenshot folders. Index
// keeps that text in an FTS5 database under the cache directory, reads
// it in the background on a thread of the lowest priority, up to a size
// cap, and follows the files through the file index's inotify watches
// (fileindex.Config.Touched) and the screenshot folders' own.
package contentindex

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/stubbedev/fsd"

	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/lib/livedb"
	"github.com/stubbedev/lys/lib/textsearch"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/service/fileindex"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// Kind is what a document of the index is: a file under a root, read
// for its text, or a screenshot, read by OCR.
type Kind uint8

// The kinds.
const (
	Files Kind = iota + 1
	Shots
)

// literal is k as SQL spells it.
func (k Kind) literal() string { return strconv.Itoa(int(k)) }

// Format is how a file's text is read, by its name.
type Format uint8

// The formats: none, text read as it is, a document read through the
// confined document helper, and a picture read by OCR.
const (
	Unread Format = iota
	Text
	Document
	Picture
)

// ErrUnreadable is a file whose text cannot be read (damaged, encrypted,
// not text at all): it is kept with none, and read again only once it
// changes.
var ErrUnreadable = errors.New("contentindex: the file's text cannot be read")

// Reader reads the text of the files Index does not read itself.
type Reader interface {
	// Document is the text of the document at path, about limit bytes
	// of it at most.
	Document(ctx context.Context, path string, limit int) (string, error)
	// Picture is the text OCR reads in the picture at path.
	Picture(ctx context.Context, path string) (string, error)
}

// The index's bounds: the text it holds in all unless told otherwise,
// the most it keeps of one file, and the largest file it reads.
const (
	DefaultMaxBytes int64 = 256 << 20
	maxTextBytes          = 1 << 20
	maxFileBytes          = 64 << 20
)

// fileName is the index's database under lys-shell's cache directory.
const fileName = "content-index.db"

// DefaultPath is where the index is kept under env's cache directory.
func DefaultPath(env xdg.Env) (string, error) {
	dir, ok := env.CacheDir(identity.Name)
	if !ok {
		return "", errors.New("contentindex: neither XDG_CACHE_HOME nor HOME is an absolute path")
	}
	return filepath.Join(dir, fileName), nil
}

// Config is what an index reads and where it keeps it.
type Config struct {
	// Path is the database.
	Path string
	// Roots are the trees whose files' text is read.
	Roots []string
	// ShotDirs are the folders whose pictures OCR reads, not below them.
	ShotDirs []string
	// Rules leave out what the file index leaves out: hidden names and
	// the excluded folders.
	Rules fileindex.Rules
	// Format is how a file is read, by its name.
	Format func(name string) Format
	// Read reads documents and pictures.
	Read Reader
	// MaxBytes caps the text held in all; 0 is DefaultMaxBytes.
	MaxBytes int64
}

// Index keeps the text of its roots' files and its folders' screenshots
// for as long as it is open. Its reading runs on one goroutine of its
// own; Search and Lines are safe from any.
type Index struct {
	cfg      Config
	store    *Store
	shots    *fsd.Watcher
	shotDirs map[string]string
	cancel   context.CancelFunc
	done     chan struct{}
	once     sync.Once

	mu      sync.Mutex
	pending work
	wake    chan struct{}
}

// work is what waits to be read again: every root, every screenshot
// folder, or the directories and screenshots named.
type work struct {
	files, shots bool
	dirs         map[string]struct{}
	shotPaths    map[string]struct{}
}

// Open opens the index at cfg.Path and starts reading behind it: every
// root and screenshot folder now, and again what changes.
func Open(cfg Config) (*Index, error) {
	if cfg.MaxBytes <= 0 {
		cfg.MaxBytes = DefaultMaxBytes
	}
	store, err := OpenStore(cfg.Path)
	if err != nil {
		return nil, err
	}
	shots, err := fsd.New(fsd.WithKinds(fsd.Create, fsd.Delete, fsd.CloseWrite))
	if err != nil {
		return nil, errors.Join(fmt.Errorf("contentindex: watch the screenshot folders: %w", err), store.Close())
	}
	shotDirs := make(map[string]string, len(cfg.ShotDirs))
	for _, dir := range cfg.ShotDirs {
		shotDirs[filepath.Clean(dir)] = dir
		if err := shots.Add(fsd.Literal(dir) + "/*"); err != nil {
			log.Printf("contentindex: screenshots added to %s later stay unread until lys-shell restarts: %v", dir, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	ix := &Index{cfg: cfg, store: store, shots: shots, shotDirs: shotDirs, cancel: cancel, done: make(chan struct{}), wake: make(chan struct{}, 1)}
	ix.pending = work{files: len(cfg.Roots) > 0, shots: len(cfg.ShotDirs) > 0}
	ix.notify()
	go ix.followShots(ctx, shots.Events(), shots.Errors())
	go ix.run(ctx)
	return ix, nil
}

// Close stops reading, waits for the reading goroutine to end and
// closes the database.
func (ix *Index) Close() {
	ix.once.Do(func() {
		ix.cancel()
		_ = ix.shots.Close()
		<-ix.done
		if err := ix.store.Close(); err != nil {
			log.Printf("contentindex: %v", err)
		}
	})
}

// Touched implements fileindex.Config.Touched: what the file index read
// is read again here, as far as it lies under a root. It never blocks.
func (ix *Index) Touched(t fileindex.Touched) {
	ix.mu.Lock()
	if t.All {
		ix.pending.files = len(ix.cfg.Roots) > 0
	}
	for _, dir := range t.Dirs {
		if !ix.underRoot(dir) {
			continue
		}
		if ix.pending.dirs == nil {
			ix.pending.dirs = map[string]struct{}{}
		}
		ix.pending.dirs[dir] = struct{}{}
	}
	ix.mu.Unlock()
	ix.notify()
}

// underRoot reports whether path is a root or below one.
func (ix *Index) underRoot(path string) bool {
	return slices.ContainsFunc(ix.cfg.Roots, func(root string) bool { return Within(root, path) })
}

// Within reports whether path is dir or below it.
func Within(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, "../")
}

func (ix *Index) notify() {
	select {
	case ix.wake <- struct{}{}:
	default:
	}
}

// followShots reads a screenshot again when it is made, removed, or
// closed after writing, so one being written is read once it is whole,
// and the screenshot folders whole when the watch lost events.
func (ix *Index) followShots(ctx context.Context, events <-chan fsd.Event, errs <-chan error) {
	for {
		select {
		case <-ctx.Done():
			return
		case ev, open := <-events:
			if !open {
				return
			}
			ix.mu.Lock()
			if ix.pending.shotPaths == nil {
				ix.pending.shotPaths = map[string]struct{}{}
			}
			ix.pending.shotPaths[ev.Path] = struct{}{}
			ix.mu.Unlock()
		case err, open := <-errs:
			if !open {
				errs = nil
				continue
			}
			if !errors.Is(err, fsd.ErrOverflow) {
				log.Printf("contentindex: %v", err)
				continue
			}
			ix.mu.Lock()
			ix.pending.shots = true
			ix.mu.Unlock()
		}
		ix.notify()
	}
}

// take hands over what waits to be read.
func (ix *Index) take() work {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	w := ix.pending
	ix.pending = work{}
	return w
}

// run reads what waits, at the lowest priority, until the index closes.
func (ix *Index) run(ctx context.Context) {
	defer close(ix.done)
	if err := atLowestPriority(); err != nil {
		log.Printf("contentindex: reading at the usual priority: %v", err)
	}
	r := reading{ix: ix}
	for {
		select {
		case <-ctx.Done():
			return
		case <-ix.wake:
		}
		if err := r.do(ctx, ix.take()); err != nil && ctx.Err() == nil {
			log.Printf("contentindex: %v", err)
		}
	}
}

// reading is the reading goroutine's own state: whether it said the
// index holds its cap.
type reading struct {
	ix         *Index
	loggedFull bool
}

func (r *reading) do(ctx context.Context, w work) error {
	var errs []error
	if w.shots {
		errs = append(errs, r.sweep(ctx, Shots, r.ix.shotCandidates))
	} else {
		for _, path := range slices.Sorted(maps.Keys(w.shotPaths)) {
			if ctx.Err() != nil {
				break
			}
			errs = append(errs, r.syncShot(ctx, path))
		}
	}
	if w.files {
		errs = append(errs, r.sweep(ctx, Files, r.ix.fileCandidates))
	} else {
		dirs := make([]string, 0, len(w.dirs))
		for dir := range w.dirs {
			dirs = append(dirs, dir)
		}
		slices.Sort(dirs)
		for _, dir := range dirs {
			if ctx.Err() != nil {
				break
			}
			errs = append(errs, r.syncDir(ctx, dir))
		}
	}
	return errors.Join(errs...)
}

// candidate is a file the index reads: its folder, name, stamp and
// format.
type candidate struct {
	folder, name string
	stamp        Stamp
	format       Format
}

func (c candidate) path() string { return filepath.Join(c.folder, c.name) }

// fileCandidates are the files under the roots whose text is read, as
// the file index walks them.
func (ix *Index) fileCandidates(ctx context.Context) map[string]candidate {
	out := map[string]candidate{}
	fileindex.Walk(ctx, ix.cfg.Roots, fileindex.Bound{Rules: ix.cfg.Rules, Limit: fileindex.DefaultMax}, func(d fileindex.Dir) {
		ix.addCandidates(out, Files, d.Path, d.Names)
	})
	return out
}

// shotCandidates are the pictures in the screenshot folders.
func (ix *Index) shotCandidates(context.Context) map[string]candidate {
	out := map[string]candidate{}
	for _, dir := range ix.cfg.ShotDirs {
		if l, err := ix.cfg.Rules.List(dir); err == nil {
			ix.addCandidates(out, Shots, dir, l.Names)
		}
	}
	return out
}

// addCandidates adds the children of folder a document of kind is read
// from to out.
func (ix *Index) addCandidates(out map[string]candidate, kind Kind, folder string, children fileindex.Names) {
	for _, c := range children.All() {
		if c.Dir {
			continue
		}
		if cand, ok := ix.candidateOf(kind, folder, c.Name); ok {
			out[cand.path()] = cand
		}
	}
}

// candidateOf is folder/name as a document of kind is read from, if it is
// a regular file of a format kind reads.
func (ix *Index) candidateOf(kind Kind, folder, name string) (candidate, bool) {
	format := ix.cfg.Format(name)
	if !kind.reads(format) {
		return candidate{}, false
	}
	info, err := os.Lstat(filepath.Join(folder, name))
	if err != nil || !info.Mode().IsRegular() {
		return candidate{}, false
	}
	return candidate{folder: folder, name: name, stamp: stampOf(info), format: format}, true
}

// reads reports whether a document of k is read in format.
func (k Kind) reads(f Format) bool {
	if k == Shots {
		return f == Picture
	}
	return f == Text || f == Document
}

func stampOf(info fs.FileInfo) Stamp {
	return Stamp{Mtime: info.ModTime().UnixNano(), Size: info.Size()}
}

// sweep brings every document of kind up to candidates: those gone are
// forgotten, those changed or new read.
func (r *reading) sweep(ctx context.Context, kind Kind, candidates func(context.Context) map[string]candidate) error {
	want := candidates(ctx)
	var gone []int64
	folder, name := "", ""
	for {
		docs, err := r.ix.store.Page(ctx, kind, folder, name)
		if err != nil {
			return err
		}
		for _, d := range docs {
			c, ok := want[d.Path()]
			switch {
			case !ok:
				gone = append(gone, d.ID)
			case c.stamp == d.Stamp:
				delete(want, d.Path())
			}
		}
		if len(docs) < pageRows {
			break
		}
		folder, name = docs[len(docs)-1].Folder, docs[len(docs)-1].Name
	}
	if err := r.ix.store.Drop(ctx, gone); err != nil {
		return err
	}
	paths := make([]string, 0, len(want))
	for p := range want {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	for _, p := range paths {
		if ctx.Err() != nil {
			return nil
		}
		if err := r.read(ctx, kind, want[p]); err != nil {
			return err
		}
	}
	return nil
}

// syncShot brings the screenshot at path up to the disk: read again when
// it changed, forgotten when it is gone.
func (r *reading) syncShot(ctx context.Context, path string) error {
	folder, ok := r.ix.shotDirs[filepath.Dir(path)]
	if !ok {
		return fmt.Errorf("%s is in no screenshot folder", path)
	}
	name := filepath.Base(path)
	held, isHeld, err := r.ix.store.Doc(ctx, Shots, folder, name)
	if err != nil {
		return err
	}
	c, ok := r.ix.candidateOf(Shots, folder, name)
	switch {
	case !ok && isHeld:
		return r.ix.store.Drop(ctx, []int64{held.ID})
	case !ok, isHeld && held.Stamp == c.stamp:
		return nil
	}
	return r.read(ctx, Shots, c)
}

// syncDir brings the files of dir up to the disk, forgets dir's tree
// when it is gone, and walks a folder in it the index holds nothing of.
func (r *reading) syncDir(ctx context.Context, dir string) error {
	l, err := r.ix.cfg.Rules.List(dir)
	if err != nil {
		return r.ix.store.DropTree(ctx, Files, dir)
	}
	want := map[string]candidate{}
	r.ix.addCandidates(want, Files, dir, l.Names)
	docs, err := r.ix.store.Folder(ctx, Files, dir, fileindex.DefaultMax)
	if err != nil {
		return err
	}
	var gone []int64
	for _, d := range docs {
		c, ok := want[d.Path()]
		switch {
		case !ok:
			gone = append(gone, d.ID)
		case c.stamp == d.Stamp:
			delete(want, d.Path())
		}
	}
	if err := r.ix.store.Drop(ctx, gone); err != nil {
		return err
	}
	for _, c := range l.All() {
		if !c.Dir {
			continue
		}
		sub := filepath.Join(dir, c.Name)
		held, err := r.ix.store.HasTree(ctx, Files, sub)
		if err != nil {
			return err
		}
		if !held {
			fileindex.Walk(ctx, []string{sub}, fileindex.Bound{Rules: r.ix.cfg.Rules, Limit: fileindex.DefaultMax}, func(d fileindex.Dir) {
				r.ix.addCandidates(want, Files, d.Path, d.Names)
			})
		}
	}
	paths := make([]string, 0, len(want))
	for p := range want {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	for _, p := range paths {
		if ctx.Err() != nil {
			return nil
		}
		if err := r.read(ctx, Files, want[p]); err != nil {
			return err
		}
	}
	return nil
}

// read reads c's text and keeps it, unless the index holds its cap,
// which is logged once. A file too large or unreadable is kept with no
// text, so it is not read again until it changes.
func (r *reading) read(ctx context.Context, kind Kind, c candidate) error {
	total, err := r.ix.store.Total(ctx)
	if err != nil {
		return err
	}
	if total >= r.ix.cfg.MaxBytes {
		if !r.loggedFull {
			r.loggedFull = true
			log.Printf("contentindex: holding its cap of %d bytes of text; files read later are left out", r.ix.cfg.MaxBytes)
		}
		return nil
	}
	text, err := r.ix.textOf(ctx, c)
	switch {
	case ctx.Err() != nil:
		return nil
	case errors.Is(err, ErrUnreadable):
		text = ""
	case err != nil:
		log.Printf("contentindex: read %s: %v", c.path(), err)
		text = ""
	}
	return r.ix.store.Put(ctx, kind, c.folder, c.name, c.stamp, text)
}

// textOf is c's text, at most maxTextBytes of it; a file larger than
// maxFileBytes is unreadable.
func (ix *Index) textOf(ctx context.Context, c candidate) (string, error) {
	if c.stamp.Size > maxFileBytes {
		return "", fmt.Errorf("%w: %s is over %d bytes", ErrUnreadable, c.path(), maxFileBytes)
	}
	var text string
	var err error
	switch c.format {
	case Text:
		text, err = readText(c.path())
	case Document:
		text, err = ix.cfg.Read.Document(ctx, c.path(), maxTextBytes)
	case Picture:
		text, err = ix.cfg.Read.Picture(ctx, c.path())
	default:
		return "", fmt.Errorf("%w: %s is in no format the index reads", ErrUnreadable, c.path())
	}
	return clip(text), err
}

// readText is the first maxTextBytes of the text file at path; one that
// is not UTF-8 text is unreadable.
func readText(path string) (string, error) {
	f, err := livedb.Open(path)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrUnreadable, err)
	}
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(io.LimitReader(f, maxTextBytes))
	if err != nil {
		return "", fmt.Errorf("%w: read %s: %w", ErrUnreadable, path, err)
	}
	text := clip(string(b))
	if !utf8.ValidString(text) || strings.IndexByte(text, 0) >= 0 {
		return "", fmt.Errorf("%w: %s is not UTF-8 text", ErrUnreadable, path)
	}
	return text, nil
}

// clip is text cut to maxTextBytes, at a rune's start, without the
// partial rune a cut read may end in.
func clip(text string) string {
	if len(text) > maxTextBytes {
		text = text[:maxTextBytes]
	}
	for i := 0; i < utf8.UTFMax && len(text) > 0; i++ {
		r, size := utf8.DecodeLastRuneInString(text)
		if r != utf8.RuneError || size != 1 {
			break
		}
		text = text[:len(text)-1]
	}
	return text
}

// Search is up to limit documents of kind whose text holds every word
// of q, best first.
func (ix *Index) Search(ctx context.Context, kind Kind, q textsearch.Query, limit int) ([]Hit, error) {
	return ix.store.Search(ctx, kind, q, limit)
}

// Lines are the lines of the document id that hold a word of q, its
// matches marked.
func (ix *Index) Lines(ctx context.Context, id int64, q textsearch.Query) ([]launcher.PreviewLine, error) {
	text, err := ix.store.Text(ctx, id)
	if err != nil {
		return nil, err
	}
	return lines(q, text), nil
}
