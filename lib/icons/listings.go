package icons

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/atomicfile"
	"github.com/stubbedev/lys/lib/debug"
)

// listingsMagic heads a listings file: the format and its version.
const listingsMagic = "lys-icon-listings-v1\n"

// listingsLimit bounds the listings file a process reads: every icon
// file name of every theme a session has fits far below it.
const listingsLimit = 64 << 20

// dirStamp is what a directory's listing depends on: a directory with
// the same device, inode and modification time holds the same entries.
type dirStamp struct {
	dev, ino  uint64
	sec, nsec int64
	missing   bool
}

func stampOf(st *unix.Stat_t) dirStamp {
	return dirStamp{dev: st.Dev, ino: st.Ino, sec: st.Mtim.Sec, nsec: st.Mtim.Nsec}
}

// keptBase is a base directory as a build found it: the directory its
// path resolved to, and that directory's identity, which a later launch
// checks with one stat instead of resolving every link of the path.
type keptBase struct {
	real  string
	stamp dirStamp
}

// baseStamp is a directory's identity: its device, inode and change
// time, which a directory created in the place of another does not
// share.
func baseStamp(st *unix.Stat_t) dirStamp {
	return dirStamp{dev: st.Dev, ino: st.Ino, sec: st.Ctim.Sec, nsec: st.Ctim.Nsec}
}

type keptListing struct {
	stamp   dirStamp
	entries []dirEntry
}

// listings keeps the directory listings an icon index is built from
// across processes, in one file under the user's cache directory, so a
// launch reads its icon directories again only where they may have
// changed. A base directory whose real path lies in an immutable store
// (stable) and is the one the file recorded is trusted whole, its
// listings read without a syscall each; any other directory is stat'ed
// and listed again when its device, inode or modification time moved. A
// file that is truncated, corrupt or of another format is not trusted:
// the listings are read from the disk again and the file rewritten.
//
// The listings are only of use while an index is built, and hold every
// file of every theme directory, so they are in memory only from over to
// save.
type listings struct {
	path   string
	stable func(real string) bool

	mu    sync.Mutex
	bases map[string]keptBase
	dirs  map[string]keptListing
	used  map[string]bool
	dirty bool
}

// storeStable reports a real path inside the Nix store, whose contents
// never change once a path exists.
func storeStable(real string) bool { return strings.HasPrefix(real, "/nix/store/") }

func newListings(path string, stable func(string) bool) *listings {
	l := &listings{path: path, stable: stable}
	l.forget()
	return l
}

func (l *listings) forget() {
	l.bases, l.dirs, l.used = map[string]keptBase{}, map[string]keptListing{}, map[string]bool{}
	l.dirty = false
}

func (l *listings) load() {
	data, err := readLimited(l.path, listingsLimit)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err == nil {
		err = l.decode(data)
	}
	if err != nil {
		debug.Log("icons", "icon listings %s not used: %v", l.path, err)
		l.dirty = true
	}
}

func readLimited(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path) //nolint:gosec // the path is the user's own cache directory
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	var st unix.Stat_t
	if err := unix.Fstat(int(f.Fd()), &st); err != nil {
		return nil, &fs.PathError{Op: "fstat", Path: path, Err: err}
	}
	if st.Size > limit {
		return nil, fmt.Errorf("icons: %s is %d bytes, above the %d a listings file may be", path, st.Size, limit)
	}
	data := make([]byte, st.Size)
	n, err := f.ReadAt(data, 0)
	if n != len(data) {
		return nil, fmt.Errorf("icons: read %s: %d of %d bytes: %w", path, n, len(data), err)
	}
	return data, nil
}

// over is fsys with its directory listings answered from l for an index
// built over baseDirs.
func (l *listings) over(fsys themeFS, baseDirs []string) themeFS {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.forget()
	l.load()
	o := &listedFS{themeFS: fsys, l: l}
	for _, base := range baseDirs {
		o.bases = append(o.bases, listedBase{dir: filepath.Clean(base), stable: l.stableBase(base)})
	}
	return o
}

// stableBase reports whether base resolves to the directory it resolved
// to when its listings were kept, and that directory is stable. One
// stat answers while the directory is the same; only a base that moved
// is resolved link by link again.
func (l *listings) stableBase(base string) bool {
	var st unix.Stat_t
	if err := unix.Stat(base, &st); err != nil {
		return false
	}
	stamp := baseStamp(&st)
	if kept, ok := l.bases[base]; ok && kept.stamp == stamp {
		return l.stable(kept.real)
	}
	real, err := filepath.EvalSymlinks(base)
	if err != nil {
		return false
	}
	l.bases[base] = keptBase{real: real, stamp: stamp}
	l.dirty = true
	return false
}

