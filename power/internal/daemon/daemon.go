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
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/timerfd"
	"github.com/stubbedev/lys/power/charge"
	"github.com/stubbedev/lys/power/device"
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
	// NextUnplug is when the next unplug is predicted, zero for no
	// prediction.
	NextUnplug time.Time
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

// Policy is the charge and power profile policy of Cfg. A nil Profile is a
// machine without profile knobs.
type Policy struct {
	Cfg     config.Config
	Log     *slog.Logger
	Profile ProfileSetter
}

// Eval performs one evaluation of the policy for supplies. It is
// idempotent: nothing at the wanted state is touched, including a profile
// the user picked by hand between AC edges.
func (p Policy) Eval(now time.Time, supplies supply.Snapshot) (Result, error) {
	cfg, mains := p.Cfg, supplies.Mains
	at := history.At(now)
	prev, err := readLastAC(cfg.LastACPath())
	if errors.Is(err, errDamagedLastAC) {
		p.Log.Warn("the recorded power source is replaced", "err", err)
	} else if err != nil {
		return Result{}, err
	}
	var result Result

	in, err := chargeInput(cfg, now, mains)
	if err != nil {
		return result, err
	}
	docked, err := exists(cfg.DockedPath())
	if err != nil {
		return result, fmt.Errorf("checking the docked mark: %w", err)
	}
	result.Charge = charge.State{Limit: in.Limit, Reason: charge.ReasonUnmanaged, Dock: in.Dock}
	result.NextUnplug = chargepolicy.NextUnplug(in)

	if prev != mains {
		if err := writeLastAC(cfg.LastACPath(), mains); err != nil {
			return result, err
		}
		if p.Profile == nil {
			if _, err := removeIfExists(cfg.ProfilePath()); err != nil {
				return result, fmt.Errorf("dropping the power profile kept for the last power source: %w", err)
			}
		}
		result.ProfileSet, result.ProfileErr = applyProfile(p.Log, p.Profile, mains)
	} else {
		result.ProfileDrift, result.ProfileErr = keepProfile(p.Log, p.Profile)
	}

	if prev == supply.Plugged && mains == supply.Unplugged {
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
	if prev != mains {
		if err := clearDocked(cfg); err != nil {
			return result, err
		}
	}
	if err := markDocked(cfg, mains, in.Dock); err != nil {
		return result, err
	}

	battery := supplies.Battery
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
// ProfileRecheck, to keep the power profile or to find the first knob of
// one, or SIGHUP. On battery it pauses the units chosen for it and on AC
// resumes them. What fails of that and of the device policies is tried
// again every Tick, alone. Without udev's events it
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

	var pauses <-chan struct{}
	var limits <-chan struct{}
	var resumes chan struct{}
	conn, err := dbusx.DialSystem(ctx, config.BusTimeout)
	if err != nil {
		log.Warn("system bus unavailable: the power profile is not published", "err", err)
		conn = nil
	} else {
		defer closeLogged(log, "system bus", conn)
	}
	eval := evaluator{conn: conn, supply: supply.Supply{Dir: cfg.SupplyDir}, policy: Policy{Cfg: cfg, Log: log}}
	defer eval.close()
	supplies, err := eval.supply.Read()
	if err != nil {
		return err
	}
	if _, err := eval.startProfile(ctx, supplies.Mains); err != nil {
		return err
	}
	if conn != nil {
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
			sources := make(chan supply.Source, 1)
			eval.sources = sources
			defer background(ctx, func(ctx context.Context) {
				if err := attribution.Run(ctx, sources); err != nil {
					log.Error("energy attribution stopped", "err", err)
				}
			})()
		}
		probe := sleepcheck.Probe{Sys: cfg.SysDir, Kmsg: cfg.KmsgPath(), Supply: eval.supply}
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
		if eval.pauser, err = pauser.Load(cfg.PausePath(), pauser.Bus{SystemConn: conn, UserRuntimeDir: cfg.UserRunDir}, pauser.Polkit(conn), log); err != nil {
			return err
		}
		unexportPause, err := eval.pauser.Export(conn)
		if err != nil {
			return err
		}
		defer unexportPause()
		pauses = eval.pauser.Wakes()
		unexportNap, err := nap.Export(conn, slack.Tree{Cgroup: cfg.CgroupDir, Proc: cfg.ProcDir})
		if err != nil {
			log.Error("apps hidden from the user keep their timer slack", "err", err)
		} else {
			defer unexportNap()
		}
		unexportDevices, err := device.Export(conn, &survey{cfg: cfg, power: NewDevicePower(cfg, conn, log)})
		if err != nil {
			log.Error("the devices are not on the bus", "err", err)
		} else {
			defer unexportDevices()
		}
		eval.charges = newCharges(cfg, conn, busauth.Polkit(conn, ChargeAction), host)
		defer eval.charges.close()
		limits = eval.charges.wakes
	}

	plugs, err := watchUdev(supplySubsystem)
	if err != nil {
		log.Warn("power supply events unseen, polling the power source", "err", err, "every", config.Tick)
	} else {
		defer closeLogged(log, "uevent socket", plugs)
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

	timer, err := timerfd.NewAlarm(timerfd.Realtime)
	if err != nil {
		return err
	}
	defer closeLogged(log, "timer", timer)

	hup := make(chan os.Signal, 1)
	signal.Notify(hup, syscall.SIGHUP)
	defer signal.Stop(hup)

	eval.devices = deviceFollower{power: NewDevicePower(cfg, conn, log), wake: newUSBWake(cfg)}
	announced := false
	dropName := func() {}
	defer func() { dropName() }()
	for {
		now := host.Now()
		next := earliest(eval.evaluate(ctx, now), now.Add(config.ProfileRecheck))
		if plugs == nil {
			next = earliest(next, now.Add(config.Tick))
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
		case <-timer.C():
		case <-plugs.wakes():
		case <-requests.wakes():
		case <-pauses:
		case <-limits:
		case <-displays.wakes():
		case <-resumes:
		case <-hup:
		}
	}
}

// evaluator evaluates the policy and has everything that follows the power
// source follow the one it was evaluated for. The parts the machine or the
// bus is missing are nil.
type evaluator struct {
	conn            *dbus.Conn
	supply          supply.Supply
	policy          Policy
	unexportProfile func()
	devices         deviceFollower
	charges         *charges
	health          charge.Health
	healthAt        supply.Source
	sources         chan supply.Source
	pauser          *pauser.Pauser
}

func (e *evaluator) close() {
	if e.unexportProfile != nil {
		e.unexportProfile()
	}
}

// evaluate returns when the outcome next changes or is to be retried, zero
// when only an event can change it. Power supplies that cannot be read say
// nothing of the source, so everything stays as it was; a policy that fails
// on supplies that were read keeps no one from following their source.
func (e *evaluator) evaluate(ctx context.Context, now time.Time) time.Time {
	log := e.policy.Log
	supplies, err := e.supply.Read()
	if err != nil {
		log.Error("reading the power supplies", "err", err)
		return now.Add(config.Tick)
	}
	if e.policy.Profile == nil {
		if err := e.takeUpProfile(ctx, supplies.Mains); err != nil {
			log.Error("taking up the power profile", "err", err)
		}
	}
	source := supplies.Source()
	result, err := e.policy.Eval(now, supplies)
	next := result.Recheck
	switch {
	case err != nil:
		log.Error("evaluating policy", "err", err)
		next = earliest(next, now.Add(config.Tick))
	case result.Changed():
		log.Info("applied", "source", source, "result", result)
	}
	if e.devices.follow(ctx, source) {
		next = earliest(next, now.Add(config.Tick))
	}
	if err == nil && e.charges != nil {
		e.followHealth(source, supplies.Battery)
		e.charges.publish(result.Charge, result.NextUnplug, e.health)
	}
	if e.sources != nil {
		latest(e.sources, source)
	}
	if e.pauser != nil && applyPause(ctx, e.pauser, source, log) {
		next = earliest(next, now.Add(config.Tick))
	}
	return next
}

// followHealth reads how worn battery is when the power source is another
// than it was last read for: wear shows over weeks, and each read
// may ask the embedded controller.
func (e *evaluator) followHealth(source supply.Source, battery *supply.Battery) {
	if source == e.healthAt {
		return
	}
	var health charge.Health
	if battery != nil {
		var err error
		if health, err = battery.Health(); err != nil {
			e.policy.Log.Error("reading the battery's health", "battery", battery.Name, "err", err)
			return
		}
	}
	e.health, e.healthAt = health, source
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

// lastACMarks are the content of the last-ac file for each state of the
// mains.
var lastACMarks = [...]string{supply.Unplugged: "0", supply.Plugged: "1"}

var errDamagedLastAC = errors.New("no record of the last power source")

// readLastAC is mains as last recorded, for edge detection; zero when it
// never was, and with errDamagedLastAC when what is there says neither.
func readLastAC(path string) (supply.Mains, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("reading %s: %w", path, err)
	}
	for mains := supply.Unplugged; mains <= supply.Plugged; mains++ {
		if string(raw) == lastACMarks[mains] {
			return mains, nil
		}
	}
	return 0, fmt.Errorf("reading %s: %w: %.16q", path, errDamagedLastAC, raw)
}

func writeLastAC(path string, mains supply.Mains) error {
	if err := statefile.Write(path, []byte(lastACMarks[mains])); err != nil {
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
