// Package daemon runs lys-power: one idempotent, side-effecting evaluation
// of power source, profile and charge thresholds, driven by events rather
// than a polling loop.
package daemon

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/stubbedev/lys/lib/busauth"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/logind"
	"github.com/stubbedev/lys/power/charge"
	"github.com/stubbedev/lys/power/internal/chargepolicy"
	"github.com/stubbedev/lys/power/internal/config"
	"github.com/stubbedev/lys/power/internal/energyd"
	"github.com/stubbedev/lys/power/internal/history"
	"github.com/stubbedev/lys/power/internal/nmwake"
	"github.com/stubbedev/lys/power/internal/pauser"
	"github.com/stubbedev/lys/power/internal/profiles"
	"github.com/stubbedev/lys/power/internal/slack"
	"github.com/stubbedev/lys/power/internal/sleepcheck"
	"github.com/stubbedev/lys/power/internal/sleepd"
	"github.com/stubbedev/lys/power/internal/statefile"
	"github.com/stubbedev/lys/power/internal/supply"
	"github.com/stubbedev/lys/power/nap"
	"github.com/stubbedev/lys/power/powerbus"
	"github.com/stubbedev/lys/power/profile"
)

// Result reports what one evaluation observed and changed.
type Result struct {
	Source supply.Source
	// ProfileSet is the profile an AC edge switched to, "" when none
	// was; ProfileDrift the knobs found moved off the active profile
	// between edges and set back; ProfileErr why either failed.
	ProfileSet     profile.Profile
	ProfileDrift   []string
	ProfileErr     error
	RecordedUnplug bool
	ClearedFullNow bool
	// Applied holds the thresholds written by this evaluation, nil when
	// they were already in place or not managed.
	Applied *supply.Thresholds
	// Charge is the charge policy as decided.
	Charge charge.State
	// Recheck is when the outcome next changes with the passage of time
	// alone; zero means only an event can change it.
	Recheck time.Time
}

// Changed reports whether the evaluation altered any state.
func (r Result) Changed() bool {
	return r.ProfileSet != "" || len(r.ProfileDrift) > 0 || r.RecordedUnplug || r.ClearedFullNow || r.Applied != nil
}

// LogValue renders the result for structured logs.
func (r Result) LogValue() slog.Value {
	attrs := []slog.Attr{
		slog.String("source", r.Source.String()),
		slog.String("profile", string(r.ProfileSet)),
		slog.Bool("recorded_unplug", r.RecordedUnplug),
		slog.Bool("cleared_full_now", r.ClearedFullNow),
	}
	if len(r.ProfileDrift) > 0 {
		attrs = append(attrs, slog.Any("profile_drift", r.ProfileDrift))
	}
	if r.Applied != nil {
		attrs = append(attrs, slog.String("thresholds", fmt.Sprintf("%d/%d", r.Applied.Start, r.Applied.End)))
	}
	if !r.Recheck.IsZero() {
		attrs = append(attrs, slog.Time("recheck", r.Recheck))
	}
	if r.ProfileErr != nil {
		attrs = append(attrs, slog.String("profile_error", r.ProfileErr.Error()))
	}
	return slog.GroupValue(attrs...)
}

// Host is what Run needs of the process it runs in.
type Host struct {
	Log *slog.Logger
	// Now is the wall clock.
	Now func() time.Time
	// Ready runs once, after the first evaluation applied and every
	// service is on the bus; its error ends Run.
	Ready func() error
}

// acState is the power source as last recorded, for edge detection.
type acState byte

const (
	acUnknown acState = iota
	acBattery
	acMains
)

