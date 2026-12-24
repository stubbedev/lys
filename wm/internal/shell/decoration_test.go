package shell

import (
	"slices"
	"testing"

	ckd "github.com/stubbedev/lys/wm/internal/protocol/client/kdeserverdecoration"
	cxd "github.com/stubbedev/lys/wm/internal/protocol/client/xdgdecoration"
	sxd "github.com/stubbedev/lys/wm/internal/protocol/server/xdgdecoration"
)

type decorationEvents struct {
	modes []cxd.ZxdgToplevelDecorationV1Mode
}

func (d *decorationEvents) Configure(_ *cxd.ZxdgToplevelDecorationV1, mode cxd.ZxdgToplevelDecorationV1Mode) error {
	d.modes = append(d.modes, mode)
	return nil
}

func TestXdgDecorationsAnswerTheModeAsked(t *testing.T) {
	e := setup(t)
	c := e.connect(6)
	w := c.window()
	ev := &decorationEvents{}
	deco, err := c.deco.GetToplevelDecoration(ev, w.top)
	must(t, err, deco.SetMode(cxd.ZxdgToplevelDecorationV1ModeClientSide), w.surf.Commit())
	c.roundtrip()
	server, client := cxd.ZxdgToplevelDecorationV1ModeServerSide, cxd.ZxdgToplevelDecorationV1ModeClientSide
	if !slices.Equal(ev.modes, []cxd.ZxdgToplevelDecorationV1Mode{server, client}) || len(w.xsE.serials) != 1 {
		t.Fatalf("modes %v, xdg_surface configures %v: server-side until asked, client-side once asked, one configure after the initial commit", ev.modes, w.xsE.serials)
	}
	decorated := func() (on bool, mode DecorationMode) {
		e.on(func() { on, mode = e.rec.toplevels[0].ServerDecorated(), e.rec.toplevels[0].RequestedDecoration() })
		return on, mode
	}
	if on, mode := decorated(); on || mode != DecorationClientSide {
		t.Fatalf("a toplevel asking for client-side decorations: server-decorated %v, requested %v", on, mode)
	}
	must(t, w.xs.AckConfigure(w.lastSerial()), w.surf.Attach(c.buffer(10, 10), 0, 0), w.surf.Commit(), deco.UnsetMode())
	c.roundtrip()
	if len(ev.modes) != 3 || ev.modes[2] != server || len(w.xsE.serials) != 2 {
		t.Fatalf("modes %v, configures %v: unsetting the mode on a mapped window leaves it to lys-wm, server-side, and configures again", ev.modes, w.xsE.serials)
	}
	if on, mode := decorated(); !on || mode != DecorationUnstated {
		t.Fatalf("a toplevel that unset its mode: server-decorated %v, requested %v", on, mode)
	}
	must(t, deco.SetMode(server))
	c.roundtrip()
	if on, mode := decorated(); !on || mode != DecorationServerSide || ev.modes[len(ev.modes)-1] != server {
		t.Fatalf("a toplevel asking for server-side decorations: server-decorated %v, requested %v, modes %v", on, mode, ev.modes)
	}
}

func TestDecorationProtocolErrors(t *testing.T) {
	cases := []struct {
		name string
		do   func(c *client)
		code uint32
	}{
		{"second decoration", func(c *client) {
			w := c.window()
			_, err := c.deco.GetToplevelDecoration(&decorationEvents{}, w.top)
			must(c.t, err)
			_, err = c.deco.GetToplevelDecoration(&decorationEvents{}, w.top)
			must(c.t, err)
		}, uint32(sxd.ZxdgToplevelDecorationV1ErrorAlreadyConstructed)},
		{"after a buffer", func(c *client) {
			w := c.window()
			must(c.t, w.surf.Commit())
			c.roundtrip()
			must(c.t, w.xs.AckConfigure(w.lastSerial()), w.surf.Attach(c.buffer(4, 4), 0, 0), w.surf.Commit())
			_, err := c.deco.GetToplevelDecoration(&decorationEvents{}, w.top)
			must(c.t, err)
		}, uint32(sxd.ZxdgToplevelDecorationV1ErrorUnconfiguredBuffer)},
		{"invalid mode", func(c *client) {
			deco, err := c.deco.GetToplevelDecoration(&decorationEvents{}, c.window().top)
			must(c.t, err, deco.SetMode(3))
		}, uint32(sxd.ZxdgToplevelDecorationV1ErrorInvalidMode)},
		{"toplevel destroyed first", func(c *client) {
			w := c.window()
			_, err := c.deco.GetToplevelDecoration(&decorationEvents{}, w.top)
			must(c.t, err, w.top.Destroy())
		}, uint32(sxd.ZxdgToplevelDecorationV1ErrorOrphaned)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := setup(t).connect(6)
			tc.do(c)
			c.protocolError(tc.code)
		})
	}
}

