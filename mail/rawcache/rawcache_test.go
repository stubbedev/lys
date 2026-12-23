package rawcache

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/mail/store"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time {
	c.t = c.t.Add(time.Second)
	return c.t
}

var inbox = Folder{Account: "work", Name: "INBOX"}

func open(t *testing.T, dir string, limit int64, clk *clock) *Cache {
	t.Helper()
	c, err := Open(dir, limit, clk.now)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func put(t *testing.T, c *Cache, k Key, raw []byte) {
	t.Helper()
	if err := c.Put(k, raw); err != nil {
		t.Fatal(err)
	}
}

func get(t *testing.T, c *Cache, k Key) ([]byte, bool) {
	t.Helper()
	raw, ok, err := c.Get(k)
	if err != nil {
		t.Fatal(err)
	}
	return raw, ok
}

func onDisk(t *testing.T, dir string) (files int, size int64) {
	t.Helper()
	err := filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		files++
		size += info.Size()
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files, size
}

func key(uid store.UID) Key { return Key{Folder: inbox, Validity: 7, UID: uid} }

func TestAMessageIsServedBackAcrossAReopen(t *testing.T) {
	dir, clk := t.TempDir(), &clock{}
	c := open(t, dir, 1<<20, clk)
	put(t, c, key(1), []byte("one"))
	put(t, c, Key{Folder: Folder{Account: "work", Name: "a/b ü"}, Validity: 1, UID: 1}, []byte("odd name"))
	if raw, ok := get(t, c, key(1)); !ok || string(raw) != "one" {
		t.Fatalf("cached %q %v", raw, ok)
	}
	if _, ok := get(t, c, key(2)); ok {
		t.Fatal("an uncached message was served")
	}
	if _, ok := get(t, c, Key{Folder: inbox, Validity: 8, UID: 1}); ok {
		t.Fatal("a message was served under another UIDVALIDITY")
	}
	again := open(t, dir, 1<<20, clk)
	if raw, ok := get(t, again, key(1)); !ok || string(raw) != "one" {
		t.Fatalf("after a reopen %q %v", raw, ok)
	}
	if raw, ok := get(t, again, Key{Folder: Folder{Account: "work", Name: "a/b ü"}, Validity: 1, UID: 1}); !ok || string(raw) != "odd name" {
		t.Fatalf("a folder name with a slash after a reopen %q %v", raw, ok)
	}
}

func TestTheCacheStaysUnderItsLimitDroppingTheLeastRecentlyUsed(t *testing.T) {
	dir, clk := t.TempDir(), &clock{}
	c := open(t, dir, 100, clk)
	block := bytes.Repeat([]byte("x"), 40)
	put(t, c, key(1), block)
	put(t, c, key(2), block)
	get(t, c, key(1))
	put(t, c, key(3), block)
	if _, ok := get(t, c, key(2)); ok {
		t.Fatal("the least recently used message survived")
	}
	for _, u := range []store.UID{1, 3} {
		if _, ok := get(t, c, key(u)); !ok {
			t.Fatalf("message %d was evicted", u)
		}
	}
	if _, size := onDisk(t, dir); size > 100 {
		t.Fatalf("%d bytes on disk past the limit of 100", size)
	}
	put(t, c, key(4), bytes.Repeat([]byte("y"), 101))
	if _, ok := get(t, c, key(4)); ok {
		t.Fatal("a message larger than the whole cache was kept")
	}
	smaller := open(t, dir, 50, clk)
	if _, size := onDisk(t, dir); size > 50 {
		t.Fatalf("%d bytes on disk after reopening with a limit of 50", size)
	}
	if _, ok := get(t, smaller, key(3)); !ok {
		t.Fatal("reopening smaller evicted the most recently used message")
	}
}

func TestExpungedMessagesAreGone(t *testing.T) {
	dir, clk := t.TempDir(), &clock{}
	c := open(t, dir, 1<<20, clk)
	put(t, c, key(1), []byte("one"))
	put(t, c, key(2), []byte("two"))
	if err := c.Remove(inbox, []store.UID{1, 9}); err != nil {
		t.Fatal(err)
	}
	if _, ok := get(t, c, key(1)); ok {
		t.Fatal("the expunged message is still served")
	}
	if _, ok := get(t, c, key(2)); !ok {
		t.Fatal("a message still on the server was dropped")
	}
	if files, _ := onDisk(t, dir); files != 1 {
		t.Fatalf("%d files on disk, want the one message left", files)
	}
}

func TestANewUIDValidityEmptiesItsFolderOnly(t *testing.T) {
	dir, clk := t.TempDir(), &clock{}
	c := open(t, dir, 1<<20, clk)
	other := Key{Folder: Folder{Account: "work", Name: "Archive"}, Validity: 7, UID: 1}
	put(t, c, key(1), []byte("old"))
	put(t, c, other, []byte("archived"))
	put(t, c, Key{Folder: inbox, Validity: 8, UID: 2}, []byte("new"))
	if _, ok := get(t, c, key(1)); ok {
		t.Fatal("a message of the old UIDVALIDITY survived")
	}
	if _, ok := get(t, c, other); !ok {
		t.Fatal("another folder was emptied")
	}
	if err := c.DropFolder(inbox); err != nil {
		t.Fatal(err)
	}
	if err := c.DropAccount("work"); err != nil {
		t.Fatal(err)
	}
	if files, _ := onDisk(t, dir); files != 0 {
		t.Fatalf("%d files left after dropping the account", files)
	}
	if _, ok := get(t, c, other); ok {
		t.Fatal("a message of a dropped account is served")
	}
}

func TestOpenRefusesARelativeDirOrNoRoom(t *testing.T) {
	for _, c := range []struct {
		dir   string
		limit int64
	}{{"cache", 1}, {t.TempDir(), 0}} {
		if _, err := Open(c.dir, c.limit, time.Now); err == nil {
			t.Errorf("%q with %d bytes was accepted", c.dir, c.limit)
		}
	}
}

func TestReadingAMessageAllocatesItAndLittleMore(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	c := open(t, t.TempDir(), DefaultLimit, &clock{})
	const goPage = 8 << 10
	for _, size := range []int{1 << 10, 64 << 10, 10 << 20} {
		k := key(store.UID(size))
		put(t, c, k, make([]byte, size))
		read := func() { get(t, c, k) }
		if got := testbuild.AllocatedAfter(read, read); got.Bytes > uint64(size+goPage) {
			t.Errorf("reading %d bytes allocated %d in %d allocations", size, got.Bytes, got.Mallocs)
		}
	}
}

func fileOf(t *testing.T, dir string) string {
	t.Helper()
	var path string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			path = p
		}
		return err
	})
	if err != nil || path == "" {
		t.Fatalf("no message on disk: %v", err)
	}
	return path
}

