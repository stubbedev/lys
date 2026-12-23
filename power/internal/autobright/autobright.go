// Package autobright runs automatic brightness: it samples the room's
// light, smooths it, and carries the backlight along the curve in
// gradual steps, until someone else changes the backlight, which pauses
// it until Resume. While the power profile is power-saver the curve is
// slightly dimmed. It neither samples nor writes while the session is in
// the background or locked.
package autobright

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/stubbedev/lys/desktop/service/backlight"
	"github.com/stubbedev/lys/lib/logind"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/power/autobrightness"
	"github.com/stubbedev/lys/power/internal/ambient"
)

// Light reads the room's illuminance. ambient.ErrNoSample skips one
// sample; any other error stops the daemon.
type Light interface {
	Sample(ctx context.Context) (ambient.Lux, error)
}

// Session is the logind session whose backlight is driven. Follow is its
// status, the current one first, then each change, until ctx ends; one with
// nobody at it while logind is away. The channel closing before ctx ends
// stops the daemon.
//
// A followed status may trail what it is about. A change of the backlight
// is judged by Status, read after the backlights: another session changes
// them once it is in the foreground, and the idle policy sets the session's
// IdleHint before it dims and clears it after it restores.
type Session interface {
	Path() dbus.ObjectPath
	Follow(ctx context.Context) (<-chan logind.Status, error)
	Status(ctx context.Context) (logind.Status, error)
}

// Sessions resolves the user's display session as it is now. Changes tells
// when it may have become another, until ctx ends; the channel closing
// before then stops the daemon.
type Sessions interface {
	Changes(ctx context.Context) (<-chan struct{}, error)
	Display(ctx context.Context) (Session, error)
}

// ErrSessionChanged stops the daemon when the display session it drives
// is no longer the user's display session, so the service restarts on
// the one that is.
var ErrSessionChanged = errors.New("the display session changed")

// Publisher announces who holds the backlight, and how lit the room is.
type Publisher interface {
	Publish(state autobrightness.State) error
	PublishRoom(room autobrightness.Room) error
}

// Profile follows whether the power profile is power-saver: the current
// answer first, then each change, until ctx ends. The channel closing
// before ctx ends stops the daemon.
type Profile interface {
	Saver(ctx context.Context) (<-chan bool, error)
}

// Clock is the time the daemon runs on.
type Clock interface {
	Now() time.Time
	After(d time.Duration) <-chan time.Time
}

// Env is what the daemon reads and writes through: the light it
// measures, the backlight it sets, the display session, the power
// profile, the clock and the log.
type Env struct {
	Light     Light
	Backlight backlight.Source
	Sessions  Sessions
	Profile   Profile
	Clock     Clock
	Log       *slog.Logger
}

// Params tune the daemon.
type Params struct {
	Curve    ambient.Curve
	LowPower ambient.Dim
	Room     ambient.RoomBand
	Smoother ambient.Smoother
	Band     float64
	Steps    int
	Step     time.Duration
	Interval time.Duration
}

// Daemon is one automatic brightness loop.
type Daemon struct {
	light     Light
	backlight backlight.Source
	sessions  Sessions
	session   Session
	profile   Profile
	clock     Clock
	log       *slog.Logger
	params    Params

	foreground bool
	sampled    time.Time

	owner   *ambient.Owner
	smooth  ambient.Smoother
	steps   []float64
	saver   bool
	aimed   bool
	room    autobrightness.Room
	resumes chan chan error
}

// New is a daemon that follows from the backlight's current level, in
// the display session sessions resolves when it runs, dimmed by
// p.LowPower while profile says power-saver.
func New(env Env, p Params) *Daemon {
	return &Daemon{
		light:     env.Light,
		backlight: env.Backlight,
		sessions:  env.Sessions,
		profile:   env.Profile,
		clock:     env.Clock,
		log:       env.Log,
		params:    p,
		owner:     ambient.NewOwner(p.Steps + 1),
		room:      autobrightness.RoomUnknown,
		smooth:    p.Smoother,
		resumes:   make(chan chan error),
	}
}

// Resume hands the backlight back to the running daemon, which applies
// its current target at once and samples the light again.
func (d *Daemon) Resume(ctx context.Context) error {
	reply := make(chan error, 1)
	select {
	case d.resumes <- reply:
	case <-ctx.Done():
		return fmt.Errorf("hand the backlight back: %w", ctx.Err())
	}
	select {
	case err := <-reply:
		return err
	case <-ctx.Done():
		return fmt.Errorf("hand the backlight back: %w", ctx.Err())
	}
}

