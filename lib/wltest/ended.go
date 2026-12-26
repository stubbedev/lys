package wltest

import (
	"testing"

	"github.com/stubbedev/lys/lib/third_party/wayland/wl"
)

// EndedDisplay is a display whose connection a failed request ended: Err is
// set on its context, and nothing asked of it goes out.
func EndedDisplay(t *testing.T) *wl.Display {
	t.Helper()
	ln := LoopbackDisplay(t, "wayland-ended")
	t.Cleanup(func() { _ = ln.Close() })
	d, err := wl.Connect("")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Context().Close() })
	unencodable := 3.5
	d.Context().SendRequest(d, 0, unencodable)
	return d
}
