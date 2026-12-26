package settings

import (
	"context"
	"log"
	"maps"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

const interactive = true

type sysPanel struct {
	onBox
	k       *kit
	svc     sysService
	conn    *dbus.Conn
	props   sysProps
	problem *inlineState
	icon    string
	state   *cardState
	body    *widget.Box
	watch   *dbusx.Watch
	refresh func()
	closed  bool
}

// newSysPanel is the panel of the system service name at path, icon
// the glyph of its state while the service is asked or unreachable.
func newSysPanel(k *kit, name string, path dbus.ObjectPath, icon string) *sysPanel {
	p := &sysPanel{k: k, svc: sysService{name: name, iface: name, path: path}, icon: icon, state: k.cardState()}
	p.root = rootBox{gapBox(widget.Column), owned{p}}
	p.problem = k.inlineState()
	p.body = gapBox(widget.Column)
	p.state.Loading(locale.T().Get("settings-sys-reading", i18n.Str("service", name)))
	p.root.Append(p.problem.widget(), false)
	p.root.Append(p.state.lone(), false)
	p.root.Append(p.body, false)
	return p
}

type sysOpened[T any] struct {
	conn  *dbus.Conn
	props sysProps
	extra T
	err   error
}

// openSysPanel connects p to its service, reads its properties and what
// extra reads off it, then shows that.
func openSysPanel[T any](p *sysPanel, extra func(context.Context, sysService) (T, error), show func(T)) {
	asyncAlways(p.k, func() sysOpened[T] {
		conn, err := p.k.systemBus()
		if err != nil {
			return sysOpened[T]{err: err}
		}
		svc := p.svc
		svc.conn = conn
		props, err := withTimeout(svc.props)
		if err != nil {
			_ = conn.Close()
			return sysOpened[T]{err: err}
		}
		more, err := withTimeout(func(ctx context.Context) (T, error) { return extra(ctx, svc) })
		if err != nil {
			_ = conn.Close()
			return sysOpened[T]{err: err}
		}
		return sysOpened[T]{conn: conn, props: props, extra: more}
	}, func(o sysOpened[T]) {
		if p.closed {
			if o.conn != nil {
				_ = o.conn.Close()
			}
			return
		}
		if o.err != nil {
			log.Printf("settings: %s: %v", p.svc.name, o.err)
			p.body.Clear()
			p.state.Unavailable(p.icon, locale.T().Get("settings-sys-unavailable", i18n.Str("service", p.svc.name)), o.err)
			return
		}
		p.state.Clear()
		p.conn, p.svc.conn, p.props = o.conn, o.conn, o.props
		watch, err := p.svc.watch(func(changed sysProps) {
			p.k.invoke(func() { p.changed(changed) })
		}, func(err error) {
			p.k.invoke(func() { p.fail(err) })
		})
		if err != nil {
			p.fail(err)
		}
		p.watch = watch
		show(o.extra)
	})
}

func (p *sysPanel) changed(changed sysProps) {
	if p.props == nil {
		return
	}
	maps.Copy(p.props, changed)
	if p.refresh != nil {
		p.refresh()
	}
}

// sysProp is the service's property key, the zero T for one it does not
// have, and for one that is no T, which the panel says.
func sysProp[T any](p *sysPanel, key string) T {
	v, _, err := dbusx.Entry[T](p.props, key)
	if err != nil {
		p.fail(err)
	}
	return v
}

func (p *sysPanel) fail(err error) {
	p.problem.Result(locale.T().Get("settings-sys-failed", i18n.Str("service", p.svc.name)), err)
}

func (p *sysPanel) do(method string, args ...any) {
	svc := p.svc
	async(p.k, func() error {
		_, err := withTimeout(func(ctx context.Context) (struct{}, error) { return struct{}{}, svc.call(ctx, method, args...) })
		return err
	}, func(err error) {
		p.fail(err)
		if err != nil && p.refresh != nil {
			p.refresh()
		}
	})
}

func (p *sysPanel) close() {
	p.closed = true
	if p.watch != nil {
		if err := p.watch.Stop(); err != nil {
			p.fail(err)
		}
		p.watch = nil
	}
	if p.conn != nil {
		_ = p.conn.Close()
		p.conn = nil
	}
}