func TestAFileThatIsNotTheMessageItWasPutAsIsGoneAfterAReopen(t *testing.T) {
	const whole = "whole message"
	for name, spoil := range map[string]func(path string) error{
		"cut to nothing":           func(path string) error { return os.Truncate(path, 0) },
		"cut":                      func(path string) error { return os.Truncate(path, 3) },
		"grown":                    func(path string) error { return os.Truncate(path, 2*int64(len(whole))) },
		"of a name without a size": func(path string) error { return os.Rename(path, filepath.Join(filepath.Dir(path), "1")) },
	} {
		t.Run(name, func(t *testing.T) {
			dir, clk := t.TempDir(), &clock{}
			put(t, open(t, dir, 1<<20, clk), key(1), []byte(whole))
			if err := spoil(fileOf(t, dir)); err != nil {
				t.Fatal(err)
			}
			again := open(t, dir, 1<<20, clk)
			if raw, ok := get(t, again, key(1)); ok || again.Has(key(1)) {
				t.Fatalf("served as %q", raw)
			}
			if files, _ := onDisk(t, dir); files != 0 {
				t.Fatalf("%d files left on disk", files)
			}
			put(t, again, key(1), []byte(whole))
			if raw, ok := get(t, open(t, dir, 1<<20, clk), key(1)); !ok || string(raw) != whole {
				t.Fatalf("after it was fetched again: %q %v", raw, ok)
			}
		})
	}
}

func TestAMessagePutAgainWithAnotherSizeLeavesOneFile(t *testing.T) {
	dir, clk := t.TempDir(), &clock{}
	c := open(t, dir, 1<<20, clk)
	put(t, c, key(1), []byte("one"))
	put(t, c, key(1), []byte("another"))
	if files, size := onDisk(t, dir); files != 1 || size != int64(len("another")) {
		t.Fatalf("%d files of %d bytes on disk", files, size)
	}
	if raw, ok := get(t, open(t, dir, 1<<20, clk), key(1)); !ok || string(raw) != "another" {
		t.Fatalf("after a reopen: %q %v", raw, ok)
	}
}

func TestAMessageShorterThanItWasPutIsMissingNotServedShort(t *testing.T) {
	const whole = "whole message"
	c := open(t, t.TempDir(), 1<<20, &clock{})
	for uid, left := range map[store.UID]int64{1: 0, 2: 3} {
		put(t, c, key(uid), []byte(whole))
		if err := os.Truncate(c.path(key(uid), int64(len(whole))), left); err != nil {
			t.Fatal(err)
		}
		if raw, ok := get(t, c, key(uid)); ok || c.Has(key(uid)) {
			t.Errorf("a file cut to %d bytes was served as %q", left, raw)
		}
		put(t, c, key(uid), []byte("fetched again"))
		if raw, ok := get(t, c, key(uid)); !ok || string(raw) != "fetched again" {
			t.Errorf("after it was fetched again: %q %v", raw, ok)
		}
	}
	put(t, c, key(3), nil)
	if raw, ok := get(t, c, key(3)); !ok || len(raw) != 0 {
		t.Errorf("an empty message: %q %v", raw, ok)
	}
}
