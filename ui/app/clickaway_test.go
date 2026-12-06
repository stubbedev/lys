package app

import (
	"encoding/binary"
	"io"
	"testing"

	"github.com/stubbedev/lys/lib/wlr"

	"github.com/stubbedev/lys/ui/internal/scale"
)

// wireRequest is one request the client sent: the object it was sent
// on and its opcode.
type wireRequest struct {
	id     uint32
	opcode uint16
}

// recordRequests reads the requests of a client's byte stream into got
// until it ends, then closes done.
func recordRequests(got *[]wireRequest, done chan<- struct{}) func(io.Reader) {
	return func(r io.Reader) {
		defer close(done)
		var head [8]byte
		for {
			if _, err := io.ReadFull(r, head[:]); err != nil {
				return
			}
			word := binary.NativeEndian.Uint32(head[4:])
			*got = append(*got, wireRequest{id: binary.NativeEndian.Uint32(head[:4]), opcode: uint16(word)})
			if _, err := io.CopyN(io.Discard, r, int64(word>>16)-8); err != nil {
				return
			}
		}
	}
}

// wpViewportSetDestination is wp_viewport.set_destination's opcode.
const wpViewportSetDestination = 2

// A catcher's every configure commits, but its viewport destination
// goes out only when the configured size changed.
func TestACatcherSendsItsViewportDestinationOncePerSize(t *testing.T) {
	var got []wireRequest
	done := make(chan struct{})
	display := socketDisplay(t, recordRequests(&got, done))
	surf, ls := socketSurface(t, display, 1, 1)
	reg, err := display.GetRegistry()
	if err != nil {
		t.Fatal(err)
	}
	viewporter := wlr.NewWpViewporter(display.Context())
	if err := reg.Bind(3, "wp_viewporter", 1, viewporter); err != nil {
		t.Fatal(err)
	}
	vp, err := viewporter.GetViewport(surf)
	if err != nil {
		t.Fatal(err)
	}
	sc, err := scale.Over(surf, vp)
	if err != nil {
		t.Fatal(err)
	}
	c := &layerCatcher{surf: surf, ls: ls, viewport: vp, sc: sc, attached: true}
	ls.OnConfigured(c.configured)
	for i, size := range [][2]uint32{{800, 600}, {800, 600}, {800, 600}, {1024, 600}} {
		ls.HandleZwlrLayerSurfaceV1Configure(wlr.ZwlrLayerSurfaceV1ConfigureEvent{Serial: uint32(i + 1), Width: size[0], Height: size[1]})
	}
	_ = display.Context().Close()
	<-done
	dests, commits := 0, 0
	for _, r := range got {
		switch {
		case r.id == uint32(vp.Id()) && r.opcode == wpViewportSetDestination:
			dests++
		case r.id == uint32(surf.Id()) && r.opcode == wlSurfaceCommit:
			commits++
		}
	}
	if dests != 2 || commits != 4 {
		t.Errorf("4 configures at 2 sizes sent %d viewport destinations and %d commits, want 2 and 4", dests, commits)
	}
}

// wlSurfaceCommit is wl_surface.commit's opcode.
const wlSurfaceCommit = 6
