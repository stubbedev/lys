// Package energyd runs lys-power's energy attribution: it samples while a
// viewer holds a watch lease or, slower, while on battery, never on mains
// power with nobody looking, and publishes each new report on the system
// bus.
package energyd

import (
	"context"
	"errors"
	"log/slog"
	"time"

	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/power/energy"
	"github.com/stubbedev/lys/power/internal/meter"
	"github.com/stubbedev/lys/power/internal/supply"
)

var errFeedClosed = errors.New("the power source feed closed")

type Sampler interface {
	Sample(now func() time.Time) (energy.Sample, meter.Gaps, error)
}

func Cadence(now, lease time.Time, source supply.Source) (time.Duration, bool) {
	switch {
	case now.Before(lease):
		return energy.WatchedInterval, true
	case source == supply.OnBattery:
		return energy.BatteryInterval, true
	}
	return 0, false
}

// Attribution is the energy attribution on the bus.
type Attribution struct {
	sampler   Sampler
	server    *energy.Server
	unexport  func()
	watches   chan struct{}
	log       *slog.Logger
	now       func() time.Time
	prev      *energy.Sample
	intervals []energy.Interval
}

// Config is what an Attribution samples with: the sampler, the wall
// clock, and the log of failed samples.
type Config struct {
	Sampler Sampler
	Now     func() time.Time
	Log     *slog.Logger
}

// Export puts the report on conn, unmeasured until Run samples.
func Export(conn *dbus.Conn, cfg Config) (*Attribution, error) {
	watches := make(chan struct{}, 1)
	server, unexport, err := energy.Export(conn, func() {
		select {
		case watches <- struct{}{}:
		default:
		}
	})
	if err != nil {
		return nil, err
	}
	return &Attribution{sampler: cfg.Sampler, server: server, unexport: unexport, watches: watches, log: cfg.Log, now: cfg.Now}, nil
}

// Run samples as sources and the watch leases ask until ctx ends, then
// takes the report off the bus.
func (s *Attribution) Run(ctx context.Context, sources <-chan supply.Source) error {
	defer s.unexport()
	var lease time.Time
	source := supply.NoBattery
	timer := time.NewTimer(0)
	timer.Stop()
	defer timer.Stop()
	for {
		interval, sampling := Cadence(s.now(), lease, source)
		var wake <-chan time.Time
		switch {
		case !sampling:
			s.forget()
		case s.prev == nil:
			s.sample()
			timer.Reset(interval)
			wake = timer.C
		default:
			timer.Reset(max(s.prev.At.Add(interval).Sub(s.now()), 0))
			wake = timer.C
		}
		select {
		case <-ctx.Done():
			return nil
		case <-s.watches:
			lease = s.now().Add(energy.WatchLease)
			s.publish()
		case next, ok := <-sources:
			if !ok {
				return errFeedClosed
			}
			source = next
		case <-wake:
			s.sample()
			s.publish()
		}
		timer.Stop()
	}
}

func (s *Attribution) sample() {
	cur, _, err := s.sampler.Sample(s.now)
	if err != nil {
		s.log.Error("sampling energy counters", "err", err)
		s.prev = nil
		return
	}
	if s.prev != nil {
		iv, err := energy.Measure(*s.prev, cur)
		if err != nil {
			s.log.Error("measuring energy", "err", err)
		} else {
			s.intervals = append(s.intervals, iv)
		}
	}
	s.prev = &cur
}

// forget drops what was measured, so that nobody takes the last report for
// one of now while nothing is measured.
func (s *Attribution) forget() {
	s.prev = nil
	if len(s.intervals) == 0 {
		return
	}
	s.intervals = nil
	s.publish()
}

func (s *Attribution) publish() {
	s.intervals = energy.Trim(s.intervals, s.now(), energy.Span)
	if err := s.server.Publish(energy.Attribute(s.intervals)); err != nil {
		s.log.Error("publishing the energy report", "err", err)
	}
}
