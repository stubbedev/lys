package brightness

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/stubbedev/lys/desktop/drmconn"
	"github.com/stubbedev/lys/desktop/service/backlight"
	"github.com/stubbedev/lys/lib/kernfs"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/udevmonitor"
)

// hotplugSettle is the pause before a hotplug-triggered DDC scan, so
// DRM has settled and the monitor's I²C bus answers the probe.
const hotplugSettle = 500 * time.Millisecond

// ddcRewriteInterval and ddcRewriteWindow pace the writes of a DDC
// level the monitor did not apply: a monitor waking from standby
// acknowledges and drops writes, or leaves the bus while its link
// trains, for seconds after its output powers on.
const (
	ddcRewriteInterval = 500 * time.Millisecond
	ddcRewriteWindow   = 20 * time.Second
)

// subsystems are the devices whose events re-scan DDC.
var subsystems = []string{kernfs.DRM}

type hardware struct {
	devDir        string
	drmDir        string
	i2cAdapterDir string
	openBus       func(path string) (i2cBus, error)
	sleep         func(time.Duration)
	now           func() time.Time
	listen        func(subsystems []string) (*udevmonitor.Listener, error)
}

func linuxHardware(root string) hardware {
	return hardware{
		devDir:        sessionPath(root, kernfs.Dev),
		drmDir:        sessionPath(root, drmconn.Dir),
		i2cAdapterDir: sessionPath(root, "/sys/bus/i2c/devices"),
		openBus:       openI2C,
		sleep:         time.Sleep,
		now:           time.Now,
		listen:        udevListener(root),
	}
}

func udevListener(root string) func(subsystems []string) (*udevmonitor.Listener, error) {
	if root == "/" {
		return udevmonitor.Listen
	}
	return func([]string) (*udevmonitor.Listener, error) {
		return nil, errors.New("no udev socket in a private session root")
	}
}

func isDRMHotplug(ev udevmonitor.Event) bool {
	return ev.Subsystem == kernfs.DRM && ev.Action == udevmonitor.Change && ev.Props["HOTPLUG"] == "1"
}

// System is the real source: the kernel's backlights, plus, when
// external monitors are enabled, DDC/CI monitors found by a detached
// scan and re-scanned on DRM hotplug.
type System struct {
	hw    hardware
	sysfs *backlight.Sysfs
	ddc   atomic.Pointer[ddcManager]
	ticks *backlight.Broadcast

	mu        sync.Mutex
	pending   map[string]uint32
	requested map[string]uint32

	events *udevmonitor.Listener
	stop   chan struct{}
	done   sync.WaitGroup
	settle time.Duration

	rewriteInterval time.Duration
	rewriteWindow   time.Duration
}

// NewSystem starts the source on the backlights of class. external
// enables DDC/CI discovery (the enable-external key); the first scan
// runs detached so internal panels are usable at once. bus is the
// system bus logind's writes go over, and stays the caller's; nil
// writes through sysfs. A missing udev socket degrades to no DDC
// hotplug instead of failing.
func NewSystem(class backlight.Class, bus *dbus.Conn, external bool) *System {
	root := SessionRoot()
	if class == backlight.System {
		class = backlight.Class(sessionPath(root, string(class)))
	}
	if root != "/" {
		bus = nil
	}
	return newSystem(class, bus, linuxHardware(root), external)
}

func newSystem(class backlight.Class, bus *dbus.Conn, hw hardware, external bool) *System {
	s := &System{
		hw:        hw,
		sysfs:     backlight.NewSysfs(class, bus),
		ticks:     backlight.NewBroadcast(),
		pending:   map[string]uint32{},
		requested: map[string]uint32{},
		stop:      make(chan struct{}),
		settle:    hotplugSettle,

		rewriteInterval: ddcRewriteInterval,
		rewriteWindow:   ddcRewriteWindow,
	}
	s.start()
	s.SetExternal(external)
	return s
}

// SetExternal follows the enable-external key: on starts a detached DDC
// scan, off closes every i2c bus held and scans no more until it is on
// again.
func (s *System) SetExternal(on bool) {
	if !on {
		if m := s.ddc.Swap(nil); m != nil {
			m.close()
			s.ticks.Tick()
		}
		return
	}
	if m := newDDCManager(s.hw); s.ddc.CompareAndSwap(nil, m) {
		s.scanDDC(m, 0)
	}
}

func (s *System) start() {
	backlights, stopBacklights, err := s.sysfs.Subscribe(context.Background())
	if err != nil {
		panic(fmt.Errorf("brightness: watch the backlights just started: %w", err))
	}
	if reader, err := s.hw.listen(subsystems); err == nil {
		s.events = reader
	} else {
		log.Printf("brightness: no DDC hotplug: %v", err)
	}
	s.done.Go(func() {
		defer stopBacklights()
		s.loop(backlights)
	})
}

// Close stops the watchers and waits for the goroutines; later calls
// are no-ops.
func (s *System) Close() error {
	select {
	case <-s.stop:
		return nil
	default:
	}
	close(s.stop)
	s.ticks.Close()
	if s.events != nil {
		_ = s.events.Close()
	}
	err := s.sysfs.Close()
	s.done.Wait()
	return err
}

