package portal

import (
	"sync"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/dbusx"
)

// LockdownIface is the policy the frontend consults before allowing
// printing, saving, devices and so on.
const LockdownIface = "org.freedesktop.impl.portal.Lockdown"

// lockdownProps are the interface's properties, each read from the
// portal.lockdown config. The config is their only source: the
// interface marks them readwrite, but a D-Bus write is refused, and
// nothing in the frontend writes them.
var lockdownProps = []struct {
	name string
	read func(config.LockdownConfig) bool
}{
	{"disable-printing", func(l config.LockdownConfig) bool { return l.DisablePrinting }},
	{"disable-save-to-disk", func(l config.LockdownConfig) bool { return l.DisableSaveToDisk }},
	{"disable-application-handlers", func(l config.LockdownConfig) bool { return l.DisableApplicationHandlers }},
	{"disable-location", func(l config.LockdownConfig) bool { return l.DisableLocation }},
	{"disable-camera", func(l config.LockdownConfig) bool { return l.DisableCamera }},
	{"disable-microphone", func(l config.LockdownConfig) bool { return l.DisableMicrophone }},
	{"disable-sound-output", func(l config.LockdownConfig) bool { return l.DisableSoundOutput }},
}

// lockdown publishes the properties of the live config.
type lockdown struct {
	cfg   *config.Service
	props []*dbusx.Published[bool, bool]
	// publishing keeps an older reading of the config from replacing a
	// newer one.
	publishing sync.Mutex
}

func newLockdown(cfg *config.Service) *lockdown {
	l := &lockdown{cfg: cfg, props: make([]*dbusx.Published[bool, bool], len(lockdownProps))}
	now := cfg.Config().Portal.Lockdown
	for i, p := range lockdownProps {
		l.props[i] = dbusx.NewPublished(dbusx.Plain[bool](p.name), p.read(now))
	}
	return l
}

func (l *lockdown) iface() dbusx.Interface {
	published := make([]dbusx.PublishedProperty, len(l.props))
	for i, p := range l.props {
		published[i] = p
	}
	return dbusx.Interface{Name: LockdownIface, Methods: struct{}{}, Published: published}
}

// watch publishes the properties with each config change, so the
// frontend's cached proxy follows. The returned func stops.
func (l *lockdown) watch() (stop func()) {
	stop = l.cfg.Subscribe(func(_, _ *config.Config) { l.publish() })
	l.publish()
	return stop
}

func (l *lockdown) publish() {
	l.publishing.Lock()
	defer l.publishing.Unlock()
	now := l.cfg.Config().Portal.Lockdown
	values := make([]dbusx.Assignment, len(l.props))
	for i, p := range lockdownProps {
		values[i] = l.props[i].To(p.read(now))
	}
	dbusx.Publish(values...)
}
