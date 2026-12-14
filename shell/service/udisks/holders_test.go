package udisks_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/lys/shell/service/udisks"
	"github.com/stubbedev/lys/shell/service/udisks/udiskstest"
)

// process writes a process into the table at proc: its command, and its
// links (cwd, exe, fd/3 and the like) to their targets.
func process(t *testing.T, proc, pid, comm string, links map[string]string) {
	t.Helper()
	dir := filepath.Join(proc, pid)
	if err := os.MkdirAll(filepath.Join(dir, "fd"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "comm"), []byte(comm+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, target := range links {
		if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestHoldersNameWhatKeepsAMountBusy(t *testing.T) {
	proc := t.TempDir()
	const mnt = "/run/media/me/STICK"
	process(t, proc, "10", "bash", map[string]string{"cwd": mnt + "/photos", "root": "/"})
	process(t, proc, "11", "vlc", map[string]string{"cwd": "/home/me", "fd/3": "/dev/null", "fd/7": mnt + "/film.mkv"})
	process(t, proc, "12", "bash", map[string]string{"cwd": mnt})
	process(t, proc, "13", "firefox", map[string]string{"cwd": "/home/me", "fd/4": "/run/media/me/STICK2/x"})
	process(t, proc, "self", "ignored", map[string]string{"cwd": mnt})
	if err := os.WriteFile(filepath.Join(proc, "uptime"), []byte("1 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := udisks.Holders(proc, mnt)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"bash", "vlc"}; !slices.Equal(got, want) {
		t.Errorf("holders %q, want %q: each process with a file under the mount, once by name", got, want)
	}
	got, err = udisks.Holders(proc, "/run/media/me/OTHER")
	if err != nil || len(got) != 0 {
		t.Errorf("holders of an idle mount = %q %v, want none", got, err)
	}
}

func TestHoldersOfAnUnreadableTableIsAnError(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "proc")
	if _, err := udisks.Holders(missing, "/mnt"); err == nil {
		t.Error("an unreadable process table named no holders and no error")
	}
}

// Unmount unmounts a mounted filesystem, and a busy one is ErrBusy and
// stays mounted.
func TestUnmount(t *testing.T) {
	u, c := fixture(t)
	ctx := context.Background()
	if _, err := c.Mount(ctx, stickPart); err != nil {
		t.Fatal(err)
	}
	u.Busy.Store(true)
	if err := c.Unmount(ctx, stickPart); !errors.Is(err, udisks.ErrBusy) {
		t.Errorf("a busy unmount = %v, want ErrBusy", err)
	}
	if s, _ := find(volumes(t, c), stickPart); !s.Mounted() {
		t.Error("a busy filesystem was unmounted")
	}
	u.Busy.Store(false)
	u.Calls.Store(nil)
	if err := c.Unmount(ctx, stickPart); err != nil {
		t.Fatal(err)
	}
	if s, _ := find(volumes(t, c), stickPart); s.Mounted() {
		t.Error("the filesystem is still mounted")
	}
	if got, want := u.Calls.Load(), []string{udiskstest.CallUnmount + " " + string(stickPart)}; !slices.Equal(got, want) {
		t.Errorf("unmount called %v, want %v: the drive stays powered", got, want)
	}
}