func (s *System) forwardHotplugs(out chan<- struct{}) {
	for {
		ev, err := s.events.Next()
		switch {
		case errors.Is(err, udevmonitor.ErrLost):
			log.Printf("brightness: %v", err)
		case errors.Is(err, os.ErrClosed):
			return
		case err != nil:
			log.Printf("brightness: no DDC hotplug: %v", err)
			return
		case !isDRMHotplug(ev):
			continue
		}
		select {
		case out <- struct{}{}:
		case <-s.stop:
			return
		}
	}
}

// loop passes the backlights' ticks on and re-scans DDC on DRM hotplug.
func (s *System) loop(backlights <-chan struct{}) {
	hotplug := make(chan struct{})
	if s.events != nil {
		s.done.Go(func() { s.forwardHotplugs(hotplug) })
	}
	for {
		select {
		case <-s.stop:
			return
		case _, ok := <-backlights:
			if !ok {
				backlights = nil
				continue
			}
			s.ticks.Tick()
		case <-hotplug:
			if m := s.ddc.Load(); m != nil {
				s.scanDDC(m, s.settle)
			}
		}
	}
}

// scanDDC re-scans detached after settle and ticks subscribers when
// the monitor set changed.
func (s *System) scanDDC(m *ddcManager, settle time.Duration) {
	s.done.Go(func() {
		if settle > 0 {
			select {
			case <-time.After(settle):
			case <-s.stop:
				return
			}
		}
		added, removed := m.refresh()
		for _, name := range added {
			log.Printf("brightness: external DDC monitor connected: %s", name)
		}
		for _, name := range removed {
			log.Printf("brightness: external DDC monitor disconnected: %s", name)
		}
		if len(added)+len(removed) > 0 {
			s.ticks.Tick()
		}
	})
}

// Devices reads every sysfs device, then the DDC monitors from their
// cached levels (a DDC read is too slow to make per refresh), each at
// the level a queued write is heading to.
func (s *System) Devices(ctx context.Context) ([]Device, error) {
	devices, err := s.sysfs.Devices(ctx)
	if err != nil {
		return nil, err
	}
	m := s.ddc.Load()
	if m == nil {
		return devices, nil
	}
	monitors := m.devices()
	s.mu.Lock()
	for i, d := range monitors {
		if level, ok := s.requested[d.Name]; ok {
			monitors[i].Brightness = min(level, d.Max)
		}
	}
	s.mu.Unlock()
	return append(devices, monitors...), nil
}

// Set applies a clamped percentage. A DDC monitor's write is handed to
// its writer goroutine and Set returns at once: DDC I/O takes tens of
// milliseconds a transaction, and a slider drag coalesces to the
// latest value instead of queueing every step. Write failures are
// logged.
func (s *System) Set(ctx context.Context, name string, percent float64) error {
	if m := s.ddc.Load(); m != nil {
		if d, ok := m.display(name); ok {
			s.queueDDC(m, name, backlight.RawLevel(percent, d.max))
			return nil
		}
	}
	return s.sysfs.Set(ctx, name, percent)
}

// queueDDC records the latest target, reports it at once, and starts
// the monitor's writer if none is running. DDC has no kernel
// notification, so the writer reports again when it settles, which
// shows the monitor's real level after a failed write.
func (s *System) queueDDC(m *ddcManager, name string, value uint32) {
	s.mu.Lock()
	s.pending[name] = value
	_, running := s.requested[name]
	s.requested[name] = value
	s.mu.Unlock()
	s.ticks.Tick()
	if running {
		return
	}
	s.done.Go(func() {
		for {
			s.mu.Lock()
			target, ok := s.pending[name]
			delete(s.pending, name)
			if !ok {
				delete(s.requested, name)
				s.mu.Unlock()
				s.ticks.Tick()
				return
			}
			s.mu.Unlock()
			s.writeDDC(m, name, target)
		}
	})
}

// writeDDC writes target until the monitor confirms it, a newer target
// replaces it, the monitors stop being driven, or the rewrite window
// passes, when the last failure is logged.
func (s *System) writeDDC(m *ddcManager, name string, target uint32) {
	giveUp := s.hw.now().Add(s.rewriteWindow)
	for {
		err := m.setRaw(name, target)
		if err == nil || s.superseded(m, name) {
			return
		}
		if !s.hw.now().Before(giveUp) {
			log.Printf("%v; gave up after %s", err, s.rewriteWindow)
			return
		}
		select {
		case <-time.After(s.rewriteInterval):
		case <-s.stop:
			return
		}
	}
}

func (s *System) superseded(m *ddcManager, name string) bool {
	if s.ddc.Load() != m {
		return true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, newer := s.pending[name]
	return newer
}

// Subscribe registers for change ticks until ctx ends, stop or Close.
func (s *System) Subscribe(ctx context.Context) (<-chan struct{}, func(), error) {
	return s.ticks.Subscribe(ctx)
}
