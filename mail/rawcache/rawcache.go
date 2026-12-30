package rawcache

import (
	"cmp"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/mail/store"
)

// DirName is the cache in the cache directory of the service.
const DirName = "messages"

const (
	DefaultLimit = 256 << 20
	tmpDir       = ".tmp"
	sizeMark     = "-"
)

type Folder struct {
	Account accountsapi.ID
	Name    string
}

type Key struct {
	Folder   Folder
	Validity uint32
	UID      store.UID
}

type item struct {
	key        Key
	size       int64
	prev, next *item
}

func (it *item) unlink() {
	it.prev.next = it.next
	it.next.prev = it.prev
	it.prev, it.next = nil, nil
}

type folder struct {
	validity uint32
	uids     map[store.UID]*item
}

type Cache struct {
	dir     string
	limit   int64
	now     func() time.Time
	mu      sync.Mutex
	used    int64
	lru     item
	folders map[Folder]*folder
}

type found struct {
	key  Key
	size int64
	at   time.Time
}

func Open(dir string, limit int64, now func() time.Time) (*Cache, error) {
	if !filepath.IsAbs(dir) || limit <= 0 {
		return nil, fmt.Errorf("a message cache at %q of %d bytes: want an absolute path and a positive limit", dir, limit)
	}
	if err := os.RemoveAll(filepath.Join(dir, tmpDir)); err != nil {
		return nil, fmt.Errorf("open the message cache %s: %w", dir, err)
	}
	if err := os.MkdirAll(filepath.Join(dir, tmpDir), 0o700); err != nil {
		return nil, fmt.Errorf("open the message cache %s: %w", dir, err)
	}
	c := &Cache{dir: dir, limit: limit, now: now, folders: map[Folder]*folder{}}
	c.lru.prev, c.lru.next = &c.lru, &c.lru
	entries, err := c.scan()
	if err != nil {
		return nil, err
	}
	slices.SortFunc(entries, func(a, b found) int {
		return cmp.Or(a.at.Compare(b.at), cmp.Compare(c.path(a.key, a.size), c.path(b.key, b.size)))
	})
	for _, e := range entries {
		if err := c.supersede(e.key, e.size); err != nil {
			return nil, err
		}
		c.index(e.key, e.size)
	}
	if err := c.evict(); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *Cache) scan() ([]found, error) {
	var out []found
	stale := map[string]bool{}
	validities := map[Folder]uint32{}
	err := filepath.WalkDir(c.dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(c.dir, path)
		if err != nil {
			return err
		}
		if rel == tmpDir {
			return fs.SkipDir
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		key, size, ok := parsePath(rel)
		if !ok || info.Size() != size {
			return os.Remove(path) //nolint:gosec // a stray or cut file of the cache's own 0700 directory
		}
		if v, seen := validities[key.Folder]; seen && v != key.Validity {
			stale[c.folderDir(key.Folder)] = true
		}
		validities[key.Folder] = key.Validity
		out = append(out, found{key: key, size: size, at: info.ModTime()})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read the message cache %s: %w", c.dir, err)
	}
	for dir := range stale {
		if err := os.RemoveAll(dir); err != nil {
			return nil, fmt.Errorf("drop %s, a folder cached under two UIDVALIDITYs: %w", dir, err)
		}
	}
	return slices.DeleteFunc(out, func(f found) bool { return stale[c.folderDir(f.key.Folder)] }), nil
}

func parsePath(rel string) (key Key, size int64, ok bool) {
	parts := strings.Split(filepath.ToSlash(rel), "/")
	if len(parts) != 4 {
		return Key{}, 0, false
	}
	id, err := accountsapi.ParseID(parts[0])
	if err != nil {
		return Key{}, 0, false
	}
	name, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return Key{}, 0, false
	}
	validity, err := strconv.ParseUint(parts[2], 10, 32)
	if err != nil {
		return Key{}, 0, false
	}
	message, length, sized := strings.Cut(parts[3], sizeMark)
	if !sized {
		return Key{}, 0, false
	}
	uid, err := strconv.ParseUint(message, 10, 32)
	if err != nil {
		return Key{}, 0, false
	}
	size, err = strconv.ParseInt(length, 10, 64)
	if err != nil {
		return Key{}, 0, false
	}
	return Key{Folder: Folder{Account: id, Name: string(name)}, Validity: uint32(validity), UID: store.UID(uid)}, size, true
}

func (c *Cache) accountDir(a accountsapi.ID) string { return filepath.Join(c.dir, string(a)) }

func (c *Cache) folderDir(f Folder) string {
	return filepath.Join(c.accountDir(f.Account), base64.RawURLEncoding.EncodeToString([]byte(f.Name)))
}

func (c *Cache) path(k Key, size int64) string {
	return filepath.Join(c.folderDir(k.Folder), strconv.FormatUint(uint64(k.Validity), 10), strconv.FormatUint(uint64(k.UID), 10)+sizeMark+strconv.FormatInt(size, 10))
}