// Run samples, follows and serves Resume until ctx ends, announcing the
// state through pub.
func (d *Daemon) Run(ctx context.Context, pub Publisher) error {
	changes, err := d.sessions.Changes(ctx)
	if err != nil {
		return fmt.Errorf("follow the sessions: %w", err)
	}
	session, err := d.sessions.Display(ctx)
	if err != nil {
		return fmt.Errorf("find the display session: %w", err)
	}
	d.session = session
	statuses, err := session.Follow(ctx)
	if err != nil {
		return fmt.Errorf("follow the display session: %w", err)
	}
	ticks, stop, err := d.backlight.Subscribe(ctx)
	if err != nil {
		return fmt.Errorf("watch the backlight: %w", err)
	}
	defer stop()
	if _, err := d.levels(ctx); err != nil {
		return err
	}
	saver, err := d.profile.Saver(ctx)
	if err != nil {
		return fmt.Errorf("follow the power profile: %w", err)
	}
	var sample, step <-chan time.Time
	for {
		var resumed chan error
		select {
		case <-ctx.Done():
			return nil
		case _, ok := <-changes:
			if !ok {
				return ended(ctx, "session")
			}
			if err := d.sameDisplay(ctx); err != nil {
				return err
			}
		case status, ok := <-statuses:
			if !ok {
				return ended(ctx, "display session")
			}
			if err := d.turn(ctx, status); err != nil {
				return err
			}
		case _, ok := <-ticks:
			if !ok {
				return ended(ctx, "backlight")
			}
			if d.foreground {
				if _, _, err := d.observe(ctx, pub); err != nil {
					return err
				}
			}
		case on, ok := <-saver:
			if !ok {
				return ended(ctx, "power profile")
			}
			if err := d.lowPower(ctx, on); err != nil {
				return err
			}
		case reply := <-d.resumes:
			if err := d.resume(ctx, pub); err != nil {
				reply <- err
				return err
			}
			resumed, step, sample = reply, nil, nil
			d.sampled = time.Time{}
		case <-sample:
			if err := d.sample(ctx, pub); err != nil {
				return err
			}
			d.sampled, sample = d.clock.Now(), nil
		case <-step:
			step = nil
			if err := d.step(ctx, pub); err != nil {
				return err
			}
		}
		if len(d.steps) == 0 {
			step = nil
		} else if step == nil {
			step = d.clock.After(d.params.Step)
		}
		if !d.foreground {
			sample = nil
		} else if sample == nil {
			sample = d.clock.After(max(d.sampled.Add(d.params.Interval).Sub(d.clock.Now()), 0))
		}
		if resumed != nil {
			resumed <- nil
		}
	}
}

func ended(ctx context.Context, watch string) error {
	if ctx.Err() != nil {
		return nil
	}
	return fmt.Errorf("the %s watch ended", watch)
}

// estimate announces how lit the room is, unknown while paused, since a
// paused daemon samples nothing.
func (d *Daemon) estimate(pub Publisher, room autobrightness.Room) error {
	if room == d.room {
		return nil
	}
	d.room = room
	return pub.PublishRoom(room)
}

// lowPower dims or undims the target when power-saver starts or ends,
// moving there at once as the daemon's own transition, so the change
// neither counts as someone else's nor waits for the room to change.
func (d *Daemon) lowPower(ctx context.Context, on bool) error {
	if on == d.saver {
		return nil
	}
	d.saver = on
	if !d.foreground || d.owner.State() != autobrightness.Following {
		return nil
	}
	devices, err := d.levels(ctx)
	if err != nil {
		return err
	}
	d.retarget(devices)
	return nil
}

// drivable reports whether the session is active and unlocked, the only
// time the daemon samples, writes or attributes a change.
func drivable(status logind.Status) bool { return status.Active && !status.Locked }

// turn takes the session's new status. A session that comes back is
// resolved again: logind may have restarted while it was away.
func (d *Daemon) turn(ctx context.Context, status logind.Status) error {
	before := d.foreground
	d.foreground = drivable(status)
	switch {
	case !d.foreground:
		d.steps = nil
	case !before:
		return d.sameDisplay(ctx)
	}
	return nil
}

// sameDisplay stops the daemon once its session is no longer the display
// session.
func (d *Daemon) sameDisplay(ctx context.Context) error {
	current, err := d.sessions.Display(ctx)
	if err != nil {
		return fmt.Errorf("%w: find the display session in place of %s: %w", ErrSessionChanged, d.session.Path(), err)
	}
	if current.Path() != d.session.Path() {
		return fmt.Errorf("%w from %s to %s", ErrSessionChanged, d.session.Path(), current.Path())
	}
	return nil
}

func (d *Daemon) levels(ctx context.Context) ([]backlight.Device, error) {
	devices, err := d.backlight.Devices(ctx)
	if err != nil {
		return nil, fmt.Errorf("read the backlights: %w", err)
	}
	if len(devices) == 0 {
		return nil, errors.New("read the backlights: there is none")
	}
	return devices, nil
}

func raw(devices []backlight.Device) []ambient.Level {
	out := make([]ambient.Level, len(devices))
	for i, dev := range devices {
		out[i] = ambient.Level{Name: dev.Name, Raw: dev.Brightness}
	}
	return out
}

