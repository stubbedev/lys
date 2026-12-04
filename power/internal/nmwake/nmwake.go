// Package nmwake wakes NetworkManager when a resume leaves it asleep.
// NetworkManager sleeps and wakes on logind's PrepareForSleep itself; one
// that misses the wake keeps every device down until someone calls its
// Sleep(false), which polkit's sleep-wake action leaves to root, so a
// session's network module cannot.
//
// The check runs on PrepareForSleep(false), after NetworkManager has
// read the same signal, since the bus hands it the signal before any
// call this package makes in answer to it. It wakes only a manager
// reporting itself asleep while its networking is enabled: one whose
// networking someone disabled reports asleep as well, and stays as it
// is.
package nmwake

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/logind"
	"github.com/stubbedev/lys/lib/networkmanager"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Outcome is what a check after a resume found and did.
type Outcome int

// The outcomes.
const (
	// Absent is no NetworkManager on the bus.
	Absent Outcome = iota + 1
	// Awake is NetworkManager having woken by itself.
	Awake
	// NetworkingDisabled is NetworkManager reporting asleep because its
	// networking is disabled, which is left as it is.
	NetworkingDisabled
	// Woken is NetworkManager having been left asleep and woken here.
	Woken
)

var outcomeNames = [...]string{
	Absent:             "absent",
	Awake:              "awake",
	NetworkingDisabled: "networking-disabled",
	Woken:              "woken",
}

// String names the outcome as the log does.
func (o Outcome) String() string {
	if o < Absent || int(o) >= len(outcomeNames) {
		return fmt.Sprintf("Outcome(%d)", int(o))
	}
	return outcomeNames[o]
}

// Wake wakes m when it is asleep with its networking enabled.
func Wake(ctx context.Context, m networkmanager.Manager) (Outcome, error) {
	state, err := m.State(ctx)
	if errors.Is(err, networkmanager.ErrUnavailable) {
		return Absent, nil
	}
	if err != nil {
		return 0, fmt.Errorf("reading NetworkManager's state after the resume: %w", err)
	}
	if state != networkmanager.StateAsleep {
		return Awake, nil
	}
	enabled, err := m.NetworkingEnabled(ctx)
	if err != nil {
		return 0, fmt.Errorf("reading whether NetworkManager's networking is enabled after the resume: %w", err)
	}
	if !enabled {
		return NetworkingDisabled, nil
	}
	err = m.Sleep(ctx, false)
	if de, ok := errors.AsType[dbus.Error](err); ok && de.Name == networkmanager.ErrAlreadyAsleepOrAwake {
		return Awake, nil
	}
	if err != nil {
		return 0, fmt.Errorf("waking NetworkManager, asleep after the resume: %w", err)
	}
	return Woken, nil
}

// Run checks NetworkManager after every resume until ctx ends.
func Run(ctx context.Context, conn *dbus.Conn, log *slog.Logger) error {
	resumes := make(chan struct{}, 4)
	watch, err := dbusx.WatchSignals(ctx, conn, dbusx.FromOwner(logind.BusName), func(err error) { log.Warn("reading a logind signal", "err", err) },
		dbusx.On(logind.PrepareForSleep, logind.ManagerPath, func(s logind.Sleep, _ dbus.Sequence) error {
			if s.Start {
				return nil
			}
			select {
			case resumes <- struct{}{}:
			case <-ctx.Done():
			}
			return nil
		}))
	if err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return fmt.Errorf("watching logind for resumes: %w", err)
	}
	m := networkmanager.NewManager(conn)
	for {
		select {
		case <-ctx.Done():
			if err := watch.Stop(); err != nil && !errors.Is(err, dbusx.ErrDisconnected) {
				return fmt.Errorf("stopping the logind watch: %w", err)
			}
			return nil
		case <-watch.Done():
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("watching logind for resumes: %w", watch.Stop())
		case <-resumes:
			outcome, err := Wake(ctx, m)
			if err != nil {
				log.Error("NetworkManager may be left asleep", "err", err)
				continue
			}
			if outcome == Woken {
				log.Warn("NetworkManager missed its wake after the resume; woke it")
				continue
			}
			log.Debug("NetworkManager after the resume", "outcome", outcome)
		}
	}
}