// save writes the listings an index build used, when any changed, and
// lets go of them.
func (l *listings) save() {
	l.mu.Lock()
	defer l.mu.Unlock()
	defer l.forget()
	if !l.dirty {
		return
	}
	data := l.encode()
	if err := os.MkdirAll(filepath.Dir(l.path), 0o700); err != nil {
		debug.Log("icons", "icon listings not kept: the directory of %s: %v", l.path, err)
		return
	}
	if err := atomicfile.WriteFile(l.path, data, 0o600); err != nil {
		debug.Log("icons", "icon listings not kept: %v", err)
	}
}

type listedBase struct {
	dir    string
	stable bool
}

// listedFS answers ReadDir from its listings.
type listedFS struct {
	themeFS
	l     *listings
	bases []listedBase
}

func (o *listedFS) stableDir(dir string) bool {
	best, stable := -1, false
	for _, b := range o.bases {
		if (dir == b.dir || strings.HasPrefix(dir, b.dir+"/")) && len(b.dir) > best {
			best, stable = len(b.dir), b.stable
		}
	}
	return stable
}

func (o *listedFS) ReadDir(dir string) ([]dirEntry, error) {
	l := o.l
	l.mu.Lock()
	kept, ok := l.dirs[dir]
	if ok && o.stableDir(dir) {
		l.used[dir] = true
		l.mu.Unlock()
		return kept.listed(dir)
	}
	l.mu.Unlock()
	var st unix.Stat_t
	if err := unix.Stat(dir, &st); err != nil {
		if !errors.Is(err, unix.ENOENT) && !errors.Is(err, unix.ENOTDIR) {
			return o.themeFS.ReadDir(dir)
		}
		l.keep(dir, keptListing{stamp: dirStamp{missing: true}})
		return nil, &fs.PathError{Op: "open", Path: dir, Err: err}
	}
	stamp := stampOf(&st)
	if ok && kept.stamp == stamp {
		l.mu.Lock()
		l.used[dir] = true
		l.mu.Unlock()
		return kept.entries, nil
	}
	entries, err := o.themeFS.ReadDir(dir)
	if err != nil {
		return entries, err
	}
	l.keep(dir, keptListing{stamp: stamp, entries: entries})
	return entries, nil
}

func (k keptListing) listed(dir string) ([]dirEntry, error) {
	if k.stamp.missing {
		return nil, &fs.PathError{Op: "open", Path: dir, Err: fs.ErrNotExist}
	}
	return k.entries, nil
}

func (l *listings) keep(dir string, k keptListing) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if old, ok := l.dirs[dir]; !ok || old.stamp != k.stamp {
		l.dirty = true
	}
	l.dirs[dir] = k
	l.used[dir] = true
}

// encode writes the bases and the listings the last build used: the
// magic, the payload's length and CRC-32, then the payload.
func (l *listings) encode() []byte {
	var p []byte
	p = binary.LittleEndian.AppendUint32(p, uint32(len(l.bases))) //nolint:gosec // a handful of base directories
	for base, kept := range l.bases {
		p = appendString(p, base)
		p = appendString(p, kept.real)
		p = appendStamp(p, kept.stamp)
	}
	n := 0
	for dir := range l.used {
		if _, ok := l.dirs[dir]; ok {
			n++
		}
	}
	p = binary.LittleEndian.AppendUint32(p, uint32(n))
	for dir := range l.used {
		k, ok := l.dirs[dir]
		if !ok {
			continue
		}
		p = appendString(p, dir)
		missing := byte(0)
		if k.stamp.missing {
			missing = 1
		}
		p = append(p, missing)
		p = binary.LittleEndian.AppendUint64(p, k.stamp.dev)
		p = binary.LittleEndian.AppendUint64(p, k.stamp.ino)
		p = binary.LittleEndian.AppendUint64(p, uint64(k.stamp.sec))    //nolint:gosec // stored bit for bit
		p = binary.LittleEndian.AppendUint64(p, uint64(k.stamp.nsec))   //nolint:gosec // stored bit for bit
		p = binary.LittleEndian.AppendUint32(p, uint32(len(k.entries))) //nolint:gosec // entries of one directory
		for _, e := range k.entries {
			p = appendString(p, e.name)
			p = binary.LittleEndian.AppendUint32(p, uint32(e.typ))
		}
	}
	out := make([]byte, 0, len(listingsMagic)+12+len(p))
	out = append(out, listingsMagic...)
	out = binary.LittleEndian.AppendUint64(out, uint64(len(p)))
	out = binary.LittleEndian.AppendUint32(out, crc32.ChecksumIEEE(p))
	return append(out, p...)
}

