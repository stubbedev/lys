// Package lockclient is the shell's side of locking: it owns the
// triggers (logind's Lock signal, `lysctl session lock`, lock-on-start, and a
// lock found held at startup) and answers each by starting `lys-login
// lock`, the login screen in its lock mode, as a process of its own. The
// shell links no lock screen code; the lock outlives a shell restart in a
// scope of its own, and a lock process that dies with the session still
// locked is started again.
//
// A lock that had to start its process first showed nothing for as long as
// that took, so the client keeps one waiting: `lys-login lock --standby`
// has its connection, fonts, theme and background made and locks when told
// to. Each lock uses one up and the next is started when it ends.
package lockclient

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/logind"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/login/program"
)

// The `lys-login lock` contract: the lines it prints on stdout, and its
// exit codes beyond 0 (unlocked) and 1 (failed).
const (
	// LockedLine: the compositor confirmed the lock, or a lock asked for
	// while it was being taken down kept it.
	LockedLine = "locked"
	// UnlockingLine: the lock is being taken down, and still holds.
	UnlockingLine = "unlocking"
	// UnlockedLine: the compositor has unlocked the session and another
	// lys-login can lock it; what is left of the process is cleaning up.
	UnlockedLine = "unlocked"
	// ExitHeld: another lys-login already holds the session locked.
	ExitHeld = 3
	// ExitRefused: the lock never took (disabled, or the compositor
	// refused it, for which ErrNotTaken is the answer).
	ExitRefused = 4
)

// The standby contract: `lys-login lock --standby` makes everything a lock
// needs and waits on its stdin; StandbyLockLine there locks, and the end of
// its stdin before that line ends it unlocked.
const (
	StandbyFlag     = "--standby"
	StandbyLockLine = "lock"
)

// The respawn budget: a lock process that keeps dying is started again
// at most maxRespawns times in respawnWindow, so a broken install cannot
// spin.
const (
	maxRespawns   = 3
	respawnWindow = time.Minute
)

// ErrDisabled is a lock asked for while the config turns locking off.
var ErrDisabled = dbusx.ErrRefused.Errorf("locking is disabled in the config (login.lock.enabled)")

// ErrNotTaken is a lock whose process ended with ExitRefused.
var ErrNotTaken = dbusx.ErrRefused.Errorf("the compositor did not lock the session (see lys-login's log)")

var (
	errNoLogind = errors.New("logind not connected")
	errStopped  = errors.New("the shell stopped before the session was locked")
)

// Client starts and follows the lock process.
type Client struct {
	// program is lys-login's name on the PATH, or a path.
	program string
	enabled func() bool
	// onLocked runs when the compositor confirms a lock this client
	// started (the vault locks with the session).
	onLocked func()
	// onUnlocked runs when the lock process this client started is gone for
	// good; nil without a watcher.
	onUnlocked func()
	// locked reports logind's LockedHint; nil without logind.
	locked func() (bool, error)
	// start starts a command and returns its stdout; tests swap it.
	start func(cmd *exec.Cmd) (io.Reader, error)
	now   func() time.Time

	// stamp names the config in force, so that a standby made under an
	// earlier one is not asked to lock; nil for a config that never changes.
	stamp func() any

	mu sync.Mutex
	// lock is the lock under way or held; nil when there is none.
	lock *attempt
	// next is a lock asked for while lock was being taken down, started once
	// the session is unlocked.
	next *attempt
	// warm: Warm was asked for, so a standby is kept waiting from then on.
	warm bool
	// cooled: the client stopped, and Warm starts nothing any more.
	cooled   bool
	waiting  *standby
	respawns []time.Time
}

// attempt is one lock, from its request until the session is unlocked or its
// process is gone for good; the processes started in place of one that died
// belong to it.
type attempt struct {
	// leaving: the lock is being taken down.
	leaving bool
	// known closes once it is known whether the session got locked, and err
	// is why it did not.
	known chan struct{}
	err   error
}

func newAttempt() *attempt { return &attempt{known: make(chan struct{})} }

// settle records how the attempt went, under the client's mu. Only the
// first word counts: a lock that held is not undone by the end of its
// process.
func (a *attempt) settle(err error) {
	select {
	case <-a.known:
	default:
		a.err = err
		close(a.known)
	}
}

func (a *attempt) wait(ctx context.Context) error {
	select {
	case <-a.known:
		return a.err
	case <-ctx.Done():
		return fmt.Errorf("the lock screen has not confirmed the lock: %w", ctx.Err())
	}
}

// standby is a lock process that has made everything a lock needs and
// waits to be told to lock.
type standby struct {
	in    io.WriteCloser
	stamp any
	// asked: the standby was told to lock, and is the lock process now.
	asked bool
}

