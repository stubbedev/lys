// Package wallclock is the time a clock on screen shows, which unlike the timers
// of the runtime is what the user reads off their wall: it moves on through a
// suspend, and jumps when NTP or an administrator sets it or the time zone changes.
package wallclock

import (
	"errors"
	"fmt"
	"iter"
	"log"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/inotify"
	"github.com/stubbedev/lys/lib/timerfd"
)

// LocaltimePath is the file the machine's time zone is set in.
const LocaltimePath = "/etc/localtime"

// SystemClock is the wall clock of this machine. Its timer fires on the wall
// clock's time however long the machine slept, and the moment the clock is set; a
// watch on the zone file reloads the zone, which the runtime only reads once. With
// TZ set the zone is the one TZ names, and the file is not watched.
type SystemClock struct {
	invoke func(func())
	timer  *timerfd.Timer[time.Time]
	zone   atomic.Pointer[time.Location]
	path   string
	watch  *inotify.Watch
	wg     sync.WaitGroup
	fn     func()
}

// NewSystemClock starts a clock that follows the zone set in zonePath and runs what
// is armed through invoke, on the loop.
func NewSystemClock(invoke func(func()), zonePath string) (*SystemClock, error) {
	timer, err := timerfd.New(timerfd.Realtime)
	if err != nil {
		return nil, fmt.Errorf("wallclock: %w", err)
	}
	c := &SystemClock{invoke: invoke, timer: timer, path: zonePath}
	c.zone.Store(LoadZone())
	c.wg.Go(c.readTimer)
	if _, fixed := os.LookupEnv("TZ"); !fixed {
		if err := c.watchZone(); err != nil {
			log.Printf("wallclock: the clock will not follow a change of time zone: %v", err)
		}
	}
	return c, nil
}

// LoadZone is the zone the runtime starts in, time.Local, read now. The
// runtime reads it on its first use, wherever that is: the first time a
// clock shows or a log line is stamped. A program loads it as it starts, so
// that read stays off its loop.
func LoadZone() *time.Location {
	_ = time.Local.String()
	return time.Local
}

// Now is the time in the current zone.
func (c *SystemClock) Now() time.Time {
	return time.Now().In(c.zone.Load())
}

// Arm runs fn on the loop when the wall clock reaches at, or at once when it or
// the zone jumps, replacing what was armed.
func (c *SystemClock) Arm(at time.Time, fn func()) {
	c.fn = fn
	if err := c.timer.Arm(at); err != nil {
		log.Printf("wallclock: %v", err)
	}
}

// Disarm forgets what was armed; a firing on its way finds nothing.
func (c *SystemClock) Disarm() {
	c.fn = nil
	if err := c.timer.Disarm(); err != nil {
		log.Printf("wallclock: %v", err)
	}
}

func (c *SystemClock) fire() {
	fn := c.fn
	c.fn = nil
	if fn != nil {
		fn()
	}
}

func (c *SystemClock) readTimer() {
	for {
		err := c.timer.Wait()
		switch {
		case err == nil, errors.Is(err, timerfd.ErrClockSet):
			c.invoke(c.fire)
		case errors.Is(err, os.ErrClosed):
			return
		default:
			log.Printf("wallclock: %v", err)
			return
		}
	}
}

func (c *SystemClock) watchZone() error {
	dir := filepath.Dir(c.path)
	watch, err := inotify.New()
	if err != nil {
		return fmt.Errorf("follow %s: %w", c.path, err)
	}
	if _, err := watch.Add(dir, unix.IN_CREATE|unix.IN_MOVED_TO|unix.IN_CLOSE_WRITE); err != nil {
		return errors.Join(err, watch.Close())
	}
	c.watch = watch
	c.wg.Go(c.readZone)
	return nil
}

func (c *SystemClock) readZone() {
	name := filepath.Base(c.path)
	for {
		events, err := c.watch.Read()
		if errors.Is(err, os.ErrClosed) {
			return
		}
		if err != nil {
			log.Printf("wallclock: watch the time zone in %s: %v", c.path, err)
			return
		}
		if !names(events, name) {
			continue
		}
		if err := c.reloadZone(); err != nil {
			log.Printf("wallclock: the clock stays in its time zone: %v", err)
			continue
		}
		c.invoke(c.fire)
	}
}

func (c *SystemClock) reloadZone() error {
	data, err := os.ReadFile(c.path)
	if err != nil {
		return fmt.Errorf("read the time zone: %w", err)
	}
	zone, err := time.LoadLocationFromTZData("Local", data)
	if err != nil {
		return fmt.Errorf("parse the time zone in %s: %w", c.path, err)
	}
	c.zone.Store(zone)
	return nil
}

func names(events iter.Seq[inotify.Event], file string) bool {
	for e := range events {
		if string(e.Name) == file {
			return true
		}
	}
	return false
}

// Close stops the clock; nothing armed runs after it.
func (c *SystemClock) Close() error {
	errs := []error{c.timer.Close()}
	if c.watch != nil {
		errs = append(errs, c.watch.Close())
	}
	c.wg.Wait()
	return errors.Join(errs...)
}
