package backlight

import (
	"context"
	"os"
	"time"

	"github.com/stubbedev/lys/lib/logind"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/udevmonitor"
)

func NewSysfsWatching(class Class, bus *dbus.Conn, listen func([]string) (*udevmonitor.Listener, error), drift time.Duration) *Sysfs {
	return newSysfs(class, bus, watching{listen: listen, drift: drift})
}

func NewSysfsLosingEvents(class Class, listen func([]string) (*udevmonitor.Listener, error), drift time.Duration, fileErrs <-chan error) *Sysfs {
	return newSysfs(class, nil, watching{listen: listen, drift: drift, fileErrs: fileErrs})
}

func LogindWriter(conn *dbus.Conn) func(ctx context.Context, name string, value uint32) error {
	b := &logindBacklight{manager: logind.NewManager(conn)}
	return b.set
}

type Probe struct{ levelProbe }

func OpenProbe(class Class, entries []os.DirEntry) *Probe {
	p := &Probe{}
	p.open(class, entries)
	return p
}

func (p *Probe) Moved() (bool, error) { return p.moved() }
func (p *Probe) Close()               { p.close() }
func (p *Probe) CloseFirstFile()      { _ = p.levels[0].file.Close() }
