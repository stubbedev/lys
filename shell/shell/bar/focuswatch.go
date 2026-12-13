package bar

import (
	"context"
	"sync"

	"github.com/stubbedev/lys/ui/app"

	timeclock "github.com/stubbedev/lys/shell/internal/clock"
	"github.com/stubbedev/lys/shell/service/notifications"
	"github.com/stubbedev/lys/shell/service/recorder"
)

type sharingSignals struct {
	mu        sync.Mutex
	shares    bool
	recording bool
	svc       *notifications.Service
}

func (s *sharingSignals) set(apply func()) {
	s.mu.Lock()
	apply()
	on := s.shares || s.recording
	s.mu.Unlock()
	s.svc.SetSharing(on)
}

// followClockJumps tells svc each time clk jumps, until the returned
// stop.
func followClockJumps(clk timeclock.Changing, svc *notifications.Service) func() {
	life, cancel := context.WithCancel(context.Background())
	var done sync.WaitGroup
	jumps, stopJumps := clk.Changes()
	done.Go(func() { fireOnTicks(life, jumps, stopJumps, svc.ClockJumped) })
	return func() {
		cancel()
		done.Wait()
	}
}

// followSharing tells svc whether the screen is shared, through the
// portal's shares or the recorder (either nil when absent), until the
// returned stop.
func followSharing(svc *notifications.Service, shares shareSource, rec *recorder.State) func() {
	life, cancel := context.WithCancel(context.Background())
	var done sync.WaitGroup
	signals := &sharingSignals{svc: svc}
	if src := shares; src != nil {
		ticks, stop := src.Subscribe()
		signals.set(func() { signals.shares = len(src.List()) > 0 })
		done.Go(func() {
			defer stop()
			for {
				select {
				case <-life.Done():
					return
				case <-ticks:
					signals.set(func() { signals.shares = len(src.List()) > 0 })
				}
			}
		})
	}
	if rec != nil {
		changes, stop := rec.Changes()
		signals.set(func() { signals.recording = rec.Snapshot().Active })
		done.Go(func() {
			defer stop()
			for {
				select {
				case <-life.Done():
					return
				case c, ok := <-changes:
					if !ok {
						return
					}
					signals.set(func() { signals.recording = c.Active })
				}
			}
		})
	}
	return func() {
		cancel()
		done.Wait()
	}
}

// followFullscreen tells svc whether a window is fullscreen, on the
// loop, while the compositor lists its windows; the returned stop ends
// it.
func followFullscreen(application *app.Application, svc *notifications.Service) func() {
	if !application.ToplevelsAvailable() {
		return func() {}
	}
	follow := func() { svc.SetFullscreen(anyFullscreen(application.Toplevels())) }
	stop := application.OnToplevelsChanged(follow)
	follow()
	return stop
}

func anyFullscreen(toplevels []app.Toplevel) bool {
	for _, t := range toplevels {
		if t.Fullscreen() {
			return true
		}
	}
	return false
}

// fullscreenFocused reports whether a fullscreen window holds the focus.
func fullscreenFocused(toplevels []app.Toplevel) bool {
	for _, t := range toplevels {
		if t.Activated() && t.Fullscreen() {
			return true
		}
	}
	return false
}
