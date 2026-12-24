// Package sleepd runs lys-power's sleep report: it holds a logind delay
// inhibitor so it can snapshot the machine as it goes to sleep, snapshots
// it again as it wakes, takes the snapshots lys-power-sleep-hook kept when
// the sleep went on to hibernate, keeps the judged reports with the last
// few and publishes them on the system bus.
package sleepd

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/logind"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/power/internal/sleepcheck"
	"github.com/stubbedev/lys/power/powerbus"
	"github.com/stubbedev/lys/power/sleep"
)

const (
	why = "Measures how deeply the system sleeps"
)

// Files are where sleepd keeps the reports and finds the snapshots taken
// as the system hibernated.
type Files struct {
	Reports     string
	Hibernating string
}

// Reporter is the sleep report on the bus, holding the next sleep until
// it is measured.
type Reporter struct {
	manager  logind.Manager
	probe    sleepcheck.Prober
	files    Files
	server   *sleep.Server
	unexport func()
	sleeps   <-chan bool
	watch    *dbusx.Watch
	log      *slog.Logger
	now      func() time.Time
	reports  []sleep.Report
	before   *sleepcheck.Snapshot
	held     *os.File
}

// Config is what a Reporter measures with and where it keeps what it
// measured.
type Config struct {
	Probe sleepcheck.Prober
	Files Files
	Log   *slog.Logger
	// Now is the wall clock.
	Now func() time.Time
}

// Export puts the kept reports on conn once logind tells of the next
// sleep and holds it, which it is given within to do; without logind
// there is nothing to report and nothing is exported. Run ends what it
// started.
func Export(ctx context.Context, conn *dbus.Conn, within time.Duration, cfg Config) (*Reporter, error) {
	reports, err := sleepcheck.Load(cfg.Files.Reports)
	if err != nil {
		return nil, err
	}
	sleeps := make(chan bool, 4)
	watch, err := dbusx.WatchSignals(ctx, conn, dbusx.FromOwner(logind.BusName), func(err error) { cfg.Log.Warn("reading a logind signal", "err", err) },
		dbusx.On(logind.PrepareForSleep, logind.ManagerPath, func(s logind.Sleep, _ dbus.Sequence) error {
			select {
			case sleeps <- s.Start:
			case <-ctx.Done():
			}
			return nil
		}))
	if err != nil {
		return nil, fmt.Errorf("watching logind for sleep: %w", err)
	}
	s := &Reporter{manager: logind.NewManager(conn), probe: cfg.Probe, files: cfg.Files, sleeps: sleeps, watch: watch, log: cfg.Log, now: cfg.Now, reports: reports}
	holding, cancel := context.WithTimeout(ctx, within)
	defer cancel()
	if err := s.hold(holding); err != nil {
		return nil, errors.Join(err, ignoreDisconnect(watch.Stop()))
	}
	if s.server, s.unexport, err = sleep.Export(conn, reports); err != nil {
		s.release()
		return nil, errors.Join(err, ignoreDisconnect(watch.Stop()))
	}
	return s, nil
}

// Run reports every sleep until ctx or the one it was exported under
// ends, then takes the reports off the bus.
func (s *Reporter) Run(ctx context.Context) error {
	defer s.unexport()
	defer s.release()
	for {
		select {
		case <-ctx.Done():
			return ignoreDisconnect(s.watch.Stop())
		case <-s.watch.Done():
			if err := s.watch.Stop(); err != nil && ctx.Err() == nil {
				return fmt.Errorf("watching logind for sleep: %w", err)
			}
			return nil
		case start := <-s.sleeps:
			if start {
				s.sleeping()
			} else {
				s.woke(ctx)
			}
		}
	}
}

func (s *Reporter) hold(ctx context.Context) error {
	f, err := s.manager.Inhibit(ctx, logind.InhibitSleep, powerbus.Program, why, logind.InhibitDelay)
	if err != nil {
		return fmt.Errorf("holding sleep until it is measured: %w", err)
	}
	s.held = f
	return nil
}

func (s *Reporter) release() {
	if s.held == nil {
		return
	}
	if err := s.held.Close(); err != nil {
		s.log.Warn("releasing the sleep inhibitor", "err", err)
	}
	s.held = nil
}

func (s *Reporter) sleeping() {
	defer s.release()
	before, err := s.probe.Snapshot(s.now())
	if err != nil {
		s.log.Error("measuring the machine before it sleeps", "err", err)
		s.before = nil
		return
	}
	s.before = &before
}

func (s *Reporter) woke(ctx context.Context) {
	defer func() {
		if s.held != nil {
			return
		}
		if err := s.hold(ctx); err != nil {
			s.log.Error("the next sleep goes unmeasured", "err", err)
		}
	}()
	hibernation, err := sleepcheck.TakeHibernation(s.files.Hibernating)
	if err != nil {
		s.log.Error("the sleep is judged without its hibernation", "err", err)
	}
	if s.before == nil {
		return
	}
	before := *s.before
	s.before = nil
	after, err := s.probe.Snapshot(s.now())
	if err != nil {
		s.log.Error("measuring the machine after it woke", "err", err)
		return
	}
	judged := sleepcheck.Judge(before, hibernation, after)
	for _, r := range judged {
		attrs := []any{"for", r.Asleep(), "depth", r.Depth}
		if share, measured := r.Depth.Share(); measured {
			attrs = append(attrs, "deep_share", share)
		}
		attrs = append(attrs, "blockers", r.Blockers, "wake", r.Wake, "woken_by", r.Wake.Sources(), "hibernated", r.Hibernated)
		s.log.Info("slept", attrs...)
	}
	reports, err := sleepcheck.Record(s.files.Reports, s.reports, judged...)
	if err != nil {
		s.log.Error("keeping the sleep report", "err", err)
		return
	}
	s.reports = reports
	s.server.Publish(reports)
}

func ignoreDisconnect(err error) error {
	if err == nil || errors.Is(err, dbusx.ErrDisconnected) {
		return nil
	}
	return fmt.Errorf("stopping the logind watch: %w", err)
}