// Eval performs one evaluation of the policy. It is idempotent: nothing at
// the wanted state is touched, including a profile the user picked by hand
// between AC edges.
func Eval(cfg config.Config, log *slog.Logger, now time.Time, pc ProfileSetter) (Result, error) {
	at := history.At(now)
	sup := supply.Supply{Dir: cfg.SupplyDir}

	mains, err := sup.Mains()
	if err != nil {
		return Result{}, fmt.Errorf("reading power supplies: %w", err)
	}
	cur := acBattery
	if mains == supply.Plugged {
		cur = acMains
	}
	prev, err := readLastAC(cfg.LastACPath())
	if err != nil {
		return Result{}, err
	}
	var result Result

	in, err := ChargeInput(cfg, now, mains)
	if err != nil {
		return result, err
	}
	docked, err := exists(cfg.DockedPath())
	if err != nil {
		return result, fmt.Errorf("checking the docked mark: %w", err)
	}
	result.Charge = charge.State{Limit: in.Limit, Reason: charge.ReasonUnmanaged, Dock: in.Dock}

	if prev != cur {
		if err := writeLastAC(cfg.LastACPath(), cur); err != nil {
			return result, err
		}
		result.ProfileSet, result.ProfileErr = applyProfile(log, pc, mains)
	} else {
		result.ProfileDrift, result.ProfileErr = keepProfile(log, pc)
	}

	if prev == acMains && cur == acBattery {
		at.Docked = docked
		if err := history.Add(cfg.HistoryPath(), at, config.HistMax); err != nil {
			return result, fmt.Errorf("recording unplug: %w", err)
		}
		result.RecordedUnplug = true
		cleared, err := removeIfExists(cfg.FullNowPath())
		if err != nil {
			return result, fmt.Errorf("clearing charge-to-full flag: %w", err)
		}
		result.ClearedFullNow = cleared
	}
	if prev != cur {
		if err := clearDocked(cfg); err != nil {
			return result, err
		}
	}
	if err := markDocked(cfg, mains, in.Dock); err != nil {
		return result, err
	}

	battery, err := sup.Battery()
	if err != nil {
		return result, fmt.Errorf("finding battery: %w", err)
	}
	result.Source = supply.SourceOf(battery, mains)
	if battery == nil {
		return result, nil
	}
	writable, err := battery.Writable()
	if err != nil {
		return result, fmt.Errorf("checking %s charge thresholds: %w", battery.Name, err)
	}
	if !writable {
		return result, nil
	}

	decision := chargepolicy.Decide(in)
	result.Recheck = decision.Recheck

	changed, err := battery.SetThresholds(decision.Thresholds)
	if err != nil {
		return result, fmt.Errorf("setting charge thresholds: %w", err)
	}
	if changed {
		result.Applied = &decision.Thresholds
	}
	result.Charge = decision.State
	return result, nil
}

// applyProfile switches to the profile for the power source and returns
// it, with why it failed. Profile trouble never blocks the threshold half
// of the policy: it is logged and returned.
func applyProfile(log *slog.Logger, pc ProfileSetter, mains supply.Mains) (profile.Profile, error) {
	if pc == nil {
		return "", nil
	}
	want := profiles.Pick(mains)
	if err := pc.Set(want); err != nil {
		log.Error("switching the power profile on an AC edge", "profile", want, "err", err)
		return "", err
	}
	return want, nil
}

func keepProfile(log *slog.Logger, pc ProfileSetter) ([]string, error) {
	if pc == nil {
		return nil, nil
	}
	drifted, err := pc.Reapply()
	if err != nil {
		log.Error("keeping the power profile", "err", err)
	}
	return drifted, err
}