func (c *Cache) index(k Key, size int64) {
	f := c.folders[k.Folder]
	if f == nil {
		f = &folder{validity: k.Validity, uids: map[store.UID]*item{}}
		c.folders[k.Folder] = f
	}
	if it, ok := f.uids[k.UID]; ok {
		c.used -= it.size
		it.unlink()
	}
	it := &item{key: k, size: size}
	c.pushFront(it)
	f.uids[k.UID] = it
	c.used += size
}

func (c *Cache) pushFront(it *item) {
	it.prev, it.next = &c.lru, c.lru.next
	it.next.prev = it
	c.lru.next = it
}

func (c *Cache) unindex(it *item) {
	it.unlink()
	c.used -= it.size
	f := c.folders[it.key.Folder]
	delete(f.uids, it.key.UID)
	if len(f.uids) == 0 {
		delete(c.folders, it.key.Folder)
	}
}

func (c *Cache) discard(it *item) error {
	path := c.path(it.key, it.size)
	c.unindex(it)
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("drop %s from the message cache: %w", path, err)
	}
	return nil
}

func (c *Cache) supersede(k Key, size int64) error {
	if it := c.lookup(k); it != nil && it.size != size {
		return c.discard(it)
	}
	return nil
}

func (c *Cache) evict() error {
	for c.used > c.limit {
		if err := c.discard(c.lru.prev); err != nil {
			return err
		}
	}
	return nil
}

func (c *Cache) lookup(k Key) *item {
	f := c.folders[k.Folder]
	if f == nil || f.validity != k.Validity {
		return nil
	}
	return f.uids[k.UID]
}

func (c *Cache) Get(k Key) ([]byte, bool, error) {
	file, size, err := c.open(k)
	if file == nil || err != nil {
		return nil, false, err
	}
	defer func() { _ = file.Close() }()
	raw := make([]byte, size)
	switch _, err := io.ReadFull(file, raw); {
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return nil, false, c.Remove(k.Folder, []store.UID{k.UID})
	case err != nil:
		return nil, false, fmt.Errorf("read %s from the message cache: %w", file.Name(), err)
	}
	return raw, true, nil
}

func (c *Cache) open(k Key) (*os.File, int64, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	it := c.lookup(k)
	if it == nil {
		return nil, 0, nil
	}
	path := c.path(k, it.size)
	file, err := os.Open(path) //nolint:gosec // a path the cache builds from a parsed Key under its own directory
	if errors.Is(err, fs.ErrNotExist) {
		c.unindex(it)
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, fmt.Errorf("read %s from the message cache: %w", path, err)
	}
	it.unlink()
	c.pushFront(it)
	now := c.now()
	if err := os.Chtimes(path, now, now); err != nil {
		_ = file.Close()
		return nil, 0, fmt.Errorf("mark %s used in the message cache: %w", path, err)
	}
	return file, it.size, nil
}

func (c *Cache) Has(k Key) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lookup(k) != nil
}

func (c *Cache) Put(k Key, raw []byte) error {
	size := int64(len(raw))
	if size > c.limit {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if f := c.folders[k.Folder]; f != nil && f.validity != k.Validity {
		if err := c.dropFolder(k.Folder); err != nil {
			return err
		}
	}
	if err := c.supersede(k, size); err != nil {
		return err
	}
	path := c.path(k, size)
	if err := write(filepath.Join(c.dir, tmpDir), path, raw); err != nil {
		return fmt.Errorf("cache message %s: %w", path, err)
	}
	c.index(k, size)
	return c.evict()
}

func write(tmpDir, path string, raw []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(tmpDir, "message-")
	if err != nil {
		return err
	}
	_, err = tmp.Write(raw)
	err = errors.Join(err, tmp.Close())
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		return errors.Join(err, os.Remove(tmp.Name()))
	}
	return nil
}

func (c *Cache) Remove(f Folder, uids []store.UID) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	cached := c.folders[f]
	if cached == nil {
		return nil
	}
	var errs []error
	for _, u := range uids {
		if it := cached.uids[u]; it != nil {
			errs = append(errs, c.discard(it))
		}
	}
	return errors.Join(errs...)
}

func (c *Cache) DropFolder(f Folder) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.dropFolder(f)
}

func (c *Cache) dropFolder(f Folder) error {
	if cached := c.folders[f]; cached != nil {
		for _, it := range cached.uids {
			c.unindex(it)
		}
	}
	if err := os.RemoveAll(c.folderDir(f)); err != nil {
		return fmt.Errorf("drop folder %q of account %s from the message cache: %w", f.Name, f.Account, err)
	}
	return nil
}

func (c *Cache) DropAccount(a accountsapi.ID) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	for f, cached := range c.folders {
		if f.Account != a {
			continue
		}
		for _, it := range cached.uids {
			c.unindex(it)
		}
	}
	if err := os.RemoveAll(c.accountDir(a)); err != nil {
		return fmt.Errorf("drop account %s from the message cache: %w", a, err)
	}
	return nil
}
