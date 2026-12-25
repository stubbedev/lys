package search

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/livedb"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// Hashing the launcher's own database while it is open is refused, and
// leaves SQLite the lock it holds on the shared memory: closing any
// descriptor of that file would drop it.
func TestTheOpenLauncherDatabaseIsNotHashed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "launcher.db")
	history, err := launcher.OpenHistoryAt(path, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = history.Close() })
	if err := history.Record("run", "htop", 25); err != nil {
		t.Fatal(err)
	}
	shm, err := os.OpenFile(path+"-shm", os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = shm.Close() })
	locked := func() bool {
		asked := unix.Flock_t{Type: unix.F_WRLCK}
		if err := unix.FcntlFlock(shm.Fd(), unix.F_OFD_GETLK, &asked); err != nil {
			t.Fatal(err)
		}
		return asked.Type != unix.F_UNLCK
	}
	if !locked() {
		t.Fatal("SQLite holds no lock on the shared memory of an open database")
	}
	for _, file := range []string{path, path + "-wal", path + "-shm"} {
		if _, err := hashFile(context.Background(), file, sha256.New()); !errors.Is(err, livedb.ErrLive) {
			t.Errorf("hashing %s: %v, want it refused", file, err)
		}
	}
	if !locked() {
		t.Error("hashing the files of an open database dropped SQLite's lock")
	}
	if err := history.Close(); err != nil {
		t.Fatal(err)
	}
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := sha256.Sum256(contents)
	if got, err := hashFile(context.Background(), path, sha256.New()); err != nil || got != hex.EncodeToString(want[:]) {
		t.Errorf("hash of the closed database %s, %v, want %x", got, err, want)
	}
}
