package shell

import (
	"fmt"
	"slices"

	skd "github.com/stubbedev/lys/wm/internal/protocol/server/kdeserverdecoration"
	sw "github.com/stubbedev/lys/wm/internal/protocol/server/wayland"
	sxd "github.com/stubbedev/lys/wm/internal/protocol/server/xdgdecoration"
	sxdg "github.com/stubbedev/lys/wm/internal/protocol/server/xdgshell"
	"github.com/stubbedev/lys/wm/internal/server"
	"github.com/stubbedev/lys/wm/internal/surface"
	"github.com/stubbedev/lys/wm/internal/wire"
)

const (
	decorationVersion    = 1
	kdeDecorationVersion = 1
)

type DecorationMode uint8

const (
	DecorationUnstated DecorationMode = iota
	DecorationNone
	DecorationClientSide
	DecorationServerSide
)

var xdgDecorationModes = map[sxd.ZxdgToplevelDecorationV1Mode]DecorationMode{
	sxd.ZxdgToplevelDecorationV1ModeClientSide: DecorationClientSide,
	sxd.ZxdgToplevelDecorationV1ModeServerSide: DecorationServerSide,
}

var kdeDecorationModes = map[skd.OrgKdeKwinServerDecorationMode]DecorationMode{
	skd.OrgKdeKwinServerDecorationModeNone:   DecorationNone,
	skd.OrgKdeKwinServerDecorationModeClient: DecorationClientSide,
	skd.OrgKdeKwinServerDecorationModeServer: DecorationServerSide,
}

func (m DecorationMode) serverSide() bool {
	return m != DecorationClientSide && m != DecorationNone
}

func (m DecorationMode) xdg() sxd.ZxdgToplevelDecorationV1Mode {
	if m.serverSide() {
		return sxd.ZxdgToplevelDecorationV1ModeServerSide
	}
	return sxd.ZxdgToplevelDecorationV1ModeClientSide
}

func (m DecorationMode) kde() skd.OrgKdeKwinServerDecorationMode {
	switch m {
	case DecorationNone:
		return skd.OrgKdeKwinServerDecorationModeNone
	case DecorationClientSide:
		return skd.OrgKdeKwinServerDecorationModeClient
	}
	return skd.OrgKdeKwinServerDecorationModeServer
}

func (sh *Shell) bindDecoration(c *server.Client, id wire.ObjectID, version uint32) error {
	_, err := sxd.NewZxdgDecorationManagerV1(c, id, version, decorationManager{})
	return err
}

type decorationManager struct{}

func (decorationManager) Destroy(*sxd.ZxdgDecorationManagerV1) error {
	return nil
}

func (decorationManager) GetToplevelDecoration(_ *sxd.ZxdgDecorationManagerV1, res *sxd.ZxdgToplevelDecorationV1, top *sxdg.XdgToplevel) (sxd.ZxdgToplevelDecorationV1Handler, error) {
	t, ok := top.Handler().(*Toplevel)
	if !ok {
		return nil, fmt.Errorf("shell: xdg_toplevel@%d has handler %T", top.Base().ID(), top.Handler())
	}
	switch {
	case t.decoration != nil:
		return nil, res.ProtocolError(sxd.ZxdgToplevelDecorationV1ErrorAlreadyConstructed, "the xdg_toplevel already has a decoration object")
	case t.xs.surface.HasBuffer():
		return nil, res.ProtocolError(sxd.ZxdgToplevelDecorationV1ErrorUnconfiguredBuffer, "the xdg_toplevel already has a buffer")
	}
	sh := t.xs.base.shell
	if err := sh.redecorate(t.xs.surface, func() { t.decoration = res }); err != nil {
		return nil, err
	}
	server.OnDestroy(res, func() error {
		return sh.redecorate(t.xs.surface, func() { t.decoration, t.decorationMode = nil, DecorationUnstated })
	})
	d := decoration{t}
	return d, d.configure()
}

type decoration struct{ t *Toplevel }