// New is a client for the lys-login on the PATH, which lys-login's own
// package installs, started through spawner.
func New(spawner *spawn.Spawner, enabled func() bool, onLocked func(), locked func() (bool, error)) *Client {
	return &Client{
		program: program.Login, enabled: enabled, onLocked: onLocked, locked: locked,
		start: func(cmd *exec.Cmd) (io.Reader, error) { return startScoped(spawner, cmd) }, now: time.Now,
	}
}

// startScoped starts cmd through spawner in a scope of its own under the
// session slice, so restarting the shell's unit does not end the lock and
// memory pressure on the user's apps does not end it either; its log goes
// to the shell's.
func startScoped(spawner *spawn.Spawner, cmd *exec.Cmd) (io.Reader, error) {
	cmd.Stderr = os.Stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := spawner.Scoped(cmd, program.Login, spawn.SessionSlice); err != nil {
		return nil, err
	}
	return out, nil
}

// Lock locks the session and returns once the compositor has confirmed it
// or another lys-login turns out to hold it, else with why the session is
// not locked: ErrDisabled for locking turned off in the config, ErrNotTaken
// for a compositor that refused. A lock already under way answers for this
// one too.
func (c *Client) Lock(ctx context.Context) error {
	a, err := c.begin()
	if err != nil {
		return err
	}
	return a.wait(ctx)
}