// Run evaluates the policy until the context is canceled. It sleeps until
// something can change the outcome: an AC edge (udev's power_supply
// events), a
// charge-to-full request (inotify on the runtime directory), the next
// time-based change Eval reports (a wall-clock timer that survives suspend
// and clock changes), a change to the units paused on battery, a new
// charge limit, a display connected or disconnected, a resume, every
// ProfileRecheck while there is a power profile to keep, or SIGHUP.
// On battery it pauses the units chosen for it and on AC resumes them,
// retrying every Tick while any of that fails. Without udev's events it
// falls back to checking the power source every Tick.
//
// Each policy the machine has is exported on the system bus as it starts,
// and powerbus.Name is taken once all of them are, after the first
// evaluation: a client that finds the name finds every interface there is.
func Run(ctx context.Context, cfg config.Config, host Host) error {
	log := host.Log
	if cfg.StateDir == config.DefaultStateDir {
		adoptLegacyHistory(cfg.HistoryPath(), config.LegacyStateDirs[:], log)
	}

	var sources chan supply.Source
	var pz *pauser.Pauser
	var pauses <-chan struct{}
	var chargeChanges *charges
	var limits <-chan struct{}
	var resumes chan struct{}
	conn, err := dbusx.DialSystem(ctx, config.BusTimeout)
	if err != nil {
		log.Warn("system bus unavailable: the power profile is not published", "err", err)
		conn = nil
	} else {
		defer closeLogged(log, "system bus", conn)
	}
	pc, unexportProfile, err := startProfile(ctx, cfg, log, conn)
	if err != nil {
		return err
	}
	defer unexportProfile()
	if conn != nil && pc != nil {
		resumes = make(chan struct{}, 1)
		watch, err := logind.NewManager(conn).FollowResumes(ctx, func(err error) { log.Warn("reading a logind signal", "err", err) }, func() {
			select {
			case resumes <- struct{}{}:
			default:
			}
		})
		if err != nil {
			log.Warn("resumes unseen, the power profile is checked on its timer alone", "err", err)
		} else {
			defer func() {
				if err := watch.Stop(); err != nil && !errors.Is(err, dbusx.ErrDisconnected) {
					log.Warn("stopping the resume watch", "err", err)
				}
			}()
		}
	}
	if conn != nil {
		if attribution, err := energyd.Export(conn, energyd.Config{Sampler: cfg.Meter(conn), Log: log, Now: host.Now}); err != nil {
			log.Error("no energy attribution", "err", err)
		} else {
			sources = make(chan supply.Source, 1)
			defer background(ctx, func(ctx context.Context) {
				if err := attribution.Run(ctx, sources); err != nil {
					log.Error("energy attribution stopped", "err", err)
				}
			})()
		}
		probe := sleepcheck.Probe{Sys: cfg.SysDir, Kmsg: cfg.KmsgPath(), Supply: supply.Supply{Dir: cfg.SupplyDir}}
		if err := probe.LogS0ixFailures(); err != nil {
			log.Warn("sleep reports name no S0ix blockers the kernel logs", "err", err)
		}
		if reporter, err := sleepd.Export(ctx, conn, config.BusTimeout, sleepd.Config{Probe: probe, Files: sleepd.Files{Reports: cfg.SleepsPath(), Hibernating: cfg.HibernatingPath()}, Log: log, Now: host.Now}); err != nil {
			log.Error("no sleep reports", "err", err)
		} else {
			defer background(ctx, func(ctx context.Context) {
				if err := reporter.Run(ctx); err != nil {
					log.Error("sleep reports stopped", "err", err)
				}
			})()
		}
		defer background(ctx, func(ctx context.Context) {
			if err := nmwake.Run(ctx, conn, log); err != nil {
				log.Error("NetworkManager is no longer checked after a resume", "err", err)
			}
		})()
		if pz, err = pauser.Load(cfg.PausePath(), pauser.Bus{SystemConn: conn, UserRuntimeDir: cfg.UserRunDir}, pauser.Polkit(conn), log); err != nil {
			return err
		}
		unexportPause, err := pz.Export(conn)
		if err != nil {
			return err
		}
		defer unexportPause()
		pauses = pz.Wakes()
		unexportNap, err := nap.Export(conn, slack.Tree{Cgroup: cfg.CgroupDir, Proc: cfg.ProcDir})
		if err != nil {
			log.Error("apps hidden from the user keep their timer slack", "err", err)
		} else {
			defer unexportNap()
		}
		chargeChanges = newCharges(cfg, conn, busauth.Polkit(conn, ChargeAction), host)
		defer chargeChanges.close()
		limits = chargeChanges.wakes
	}

	supplies, err := watchUdev(supplySubsystem)
	if err != nil {
		log.Warn("power supply events unseen, polling the power source", "err", err, "every", config.Tick)
	} else {
		defer closeLogged(log, "uevent socket", supplies)
	}

	displays, err := watchUdev(displaySubsystem)
	if err != nil {
		log.Warn("display hotplug unseen, the dock state follows other events", "err", err)
	} else {
		defer closeLogged(log, "uevent socket", displays)
	}

	requests, err := watchDir(cfg.RuntimeDir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		log.Info("charge-to-full requests unavailable until restart", "dir", cfg.RuntimeDir)
	case err != nil:
		return err
	default:
		defer closeLogged(log, "runtime directory watch", requests)
	}

	timer, err := newWallTimer()
	if err != nil {
		return err
	}
	defer closeLogged(log, "timer", timer)

	hup := make(chan os.Signal, 1)
	signal.Notify(hup, syscall.SIGHUP)
	defer signal.Stop(hup)

	devices := deviceFollower{power: DevicePower{Cfg: cfg, Conn: conn, Log: log}, wake: NewUSBWake(cfg)}
	announced := false
	dropName := func() {}
	defer func() { dropName() }()
	for {
		now := host.Now()
		result, err := Eval(cfg, log, now, pc)
		next := result.Recheck
		switch {
		case err != nil:
			log.Error("evaluating policy", "err", err)
			next = earliest(next, now.Add(config.Tick))
		case result.Changed():
			log.Info("applied", "result", result)
		}
		devices.follow(ctx)
		if err == nil && chargeChanges != nil {
			chargeChanges.publish(result.Charge)
		}
		if err == nil && sources != nil {
			latest(sources, result.Source)
		}
		if err == nil && pz != nil && applyPause(ctx, pz, result.Source, log) {
			next = earliest(next, now.Add(config.Tick))
		}
		if supplies == nil {
			next = earliest(next, now.Add(config.Tick))
		}
		if pc != nil {
			next = earliest(next, now.Add(config.ProfileRecheck))
		}
		if err := timer.Arm(next); err != nil {
			return err
		}
		if !announced {
			if conn != nil {
				release, err := dbusx.Own(conn, powerbus.Name)
				if err != nil {
					return err
				}
				dropName = release
			}
			if err := host.Ready(); err != nil {
				return fmt.Errorf("report ready: %w", err)
			}
			announced = true
		}

		select {
		case <-ctx.Done():
			return nil
		case <-timer.wakes():
		case <-supplies.wakes():
		case <-requests.wakes():
		case <-pauses:
		case <-limits:
		case <-displays.wakes():
		case <-resumes:
		case <-hup:
		}
	}
}