func (d decoration) configure() error {
	t := d.t
	if err := t.decoration.SendConfigure(t.decorationMode.xdg()); err != nil {
		return err
	}
	if !t.xs.life.initialSent() {
		return nil
	}
	_, err := t.Configure(t.Requested())
	return err
}

func (decoration) Destroy(*sxd.ZxdgToplevelDecorationV1) error {
	return nil
}

func (d decoration) SetMode(obj *sxd.ZxdgToplevelDecorationV1, mode sxd.ZxdgToplevelDecorationV1Mode) error {
	wanted, ok := xdgDecorationModes[mode]
	if !ok {
		return obj.ProtocolError(sxd.ZxdgToplevelDecorationV1ErrorInvalidMode, "mode %d", mode)
	}
	return d.request(wanted)
}

func (d decoration) UnsetMode(*sxd.ZxdgToplevelDecorationV1) error {
	return d.request(DecorationUnstated)
}

func (d decoration) request(mode DecorationMode) error {
	t := d.t
	if err := t.xs.base.shell.redecorate(t.xs.surface, func() { t.decorationMode = mode }); err != nil {
		return err
	}
	return d.configure()
}

func (sh *Shell) bindKDEDecoration(c *server.Client, id wire.ObjectID, version uint32) error {
	res, err := skd.NewOrgKdeKwinServerDecorationManager(c, id, version, kdeDecorationManager{sh})
	if err != nil {
		return err
	}
	return res.SendDefaultMode(uint32(skd.OrgKdeKwinServerDecorationManagerModeServer))
}

type kdeDecorationManager struct{ sh *Shell }

func (m kdeDecorationManager) Create(_ *skd.OrgKdeKwinServerDecorationManager, res *skd.OrgKdeKwinServerDecoration, wl *sw.WlSurface) (skd.OrgKdeKwinServerDecorationHandler, error) {
	s, err := surface.From(wl)
	if err != nil {
		return nil, err
	}
	if err := m.sh.redecorate(s, func() { m.sh.kdeDecor[s] = DecorationUnstated }); err != nil {
		return nil, err
	}
	server.OnDestroy(res, func() error {
		return m.sh.redecorate(s, func() { delete(m.sh.kdeDecor, s) })
	})
	return kdeDecoration{m.sh, s}, res.SendMode(uint32(DecorationUnstated.kde()))
}

func (sh *Shell) redecorate(s *surface.Surface, change func()) error {
	i := slices.IndexFunc(sh.toplevels, func(t *Toplevel) bool { return t.xs.surface == s })
	if i < 0 {
		change()
		return nil
	}
	t := sh.toplevels[i]
	decorated, requested := t.ServerDecorated(), t.RequestedDecoration()
	change()
	if t.ServerDecorated() == decorated && t.RequestedDecoration() == requested {
		return nil
	}
	return sh.listener.ToplevelChanged(t, ChangedDecoration)
}

func (t *Toplevel) ServerDecorated() bool {
	_, kde := t.xs.base.shell.kdeDecor[t.xs.surface]
	return (t.decoration != nil || kde) && t.RequestedDecoration().serverSide()
}

func (t *Toplevel) RequestedDecoration() DecorationMode {
	if t.decoration != nil {
		return t.decorationMode
	}
	return t.xs.base.shell.kdeDecor[t.xs.surface]
}

type kdeDecoration struct {
	sh      *Shell
	surface *surface.Surface
}

func (kdeDecoration) Release(*skd.OrgKdeKwinServerDecoration) error { return nil }

func (d kdeDecoration) RequestMode(obj *skd.OrgKdeKwinServerDecoration, mode uint32) error {
	if wanted, ok := kdeDecorationModes[skd.OrgKdeKwinServerDecorationMode(mode)]; ok {
		if err := d.sh.redecorate(d.surface, func() { d.sh.kdeDecor[d.surface] = wanted }); err != nil {
			return err
		}
	}
	return obj.SendMode(uint32(d.sh.kdeDecor[d.surface].kde()))
}
