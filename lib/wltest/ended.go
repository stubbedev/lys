package wltest

import (
	"net"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/lib/third_party/wayland/wl"
)

// EndedDisplay is a display whose connection a failed request ended: Err is
// set on its context, and nothing asked of it goes out.
func EndedDisplay(t *testing.T) *wl.Display {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ended")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	d, err := wl.Connect(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Context().Close() })
	unencodable := 3.5
	d.Context().SendRequest(d, 0, unencodable)
	return d
}