type kdeManagerEvents struct{ defaults []uint32 }

func (k *kdeManagerEvents) DefaultMode(_ *ckd.OrgKdeKwinServerDecorationManager, mode uint32) error {
	k.defaults = append(k.defaults, mode)
	return nil
}

type kdeInsisting struct {
	wants uint32
	modes []uint32
	deco  *ckd.OrgKdeKwinServerDecoration
}

func (k *kdeInsisting) Mode(_ *ckd.OrgKdeKwinServerDecoration, mode uint32) error {
	k.modes = append(k.modes, mode)
	if mode == k.wants || k.deco == nil {
		return nil
	}
	return k.deco.RequestMode(k.wants)
}

func kdeManager(t *testing.T, c *client) (*ckd.OrgKdeKwinServerDecorationManager, *kdeManagerEvents) {
	t.Helper()
	globals := registry{}
	reg, err := c.d.WlDisplay().GetRegistry(globals)
	must(t, err)
	c.roundtrip()
	mev := &kdeManagerEvents{}
	m, err := ckd.NewOrgKdeKwinServerDecorationManager(c.d, 1, mev)
	must(t, err, reg.Bind(globals[ckd.OrgKdeKwinServerDecorationManagerInterface.Name], m))
	c.roundtrip()
	return m, mev
}

func TestKDEDecorationsAcknowledgeTheModeAsked(t *testing.T) {
	server := uint32(ckd.OrgKdeKwinServerDecorationModeServer)
	for name, c := range map[string]struct {
		wants     uint32
		modes     []uint32
		decorated bool
		requested DecorationMode
	}{
		"client-side": {uint32(ckd.OrgKdeKwinServerDecorationModeClient), []uint32{server, uint32(ckd.OrgKdeKwinServerDecorationModeClient)}, false, DecorationClientSide},
		"none":        {uint32(ckd.OrgKdeKwinServerDecorationModeNone), []uint32{server, uint32(ckd.OrgKdeKwinServerDecorationModeNone)}, false, DecorationNone},
		"server-side": {server, []uint32{server}, true, DecorationUnstated},
	} {
		t.Run(name, func(t *testing.T) {
			e := setup(t)
			cl := e.connect(6)
			m, mev := kdeManager(t, cl)
			if !slices.Equal(mev.defaults, []uint32{server}) {
				t.Fatalf("default modes %v, want server-side", mev.defaults)
			}
			w := cl.window()
			dev := &kdeInsisting{wants: c.wants}
			deco, err := m.Create(dev, w.surf)
			dev.deco = deco
			must(t, err, w.surf.Commit())
			for range 8 {
				cl.roundtrip()
			}
			if !slices.Equal(dev.modes, c.modes) {
				t.Fatalf("modes %v over eight roundtrips of a client that asks again until it is answered, want %v: one acknowledgement, no ping-pong", dev.modes, c.modes)
			}
			var decorated bool
			var requested DecorationMode
			e.on(func() {
				decorated, requested = e.rec.toplevels[0].ServerDecorated(), e.rec.toplevels[0].RequestedDecoration()
			})
			if decorated != c.decorated || requested != c.requested {
				t.Fatalf("server-decorated %v, requested %v; want %v, %v", decorated, requested, c.decorated, c.requested)
			}
		})
	}
}