// begin starts a lock, or returns the one under way or held. A lock that is
// being taken down does not count: the one that follows it is returned.
func (c *Client) begin() (*attempt, error) {
	if !c.enabled() {
		return nil, ErrDisabled
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	switch {
	case c.lock == nil:
		a := newAttempt()
		return a, c.startLocked(a)
	case !c.lock.leaving:
		return c.lock, nil
	case c.next == nil:
		c.next = newAttempt()
	}
	return c.next, nil
}

// startLocked locks for a through the standby that waits for it, or starts a
// lock process when none waits or the config changed since it was made.
func (c *Client) startLocked(a *attempt) error {
	if !c.askStandbyLocked() {
		if err := c.spawnLocked(); err != nil {
			return err
		}
	}
	c.lock = a
	return nil
}

// lockFor locks for a trigger nobody waits on an answer from, without
// waiting for the lock itself. With locking disabled another locker may
// answer the same trigger, so a refusal is logged and the shell goes on.
func (c *Client) lockFor(trigger string) {
	if _, err := c.begin(); err != nil {
		log.Printf("lock: %s: %v", trigger, err)
	}
}

// Warm starts a standby, so that the next Lock costs no start, unless one
// waits, a lock process runs, locking is disabled in the config or the
// client stopped. Start leaves it to its caller, which warms once its own
// start is done: the standby makes a whole lock screen.
func (c *Client) Warm() {
	if !c.enabled() {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cooled {
		return
	}
	c.warm = true
	c.warmLocked()
}

func (c *Client) warmLocked() {
	if !c.warm || c.lock != nil || c.waiting != nil {
		return
	}
	cmd := exec.Command(c.program, "lock", StandbyFlag) //nolint:gosec // lys-login, resolved beside the shell
	in, err := cmd.StdinPipe()
	if err != nil {
		log.Printf("lock: no standby, so the next lock starts cold: %v", err)
		return
	}
	out, err := c.start(cmd)
	if err != nil {
		log.Printf("lock: cannot start %s lock %s, so the next lock starts cold: %v", c.program, StandbyFlag, err)
		return
	}
	sb := &standby{in: in}
	if c.stamp != nil {
		sb.stamp = c.stamp()
	}
	c.waiting = sb
	go c.follow(cmd, out, sb)
}

// askStandbyLocked tells the waiting standby to lock and reports whether
// it is the lock process now. One made under another config, or one that
// cannot be told, is ended by closing its stdin.
func (c *Client) askStandbyLocked() bool {
	sb := c.waiting
	if sb == nil {
		return false
	}
	c.waiting = nil
	if c.stamp != nil && c.stamp() != sb.stamp {
		_ = sb.in.Close()
		return false
	}
	if _, err := io.WriteString(sb.in, StandbyLockLine+"\n"); err != nil {
		log.Printf("lock: the standby cannot be told to lock, starting a lock process instead: %v", err)
		_ = sb.in.Close()
		return false
	}
	sb.asked = true
	return true
}

// cool ends the standby that waits and the wait for a lock not confirmed
// yet, for a client that is stopping.
func (c *Client) cool() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.warm, c.cooled = false, true
	if sb := c.waiting; sb != nil {
		c.waiting = nil
		_ = sb.in.Close()
	}
	for _, a := range []*attempt{c.lock, c.next} {
		if a != nil {
			a.settle(errStopped)
		}
	}
}

func (c *Client) spawnLocked() error {
	cmd := exec.Command(c.program, "lock") //nolint:gosec // lys-login, resolved beside the shell
	out, err := c.start(cmd)
	if err != nil {
		return fmt.Errorf("start %s lock: %w", c.program, err)
	}
	go c.follow(cmd, out, nil)
	return nil
}

// errNeverLocked is a lock process that was done without the locked line.
var errNeverLocked = errors.New("lys-login ended without locking the session")

// follow reads the lock process's stdout until it exits, then decides on
// a respawn. sb is the standby the process started as, nil for one that
// locked at once. After its unlocked line the process is no lock any more,
// and its end decides nothing.
func (c *Client) follow(cmd *exec.Cmd, out io.Reader, sb *standby) {
	unlocked := false
	sc := bufio.NewScanner(out)
	for sc.Scan() {
		if c.waits(sb) {
			log.Printf("lock: a standby said %q before it was told to lock", sc.Text())
			continue
		}
		switch sc.Text() {
		case LockedLine:
			c.confirmed()
		case UnlockingLine:
			c.leaving()
		case UnlockedLine:
			unlocked = true
			c.ended(errNeverLocked)
		}
	}
	err := cmd.Wait()
	if unlocked {
		if err != nil {
			log.Printf("lock: lys-login lock failed after it unlocked the session: %v", err)
		}
		return
	}
	if sb != nil && c.standbyEnded(sb, err) {
		return
	}
	var exit *exec.ExitError
	switch {
	case err == nil:
		c.ended(errNeverLocked)
		return
	case errors.As(err, &exit) && exit.ExitCode() == ExitHeld:
		log.Printf("lock: another lys-login already holds the session locked")
		c.ended(nil)
		return
	case errors.As(err, &exit) && exit.ExitCode() == ExitRefused:
		log.Printf("lock: %v", ErrNotTaken)
		c.ended(ErrNotTaken)
		return
	}
	err = fmt.Errorf("lys-login lock ended: %w", err)
	log.Printf("lock: %v", err)
	if !c.stillLocked() {
		c.ended(err)
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.mayRespawn() {
		log.Printf("lock: lys-login lock died %d times within %s; not starting it again", maxRespawns, respawnWindow)
		c.overLocked(err)
		return
	}
	log.Printf("lock: the session is still locked; re-acquiring")
	c.stayLocked()
	if err := c.spawnLocked(); err != nil {
		log.Printf("lock: not re-acquired: %v", err)
		c.overLocked(err)
	}
}

// leaving marks the lock as being taken down.
func (c *Client) leaving() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lock.leaving = true
}

// stayLocked has the lock go on that was being taken down, for whoever asked
// for the one after it as well.
func (c *Client) stayLocked() {
	if c.next != nil {
		c.lock, c.next = c.next, nil
	}
	c.lock.leaving = false
}

// confirmed answers whoever waits for the lock before it runs onLocked,
// which may take its time.
func (c *Client) confirmed() {
	c.mu.Lock()
	c.stayLocked()
	c.lock.settle(nil)
	c.mu.Unlock()
	if c.onLocked != nil {
		c.onLocked()
	}
}

// waits reports whether sb is a standby that was not told to lock.
func (c *Client) waits(sb *standby) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return sb != nil && !sb.asked
}

// standbyEnded handles the exit of a standby that was never told to lock
// and reports whether sb was one. A standby this client did not end itself
// is started again within the respawn budget.
func (c *Client) standbyEnded(sb *standby, err error) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if sb.asked {
		return false
	}
	if c.waiting != sb {
		return true
	}
	c.waiting = nil
	log.Printf("lock: the standby ended before a lock was asked for: %v", err)
	if c.mayRespawn() {
		c.warmLocked()
	}
	return true
}

// ended closes the lock that is over, with err as why the session was not
// locked if it never was, and starts the one asked for meanwhile.
func (c *Client) ended(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.overLocked(err)
	c.warmLocked()
}

func (c *Client) overLocked(err error) {
	c.lock.settle(err)
	c.lock = nil
	if c.onUnlocked != nil {
		c.onUnlocked()
	}
	next := c.next
	if next == nil {
		return
	}
	c.next = nil
	if err := c.startLocked(next); err != nil {
		log.Printf("lock: the lock asked for during the unlock: %v", err)
		next.settle(err)
	}
}