// observe reads the backlights and attributes any change, returning what
// it read and whether they are the daemon's to move. A change made while
// the session is in the background or locked is attributed on its return.
func (d *Daemon) observe(ctx context.Context, pub Publisher) (devices []backlight.Device, ours bool, err error) {
	devices, err = d.levels(ctx)
	if err != nil {
		return nil, false, err
	}
	if d.owner.Settled(raw(devices)) {
		return devices, d.owner.State() == autobrightness.Following, nil
	}
	status, err := d.status(ctx)
	if err != nil {
		return nil, false, err
	}
	if !drivable(status) {
		return devices, false, nil
	}
	if !d.owner.Observe(raw(devices), presence(status)) {
		return devices, d.owner.State() == autobrightness.Following, nil
	}
	state := d.owner.State()
	if state == autobrightness.Paused {
		d.steps = nil
		d.log.Info("the backlight was changed by someone else, pausing automatic brightness", "backlights", raw(devices))
		if err := d.estimate(pub, autobrightness.RoomUnknown); err != nil {
			return nil, false, err
		}
	} else {
		d.log.Info("the backlight is back at its automatic level, following the room again")
		if d.aimed != d.saver {
			d.retarget(devices)
		}
	}
	if err := pub.Publish(state); err != nil {
		return nil, false, err
	}
	return devices, state == autobrightness.Following, nil
}

// status reads the session's status; that of a session which is gone is
// ErrSessionChanged.
func (d *Daemon) status(ctx context.Context) (logind.Status, error) {
	status, err := d.session.Status(ctx)
	if err != nil {
		return logind.Status{}, errors.Join(d.sameDisplay(ctx), fmt.Errorf("read the display session: %w", err))
	}
	return status, nil
}

func presence(status logind.Status) ambient.Presence {
	if status.Idle {
		return ambient.Idle
	}
	return ambient.Attended
}

func (d *Daemon) sample(ctx context.Context, pub Publisher) error {
	devices, ours, err := d.observe(ctx, pub)
	if err != nil || !ours {
		return err
	}
	lux, err := d.light.Sample(ctx)
	if errors.Is(err, ambient.ErrNoSample) {
		d.log.Debug("skipping an ambient light sample", "err", err)
		return nil
	}
	if err != nil {
		return fmt.Errorf("sample the ambient light: %w", err)
	}
	d.smooth = d.smooth.Add(lux, d.clock.Now())
	smoothed, _ := d.smooth.Lux()
	if err := d.estimate(pub, d.params.Room.After(d.room, smoothed)); err != nil {
		return err
	}
	d.follow(devices)
	return nil
}

// retarget starts a transition to the curve's level for the smoothed
// light.
func (d *Daemon) retarget(devices []backlight.Device) {
	if current, target, ok := d.aim(devices); ok {
		d.move(current, target)
	}
}

// follow retargets when the curve's level lies outside the band around
// the current level.
func (d *Daemon) follow(devices []backlight.Device) {
	if current, target, ok := d.aim(devices); ok && ambient.Outside(current, target, d.params.Band) {
		d.move(current, target)
	}
}

// aim is the current level and the curve's level for the smoothed light,
// none before the first sample.
func (d *Daemon) aim(devices []backlight.Device) (current, target float64, ok bool) {
	lux, ok := d.smooth.Lux()
	if !ok {
		return 0, 0, false
	}
	current, _ = backlight.AveragePercentage(devices)
	target = d.params.Curve.Percent(lux)
	if d.saver {
		target = d.params.LowPower.Of(target)
	}
	return current, target, true
}

func (d *Daemon) move(current, target float64) {
	lux, _ := d.smooth.Lux()
	d.log.Debug("moving the backlight", "lux", float64(lux), "from", current, "to", target)
	d.steps, d.aimed = ambient.Steps(current, target, d.params.Steps), d.saver
}

func (d *Daemon) step(ctx context.Context, pub Publisher) error {
	if len(d.steps) == 0 {
		return nil
	}
	devices, ours, err := d.observe(ctx, pub)
	if err != nil || !ours {
		return err
	}
	percent := d.steps[0]
	d.steps = d.steps[1:]
	for _, dev := range devices {
		if err := d.backlight.Set(ctx, dev.Name, percent); err != nil {
			return fmt.Errorf("set backlight %s to %.1f%%: %w", dev.Name, percent, err)
		}
	}
	after, err := d.levels(ctx)
	if err != nil {
		return err
	}
	d.owner.Wrote(raw(after))
	return nil
}

func (d *Daemon) resume(ctx context.Context, pub Publisher) error {
	devices, err := d.levels(ctx)
	if err != nil {
		return err
	}
	if d.owner.Resume(raw(devices)) {
		d.log.Info("handed the backlight back, following the room again")
		if err := pub.Publish(autobrightness.Following); err != nil {
			return err
		}
	}
	d.steps = nil
	if d.foreground {
		d.retarget(devices)
	}
	return nil
}