func appendStamp(p []byte, s dirStamp) []byte {
	p = binary.LittleEndian.AppendUint64(p, s.dev)
	p = binary.LittleEndian.AppendUint64(p, s.ino)
	p = binary.LittleEndian.AppendUint64(p, uint64(s.sec))     //nolint:gosec // stored bit for bit
	return binary.LittleEndian.AppendUint64(p, uint64(s.nsec)) //nolint:gosec // stored bit for bit
}

func (r *reader) stamp() dirStamp {
	s := dirStamp{dev: r.u64(), ino: r.u64()}
	s.sec, s.nsec = int64(r.u64()), int64(r.u64()) //nolint:gosec // stored bit for bit
	return s
}

func appendString(p []byte, s string) []byte {
	p = binary.LittleEndian.AppendUint32(p, uint32(len(s))) //nolint:gosec // a path or a file name
	return append(p, s...)
}

// decode reads what encode wrote, the names parts of one string. It
// refuses a file of another format, a truncated or extended one and one
// whose payload fails its checksum.
func (l *listings) decode(data []byte) error {
	head, ok := bytes.CutPrefix(data, []byte(listingsMagic))
	if !ok {
		return errors.New("icons: not a listings file of this version")
	}
	if len(head) < 12 {
		return fmt.Errorf("icons: a listings file cut at %d bytes", len(data))
	}
	size, sum := binary.LittleEndian.Uint64(head), binary.LittleEndian.Uint32(head[8:])
	p := head[12:]
	if uint64(len(p)) != size {
		return fmt.Errorf("icons: a listings file holds %d payload bytes, its header says %d", len(p), size)
	}
	if crc32.ChecksumIEEE(p) != sum {
		return errors.New("icons: a listings file fails its checksum")
	}
	r := reader{p: p, text: string(p)}
	bases, dirs := map[string]keptBase{}, map[string]keptListing{}
	for range r.u32() {
		base := r.str()
		real := r.str()
		bases[base] = keptBase{real: real, stamp: r.stamp()}
	}
	for range r.u32() {
		dir := r.str()
		missing := r.byte() == 1
		k := keptListing{stamp: r.stamp()}
		k.stamp.missing = missing
		n := r.u32()
		if r.err == nil && uint64(n) > uint64(len(r.p)) {
			r.err = fmt.Errorf("icons: a listing of %d entries in %d bytes", n, len(r.p))
		}
		if r.err != nil {
			break
		}
		k.entries = make([]dirEntry, 0, n)
		for range n {
			name := r.str()
			k.entries = append(k.entries, dirEntry{name: name, typ: fs.FileMode(r.u32())})
		}
		dirs[dir] = k
	}
	if r.err == nil && len(r.p) != 0 {
		r.err = fmt.Errorf("icons: %d bytes after the listings", len(r.p))
	}
	if r.err != nil {
		return r.err
	}
	l.bases, l.dirs = bases, dirs
	return nil
}

// reader reads p from its start; text is what is left of it as a string.
type reader struct {
	p    []byte
	text string
	err  error
}

func (r *reader) take(n int) []byte {
	if r.err != nil {
		return nil
	}
	if n < 0 || n > len(r.p) {
		r.err = fmt.Errorf("icons: a listings record of %d bytes in %d", n, len(r.p))
		return nil
	}
	b := r.p[:n]
	r.p, r.text = r.p[n:], r.text[n:]
	return b
}

func (r *reader) byte() byte {
	if b := r.take(1); b != nil {
		return b[0]
	}
	return 0
}

func (r *reader) u32() uint32 {
	if b := r.take(4); b != nil {
		return binary.LittleEndian.Uint32(b)
	}
	return 0
}

func (r *reader) u64() uint64 {
	if b := r.take(8); b != nil {
		return binary.LittleEndian.Uint64(b)
	}
	return 0
}

func (r *reader) str() string {
	n := int(r.u32())
	text := r.text
	return text[:len(r.take(n))]
}