// stillLocked reports logind's LockedHint; without logind (or a failed
// read) a dead lock client is assumed to have left the session locked,
// failing secure.
func (c *Client) stillLocked() bool {
	if c.locked == nil {
		return true
	}
	locked, err := c.locked()
	return err != nil || locked
}

// mayRespawn spends one of the respawn budget.
func (c *Client) mayRespawn() bool {
	now := c.now()
	kept := c.respawns[:0]
	for _, t := range c.respawns {
		if now.Sub(t) < respawnWindow {
			kept = append(kept, t)
		}
	}
	c.respawns = kept
	if len(c.respawns) >= maxRespawns {
		return false
	}
	c.respawns = append(c.respawns, now)
	return true
}

// Events is what a shell hears of its locks: Locked once the compositor
// confirms one, Unlocked once the lock process is gone for good.
type Events struct {
	Locked, Unlocked func()
}

// Start runs the triggers for a shell: logind's Lock signal, a lock found
// held at startup (a lock client that died with the session locked), and
// lock-on-start once per login session, over the system bus connection
// system, which stays the caller's (nil leaves logind's triggers off),
// starting the lock processes through spawner and telling on of each
// lock and unlock. It returns at once with the client, for `lys-shell
// lock`, and the stop that ends the logind listener.
func Start(system *dbus.Conn, spawner *spawn.Spawner, current func() *config.Config, on Events) (*Client, func()) {
	var session atomic.Pointer[logind.Session]
	c := New(spawner, func() bool { return current().Login.Lock.Enabled }, on.Locked, func() (bool, error) {
		s := session.Load()
		if s == nil {
			return false, errNoLogind
		}
		return s.LockedHint(context.Background())
	})
	c.onUnlocked = on.Unlocked
	c.stamp = func() any { return current() }
	life, cancel := context.WithCancel(context.Background())
	stop := func() {
		cancel()
		c.cool()
	}
	go func() {
		if current().Login.Lock.LockOnStart && claimLockOnStart(xdg.OS) {
			c.lockFor("lock-on-start")
		}
		if system == nil {
			log.Print("lock: logind unavailable: no system bus")
			return
		}
		s, err := logind.NewManager(system).GetSession(life, logind.AutoSession)
		if err != nil {
			log.Printf("lock: logind unavailable: %v", err)
			return
		}
		session.Store(&s)
		go func() {
			if shouldRelock(s.LockedHint(life)) {
				log.Printf("lock: session was locked at startup (logind LockedHint); re-acquiring")
				c.lockFor("the lock held at startup")
			}
		}()
		w, err := s.Watch(life, func(e logind.Event, err error) {
			if err != nil {
				log.Printf("lock: %v", err)
				return
			}
			if _, ok := e.(logind.Locked); ok {
				c.lockFor("logind's Lock signal")
			}
		})
		if err != nil {
			log.Printf("lock: logind listener unavailable; its triggers are off: %v", err)
			return
		}
		<-w.Done()
		if err := w.Stop(); err != nil {
			log.Printf("lock: logind listener ended; its triggers are off: %v", err)
		}
	}()
	return c, stop
}

// shouldRelock decides from the LockedHint probe whether a fresh shell
// re-acquires the lock: only a confirmed true relocks. False means the
// session was left unlocked, and a failed probe fails soft - an unknown
// state must not lock the user out.
func shouldRelock(locked bool, err error) bool {
	return err == nil && locked
}

// claimLockOnStart claims the once-per-login-session lock-on-start
// gate: true the first time in a session, false on every restart.
// The marker lives in lys-shell's runtime directory under
// XDG_RUNTIME_DIR, which logind clears when the login session ends.
// Without an absolute XDG_RUNTIME_DIR there is no deduplication, so it
// warns and locks: failing secure for an access gate.
func claimLockOnStart(env xdg.Env) bool {
	dir, ok := env.RuntimeDir(identity.Name)
	if !ok {
		log.Printf("lock: XDG_RUNTIME_DIR is %q, not an absolute path; lock-on-start locks on every start of the shell", env(xdg.RuntimeDirEnv))
		return true
	}
	marker := filepath.Join(dir, "lock-on-start.done")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		log.Printf("lock: cannot keep the lock-on-start marker, so every start of the shell locks: %v", err)
		return true
	}
	// O_EXCL is the atomic first-writer-wins test: exactly one shell
	// per session sees success.
	f, err := os.OpenFile(marker, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // our own runtime marker
	if err == nil {
		_ = f.Close()
		return true
	}
	if errors.Is(err, os.ErrExist) {
		return false
	}
	log.Printf("lock: cannot keep the lock-on-start marker, so every start of the shell locks: %v", err)
	return true
}
