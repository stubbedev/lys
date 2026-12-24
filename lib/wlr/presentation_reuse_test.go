package wlr_test

import (
	"encoding/binary"
	"io"
	"net"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/third_party/wayland/wl"
	"github.com/stubbedev/lys/lib/third_party/wayland/wlclient"
	"github.com/stubbedev/lys/lib/wlr"
	"github.com/stubbedev/lys/lib/wltest"
)

type answered struct {
	fb    *wlr.WpPresentationFeedback
	shown int
}

func (a *answered) HandleWpPresentationFeedbackPresented(wlr.WpPresentationFeedbackPresentedEvent) {
	a.fb.Unregister()
	a.shown++
}

type presentationPeer struct {
	conn *net.UnixConn
	msg  []byte
	out  [36 + 12]byte
}

func (p *presentationPeer) feedbackID(t *testing.T, presentation wl.ProxyId) uint32 {
	t.Helper()
	const feedbackOpcode, feedbackSize = 1, 16
	for {
		if _, err := io.ReadFull(p.conn, p.msg[:8]); err != nil {
			t.Fatal(err)
		}
		word := binary.NativeEndian.Uint32(p.msg[4:])
		size := int(word >> 16)
		if _, err := io.ReadFull(p.conn, p.msg[8:size]); err != nil {
			t.Fatal(err)
		}
		if binary.NativeEndian.Uint32(p.msg) == uint32(presentation) && word&0xffff == feedbackOpcode && size == feedbackSize {
			return binary.NativeEndian.Uint32(p.msg[12:])
		}
	}
}

func (p *presentationPeer) present(t *testing.T, id uint32) {
	t.Helper()
	const presentedEvent, presentedSize, displayID, deleteIDEvent, deleteIDSize = 1, 36, 1, 1, 12
	out := p.out[:]
	clear(out)
	binary.NativeEndian.PutUint32(out[0:], id)
	binary.NativeEndian.PutUint32(out[4:], presentedSize<<16|presentedEvent)
	binary.NativeEndian.PutUint32(out[presentedSize:], displayID)
	binary.NativeEndian.PutUint32(out[presentedSize+4:], deleteIDSize<<16|deleteIDEvent)
	binary.NativeEndian.PutUint32(out[presentedSize+8:], id)
	if _, err := p.conn.Write(out); err != nil {
		t.Fatal(err)
	}
}

func TestAllocBudgetPresentationFeedback(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	ln, _ := wltest.LoopbackDisplay(t, "wayland-presentation-test")
	t.Cleanup(func() { ln.Close() })
	disp, err := wl.Connect("")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = disp.Context().Close() })
	conn, err := ln.AcceptUnix()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	ctx := disp.Context()
	reg, err := disp.GetRegistry()
	if err != nil {
		t.Fatal(err)
	}
	comp := wl.NewCompositor(ctx)
	if err := reg.Bind(1, wlclient.CompositorInterface, 4, comp); err != nil {
		t.Fatal(err)
	}
	pres := wlr.NewWpPresentation(ctx)
	if err := reg.Bind(2, "wp_presentation", 1, pres); err != nil {
		t.Fatal(err)
	}
	surf, err := comp.CreateSurface()
	if err != nil {
		t.Fatal(err)
	}
	peer := &presentationPeer{conn: conn, msg: make([]byte, 1<<16)}
	var a answered
	cycle := func() {
		fb, err := pres.Feedback(surf)
		if err != nil {
			t.Fatal(err)
		}
		a.fb = fb
		fb.AddPresentedHandler(&a)
		if _, err := ctx.Flush(); err != nil {
			t.Fatal(err)
		}
		peer.present(t, peer.feedbackID(t, pres.Id()))
		for range 2 {
			if err := ctx.Run(); err != nil {
				t.Fatal(err)
			}
		}
	}
	for range 4 {
		cycle()
	}
	const runs = 100
	if allocs := testing.AllocsPerRun(runs, cycle); allocs != 0 {
		t.Errorf("a feedback's create, presented and delete_id allocate %v", allocs)
	}
	if a.shown != 4+runs+1 {
		t.Errorf("%d presented events reached the handler, want %d", a.shown, 4+runs+1)
	}
}
