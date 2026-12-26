package backlight

import (
	"context"
	"errors"
	"io/fs"
	"log"
	"os"
	"sync"
	"time"

	"github.com/stubbedev/fsd"

	"github.com/stubbedev/lys/lib/kernfs"
	"github.com/stubbedev/lys/lib/logind"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/udevmonitor"
)

// watching is what a Sysfs watches beside inotify: listen opens the
// socket udevd broadcasts the events of subsystems on, and drift is how
// often the levels are compared, the correction for changes no watch or
// uevent reports (firmware hotkeys that never touch the attribute
// through a write).
type watching struct {
	listen   func(subsystems []string) (*udevmonitor.Listener, error)
	drift    time.Duration
	fileErrs <-chan error
}

// hostWatching is udevd's socket and a probe every second.
func hostWatching() watching { return watching{listen: udevmonitor.Listen, drift: time.Second} }

// Sysfs is the backlights of a Class as a Source: read from sysfs,
// written through logind with a sysfs fallback, and watched through
// inotify, udevd's backlight events and a drift probe.
type Sysfs struct {
	class  Class
	logind *logindBacklight

	writing sync.Mutex
	ticks   *Broadcast
	watch   *fsd.Watcher
	events  *udevmonitor.Listener
	drift   time.Duration
	stop    chan struct{}
	done    sync.WaitGroup
}

// NewSysfs starts the watch of class. bus is the system bus logind's
// writes go over, and stays the caller's; nil writes through sysfs
// alone. A missing inotify or uevent socket degrades to the drift probe
// instead of failing.
func NewSysfs(class Class, bus *dbus.Conn) *Sysfs { return newSysfs(class, bus, hostWatching()) }

func newSysfs(class Class, bus *dbus.Conn, w watching) *Sysfs {
	s := &Sysfs{class: class, ticks: NewBroadcast(), drift: w.drift, stop: make(chan struct{})}
	if bus != nil {
		s.logind = &logindBacklight{manager: logind.NewManager(bus)}
	}
	if fw, err := fsd.New(fsd.WithKinds(fsd.Modify)); err == nil {
		s.watch = fw
	} else {
		log.Printf("backlight: %v", err)
	}
	if reader, err := w.listen([]string{kernfs.Backlight}); err == nil {
		s.events = reader
	} else {
		log.Printf("backlight: no hotplug: %v", err)
	}
	probe := &levelProbe{}
	s.rescan(probe)
	var watchEvents <-chan fsd.Event
	watchErrs := w.fileErrs
	if s.watch != nil {
		watchEvents = s.watch.Events()
		if watchErrs == nil {
			watchErrs = s.watch.Errors()
		}
	}
	s.done.Go(func() { s.loop(probe, watchEvents, watchErrs) })
	return s
}

// Close stops the watch and waits for its goroutines; later calls are
// no-ops.
func (s *Sysfs) Close() error {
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
	if s.watch != nil {
		_ = s.watch.Close()
	}
	s.done.Wait()
	return nil
}

// rescan looks at the devices present: a watch per device directory
// and the drift probe.
func (s *Sysfs) rescan(probe *levelProbe) {
	entries, err := os.ReadDir(string(s.class))
	if err != nil {
		log.Printf("backlight: rescan: %v", err)
		entries = nil
	}
	if s.watch != nil {
		for _, entry := range entries {
			device := s.class.device(entry.Name())
			if err := s.watch.Add(fsd.Literal(device) + "/*"); err != nil && !errors.Is(err, fs.ErrNotExist) {
				log.Printf("backlight: cannot follow %s: %v", device, err)
			}
		}
	}
	probe.open(s.class, entries)
}

// rescanOn says whether ev reports a backlight that came or went, which
// rescans, or one whose level changed, which reads the levels; ok is
// false for neither.
func rescanOn(ev udevmonitor.Event) (rescan, ok bool) {
	if ev.Subsystem != kernfs.Backlight {
		return false, false
	}
	switch ev.Action {
	case udevmonitor.Add, udevmonitor.Remove:
		return true, true
	case udevmonitor.Change:
		return false, true
	}
	return false, false
}

func (s *Sysfs) forwardUevents(out chan<- bool) {
	for {
		ev, err := s.events.Next()
		rescan, ok := rescanOn(ev)
		switch {
		case errors.Is(err, udevmonitor.ErrLost):
			log.Printf("backlight: %v", err)
			rescan, ok = true, true
		case errors.Is(err, os.ErrClosed):
			return
		case err != nil:
			log.Printf("backlight: no hotplug: %v", err)
			return
		}
		if !ok {
			continue
		}
		select {
		case out <- rescan:
		case <-s.stop:
			return
		}
	}
}

func (s *Sysfs) loop(probe *levelProbe, watchEvents <-chan fsd.Event, watchErrs <-chan error) {
	events := make(chan bool)
	if s.events != nil {
		s.done.Go(func() { s.forwardUevents(events) })
	}
	defer probe.close()
	drift := time.NewTicker(s.drift)
	defer drift.Stop()
	armDrift := func() {
		if probe.empty() && s.events != nil {
			drift.Stop()
			return
		}
		drift.Reset(s.drift)
	}
	armDrift()
	changed := func() {
		if _, err := probe.moved(); err != nil {
			s.rescan(probe)
			armDrift()
		}
		s.ticks.Tick()
	}
	for {
		select {
		case <-s.stop:
			return
		case _, ok := <-watchEvents:
			if !ok {
				watchEvents = nil
				continue
			}
			changed()
		case err, ok := <-watchErrs:
			if !ok {
				watchErrs = nil
				continue
			}
			if errors.Is(err, fsd.ErrOverflow) {
				s.rescan(probe)
				armDrift()
				s.ticks.Tick()
			} else {
				log.Printf("backlight: %v", err)
			}
		case <-drift.C:
			moved, err := probe.moved()
			if err != nil || probe.empty() {
				count := len(probe.levels)
				s.rescan(probe)
				armDrift()
				moved = err != nil || len(probe.levels) != count
			}
			if moved {
				s.ticks.Tick()
			}
		case rescan := <-events:
			if rescan {
				s.rescan(probe)
				armDrift()
			} else if _, err := probe.moved(); err != nil {
				s.rescan(probe)
				armDrift()
			}
			s.ticks.Tick()
		}
	}
}

// Devices reads every device of the class.
func (s *Sysfs) Devices(context.Context) ([]Device, error) {
	return s.class.Enumerate(), nil
}

// Subscribe ticks whenever a level may have changed or a device came or
// went, until ctx ends, stop or Close.
func (s *Sysfs) Subscribe(ctx context.Context) (<-chan struct{}, func(), error) {
	return s.ticks.Subscribe(ctx)
}

// Set applies a clamped percentage through logind, and writes sysfs
// directly when logind refuses or there is no system bus.
func (s *Sysfs) Set(ctx context.Context, name string, percent float64) error {
	device, err := s.class.ReadDevice(name)
	if err != nil {
		return err
	}
	value := RawLevel(percent, device.Max)
	s.writing.Lock()
	defer s.writing.Unlock()
	if s.logind == nil {
		return s.class.write(name, value)
	}
	viaLogind := s.logind.set(ctx, name, value)
	if viaLogind == nil {
		return nil
	}
	if err := s.class.write(name, value); err != nil {
		return errors.Join(viaLogind, err)
	}
	return nil
}