func applyPause(ctx context.Context, pz *pauser.Pauser, source supply.Source, log *slog.Logger) (retry bool) {
	ctx, cancel := context.WithTimeout(ctx, config.PauseTimeout)
	defer cancel()
	failing, err := pz.Apply(ctx, source)
	if err != nil {
		log.Error("pausing units on battery", "err", err)
	}
	return failing || err != nil
}

// background runs work beside the caller until stop, which returns once
// work did.
func background(ctx context.Context, work func(context.Context)) (stop func()) {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		work(ctx)
	}()
	return func() {
		cancel()
		<-done
	}
}

func latest[T any](ch chan T, v T) {
	select {
	case <-ch:
	default:
	}
	ch <- v
}

// earliest returns the earlier of a deadline that may be zero (none) and a
// fallback.
func earliest(deadline, fallback time.Time) time.Time {
	if deadline.IsZero() || fallback.Before(deadline) {
		return fallback
	}
	return deadline
}

// adoptLegacyHistory copies the first unplug history found in legacyDirs
// to history, unless history already exists, so the prediction does not
// start blind after an upgrade from a predecessor. It copies rather than
// moves: under the unit's ProtectSystem=strict the legacy directories are
// read-only, and a rename across the state directory's mount fails.
func adoptLegacyHistory(history string, legacyDirs []string, log *slog.Logger) {
	if _, err := os.Lstat(history); !errors.Is(err, fs.ErrNotExist) {
		return
	}
	for _, dir := range legacyDirs {
		legacy := config.HistoryIn(dir)
		data, err := os.ReadFile(legacy)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			log.Warn("reading the legacy unplug history", "from", legacy, "err", err)
			return
		}
		if err := statefile.Write(history, data); err != nil {
			log.Warn("adopting the legacy unplug history", "from", legacy, "err", err)
			return
		}
		log.Info("adopted the legacy unplug history", "from", legacy)
		return
	}
}

func readLastAC(path string) (acState, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return acUnknown, nil
	}
	if err != nil {
		return acUnknown, fmt.Errorf("reading %s: %w", path, err)
	}
	switch string(raw) {
	case "0":
		return acBattery, nil
	case "1":
		return acMains, nil
	default:
		return acUnknown, nil
	}
}

func writeLastAC(path string, state acState) error {
	value := "0"
	if state == acMains {
		value = "1"
	}
	if err := statefile.Write(path, []byte(value)); err != nil {
		return fmt.Errorf("recording AC state: %w", err)
	}
	return nil
}

func exists(path string) (bool, error) {
	_, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// removeIfExists deletes path and reports whether there was anything to
// delete.
func removeIfExists(path string) (bool, error) {
	err := os.Remove(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

type closer interface {
	Close() error
}

func closeLogged(log *slog.Logger, what string, c closer) {
	if err := c.Close(); err != nil {
		log.Warn("closing "+what, "err", err)
	}
}
