// Package vtconsoletest is a kernel's console drivers as files, for the tests
// of what binds and unbinds them.
package vtconsoletest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/kernfs"
	"github.com/stubbedev/lys/lib/vtconsole"
)

// The names the kernel gives its drivers.
const (
	Dummy       = "(S) dummy device"
	Framebuffer = "(M) frame buffer device"
)

const framebufferEntry = "vtcon1"

// Kernel is a kernel's console classes in a directory of the test's.
type Kernel struct {
	vtconsole.Class
}

// New is a kernel with the given entries beside its framebuffers and no
// console driver.
func New(t testing.TB, framebuffers ...string) Kernel {
	t.Helper()
	root := t.TempDir()
	k := Kernel{vtconsole.Class{Consoles: filepath.Join(root, kernfs.VTConsole), Framebuffers: filepath.Join(root, kernfs.Graphics)}}
	for _, name := range framebuffers {
		if err := os.MkdirAll(filepath.Join(k.Framebuffers, name), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	return k
}

// Deferred is a kernel with a framebuffer whose console has not taken over
// the VTs yet.
func Deferred(t testing.TB) Kernel {
	t.Helper()
	k := New(t, "fb0", "fbcon")
	k.Add(t, "vtcon0", Dummy, true)
	return k
}

// TakeOver has the framebuffer console take over the VTs, from whichever
// goroutine asks for it.
func (k Kernel) TakeOver() error { return k.list(framebufferEntry, Framebuffer, true) }

// FramebufferBound reports whether the console TakeOver added is bound.
func (k Kernel) FramebufferBound(t testing.TB) bool {
	t.Helper()
	return k.Bound(t, framebufferEntry)
}

// Add lists the driver name as entry.
func (k Kernel) Add(t testing.TB, entry, name string, bound bool) {
	t.Helper()
	if err := k.list(entry, name, bound); err != nil {
		t.Fatal(err)
	}
}

// list has the entry appear whole, as the kernel's do.
func (k Kernel) list(entry, name string, bound bool) error {
	if err := os.MkdirAll(k.Consoles, 0o750); err != nil {
		return err
	}
	made, err := os.MkdirTemp(filepath.Dir(k.Consoles), entry)
	if err != nil {
		return err
	}
	bind := "0"
	if bound {
		bind = "1"
	}
	for file, content := range map[string]string{"name": name, "bind": bind} {
		if err := os.WriteFile(filepath.Join(made, file), []byte(content+"\n"), 0o600); err != nil {
			return err
		}
	}
	return os.Rename(made, filepath.Join(k.Consoles, entry))
}

// Bound reports whether entry is bound to the VTs.
func (k Kernel) Bound(t testing.TB, entry string) bool {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(k.Consoles, entry, "bind")) //nolint:gosec // the test's own directory
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(b)) == "1"
}
