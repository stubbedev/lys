package files

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/vfs"
	"github.com/stubbedev/lys/desktop/vfs/vfstest"
	"github.com/stubbedev/lys/files/internal/locale"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

func TestOpenShowsTheTrashFromItsURI(t *testing.T) {
	hs := newHarness(t)
	hs.do(func() { hs.f.Open([]string{"trash:///"}) })
	if got := hs.tabs(); !slices.Equal(got, []string{"trash:"}) {
		t.Fatalf("tabs on %v, want the trash", got)
	}
}

func TestOpenMountsAnMTPLocationAndShowsItsFiles(t *testing.T) {
	mem := vfstest.NewMemFS()
	mem.WriteFile("/Internal shared storage/DCIM/IMG_0001.JPG", []byte("jpeg"))
	var opened []string
	hs := newHarnessConfig(t, func(c *Config) {
		c.OpenMTP = func(_ context.Context, server vfs.Server) (vfs.Conn, error) {
			opened = append(opened, server.String())
			return mem, nil
		}
	})
	hs.do(func() { hs.f.Open([]string{"mtp://1-3/"}) })
	if got := hs.tabs(); !slices.Equal(got, []string{"mtp://1-3/"}) {
		t.Fatalf("tabs on %v, want the phone's root", got)
	}
	if !slices.Equal(opened, []string{"mtp://1-3"}) {
		t.Errorf("opened %v", opened)
	}
	var names []string
	hs.run(func() {
		for _, e := range hs.f.active().b.Entries() {
			names = append(names, e.Name())
		}
	})
	if !slices.Equal(names, []string{"Internal shared storage"}) {
		t.Errorf("the phone lists %v", names)
	}
	hs.do(func() { hs.f.Open([]string{"mtp://1-3/Internal shared storage/DCIM/IMG_0001.JPG"}) })
	if got := hs.tabs(); !slices.Equal(got, []string{"mtp://1-3/", "mtp://1-3/Internal shared storage/DCIM"}) {
		t.Fatalf("tabs on %v", got)
	}
	if got := hs.selected(); !slices.Equal(got, []string{"IMG_0001.JPG"}) {
		t.Errorf("selected %v, want the file in its folder", got)
	}
	if len(opened) != 1 {
		t.Errorf("the second path mounted the phone again: %v", opened)
	}
}

func TestOpenALockedOrMissingMTPLocationSaysSo(t *testing.T) {
	for name, openErr := range map[string]error{
		"locked":  vfs.ErrLocked,
		"missing": errors.New("mtp: gone"),
	} {
		hs := newHarnessConfig(t, func(c *Config) {
			c.OpenMTP = func(context.Context, vfs.Server) (vfs.Conn, error) { return nil, openErr }
		})
		hs.do(func() { hs.f.Open([]string{"mtp://1-3/"}) })
		if got := hs.tabs(); slices.Contains(got, "mtp://1-3/") {
			t.Errorf("%s: opened %v", name, got)
		}
		want := locale.T().Get("files-missing", i18n.Str("path", "mtp://1-3/"))
		if !slices.Contains(hs.toasts, want) {
			t.Errorf("%s: toasted %v, want %q", name, hs.toasts, want)
		}
	}
}

func TestFileManager1OpensTheTrashAndAnMTPLocation(t *testing.T) {
	mem := vfstest.NewMemFS()
	mem.WriteFile("/Internal shared storage/a.txt", []byte("a"))
	hs := newHarnessConfig(t, func(c *Config) {
		c.OpenMTP = func(context.Context, vfs.Server) (vfs.Conn, error) { return mem, nil }
	})
	obj := hs.serve(t)
	if err := obj.Call("org.freedesktop.FileManager1.ShowFolders", 0, []string{"trash:///"}, "").Err; err != nil {
		t.Fatal(err)
	}
	hs.settle()
	if got := hs.tabs(); !slices.Equal(got, []string{"trash:"}) {
		t.Errorf("ShowFolders trash:/// left tabs on %v", got)
	}
	if err := obj.Call("org.freedesktop.FileManager1.ShowFolders", 0, []string{"mtp://1-3/"}, "").Err; err != nil {
		t.Fatal(err)
	}
	hs.settle()
	if got := hs.tabs(); !slices.Equal(got, []string{"trash:", "mtp://1-3/"}) {
		t.Errorf("ShowFolders mtp:// left tabs on %v", got)
	}
	var bad dbus.Error
	err := obj.Call("org.freedesktop.FileManager1.ShowFolders", 0, []string{"sftp://host/"}, "").Err
	if !errors.As(err, &bad) || bad.Name == "" {
		t.Errorf("ShowFolders sftp:// = %v, want refused", err)
	}
}
