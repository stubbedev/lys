package bitwarden

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/timerfd"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/secrets/internal/deadline"
	"github.com/stubbedev/lys/secrets/internal/deadline/deadlinetest"
	"github.com/stubbedev/lys/secrets/secretbus"
	"github.com/stubbedev/lys/secrets/vault"
)

const upkeepNow = timerfd.Boot(100 * time.Hour)

// The periodic sync is due an interval after the last sync or the last
// attempt, whichever is later, and only for a vault that can sync.
func TestSyncDue(t *testing.T) {
	open := usage{open: true, syncable: true, lastSync: upkeepNow.Add(-30 * time.Minute)}
	if !syncDue(open, 30*time.Minute, 0, upkeepNow) {
		t.Error("an open vault synced 30 minutes ago is not due a 30 minute sync")
	}
	for name, c := range map[string]struct {
		use         usage
		every       time.Duration
		lastAttempt timerfd.Boot
	}{
		"interval 0":    {open, 0, 0},
		"too soon":      {open, 31 * time.Minute, 0},
		"not syncable":  {usage{open: true}, 30 * time.Minute, 0},
		"failed lately": {open, 30 * time.Minute, upkeepNow.Add(-time.Minute)},
	} {
		if syncDue(c.use, c.every, c.lastAttempt, upkeepNow) {
			t.Errorf("%s: sync due", name)
		}
	}
}

// The upkeep syncs a due vault and remembers the attempt, then locks it
// once unused for LockAfter; LockAfter 0 never locks.
func TestUpkeepRun(t *testing.T) {
	a := newAccount(t)
	timer := deadlinetest.NewTimer()
	synced := time.Date(2026, 10, 25, 12, 0, 0, 0, time.UTC)
	s := openServiceWith(t, newHome(t), func(c *Config) {
		c.Timer = timer
		c.Now = func() time.Time { return synced }
	})
	if err := s.Login(context.Background(), login(a)); err != nil {
		t.Fatal(err)
	}
	u := upkeep{s: s.Service, policy: Policy{SyncInterval: 30 * time.Minute}, failed: func(err error) { t.Errorf("reported %v", err) }}
	synced = synced.Add(24 * time.Hour)
	timer.Advance(30 * time.Minute)
	u.run(context.Background(), timer.Now())
	if u.lastAttempt != timer.Now() || !s.Status().LastSync.Equal(synced) {
		t.Errorf("due upkeep: attempt %v, last sync %v", u.lastAttempt, s.Status().LastSync)
	}
	syncs := a.syncs()
	timer.Advance(time.Hour)
	u.policy = Policy{}
	u.run(context.Background(), timer.Now())
	if s.Status().State != vault.StateUnlocked || a.syncs() != syncs {
		t.Errorf("a policy of zeros locked or synced: %+v, %d syncs after %d", s.Status(), a.syncs(), syncs)
	}
	u.policy.LockAfter = 15 * time.Minute
	u.run(context.Background(), timer.Now())
	if s.Status().State != vault.StateLocked {
		t.Errorf("an hour unused under a 15 minute lock: %+v", s.Status())
	}
}

// A failing periodic sync is reported once per run of failures, and
// again only after a success; a forced logout always is.
func TestUpkeepReport(t *testing.T) {
	var reported []error
	u := upkeep{s: &Service{logf: t.Logf}, failed: func(err error) { reported = append(reported, err) }}
	u.report(errors.New("connection refused"))
	u.report(errors.New("connection refused"))
	if len(reported) != 1 {
		t.Fatalf("two failures reported %v", reported)
	}
	u.report(nil)
	if len(reported) != 1 {
		t.Errorf("a success reported: %v", reported)
	}
	u.report(errors.New("again"))
	if len(reported) != 2 {
		t.Errorf("a failure after a success was not reported: %v", reported)
	}
	logout := fmt.Errorf("refresh: %w", vault.ErrLoginRequired)
	u.report(logout)
	u.report(logout)
	if len(reported) != 4 || !errors.Is(reported[3], vault.ErrLoginRequired) {
		t.Errorf("forced logouts = %v", reported)
	}
}

// kept is an opened vault under Keep with policy p, its deadlines timed by the timer
// returned.
func kept(t *testing.T, p Policy) (*Service, *account, *deadlinetest.Timer) {
	t.Helper()
	a, timer := newAccount(t), deadlinetest.NewTimer()
	s, err := Open(Config{Dir: t.TempDir(), DeviceName: secretbus.Program, Keychain: newKeychain(), Changed: func() {}, Now: time.Now, Logf: t.Logf, Timer: timer})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.Keep(ctx, p, func(err error) { t.Errorf("reported %v", err) })
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	if err := s.Login(ctx, login(a)); err != nil {
		t.Fatal(err)
	}
	return s, a, timer
}

// awaitArms waits until timer was armed for the last of want, and requires
// that it was armed for want and nothing else.
func awaitArms(t *testing.T, timer *deadlinetest.Timer, want ...timerfd.Boot) {
	t.Helper()
	waittest.Until(t, func() bool { return len(timer.Arms()) >= len(want) }, fmt.Sprintf("Keep to arm for %v", want[len(want)-1]))
	if got := timer.Arms(); !slices.Equal(got, want) {
		t.Fatalf("Keep armed for %v, want %v", got, want)
	}
}

func (s *Service) locked() bool { return s.Status().State == vault.StateLocked }

// A use of the vault neither wakes Keep nor arms the timer: the deadline
// that was passes, and the one that is gets the next arm.
func TestKeepArmsOnceADeadlineHoweverOftenTheVaultIsUsed(t *testing.T) {
	const after = 15 * time.Minute
	s, a, timer := kept(t, Policy{LockAfter: after})
	first := timer.Now().Add(after)
	awaitArms(t, timer, first)
	for range 14 {
		timer.Advance(time.Minute)
		s.touch()
	}
	second := timer.Now().Add(after)
	awaitArms(t, timer, first)
	timer.Advance(time.Minute)
	awaitArms(t, timer, first, second)
	if s.locked() {
		t.Fatal("locked a minute after a use")
	}
	timer.Advance(after - time.Minute)
	waittest.Until(t, s.locked, "the unused vault to lock")
	awaitArms(t, timer, first, second)

	if err := s.Login(t.Context(), login(a)); err != nil {
		t.Fatal(err)
	}
	awaitArms(t, timer, first, second, timer.Now().Add(after))
}

func TestKeepLocksOnTheResumeFromASuspendLongerThanTheIdleTime(t *testing.T) {
	const after = time.Hour
	s, _, timer := kept(t, Policy{LockAfter: after})
	awaitArms(t, timer, timer.Now().Add(after))
	timer.Advance(9 * time.Hour)
	waittest.Until(t, s.locked, "the vault to lock on the resume")
}

func TestKeepWakesForTheSyncThenForTheLock(t *testing.T) {
	const every, after = 30 * time.Minute, 45 * time.Minute
	s, a, timer := kept(t, Policy{LockAfter: after, SyncInterval: every})
	opened := timer.Now()
	awaitArms(t, timer, opened.Add(every))
	syncs := a.syncs()
	timer.Advance(every)
	awaitArms(t, timer, opened.Add(every), opened.Add(after))
	if got := a.syncs() - syncs; got != 1 {
		t.Errorf("synced %d times at one deadline, want once", got)
	}
	timer.Advance(after - every)
	waittest.Until(t, s.locked, "the unused vault to lock")
	awaitArms(t, timer, opened.Add(every), opened.Add(after))
}

func TestASyncOnRequestPutsOffThePeriodicOne(t *testing.T) {
	const every = 30 * time.Minute
	s, a, timer := kept(t, Policy{SyncInterval: every})
	first := timer.Now().Add(every)
	awaitArms(t, timer, first)
	timer.Advance(20 * time.Minute)
	if err := s.Sync(t.Context()); err != nil {
		t.Fatal(err)
	}
	syncs, second := a.syncs(), timer.Now().Add(every)
	timer.Advance(10 * time.Minute)
	awaitArms(t, timer, first, second)
	if got := a.syncs() - syncs; got != 0 {
		t.Errorf("synced %d times ten minutes after a sync, want none", got)
	}
}

// refusing has timer refuse to be armed for what is ahead of now by any of
// delays.
func refusing(timer *deadlinetest.Timer, delays ...time.Duration) {
	now := timer.Now()
	timer.Refuse(func(at timerfd.Boot) error {
		if slices.Contains(delays, time.Duration(at-now)) {
			return fmt.Errorf("no timer for %v", at)
		}
		return nil
	})
}

func TestADeadlineThatCannotBeArmedLocksTheVaultAndOnlyMissesASync(t *testing.T) {
	const lock, sync = 45 * time.Minute, 30 * time.Minute
	for name, c := range map[string]struct {
		policy  Policy
		refused []time.Duration
		locked  bool
		logged  []string
		armed   []time.Duration
	}{
		"none refused":             {policy: Policy{LockAfter: lock, SyncInterval: sync}, armed: []time.Duration{sync}},
		"the lock":                 {policy: Policy{LockAfter: lock}, refused: []time.Duration{lock}, locked: true, logged: []string{"locked the vault"}},
		"the lock before the sync": {policy: Policy{LockAfter: lock, SyncInterval: time.Hour}, refused: []time.Duration{lock}, locked: true, logged: []string{"locked the vault"}},
		"the sync":                 {policy: Policy{SyncInterval: sync}, refused: []time.Duration{sync}, logged: []string{"will not sync"}},
		"the sync before the lock": {policy: Policy{LockAfter: lock, SyncInterval: sync}, refused: []time.Duration{sync}, logged: []string{"will not sync"}, armed: []time.Duration{lock}},
		"both":                     {policy: Policy{LockAfter: lock, SyncInterval: sync}, refused: []time.Duration{lock, sync}, locked: true, logged: []string{"will not sync", "locked the vault"}},
	} {
		t.Run(name, func(t *testing.T) {
			timer := deadlinetest.NewTimer()
			var logged []string
			s := openedWith(t, newAccount(t), func(cfg *Config) {
				cfg.Timer = timer
				cfg.Logf = func(format string, args ...any) { logged = append(logged, fmt.Sprintf(format, args...)) }
			})
			opened := timer.Now()
			refusing(timer, c.refused...)
			u := upkeep{s: s.Service, policy: c.policy}
			u.await(deadline.New(timer))
			if s.locked() != c.locked {
				t.Errorf("locked = %t, want %t", s.locked(), c.locked)
			}
			if !slices.EqualFunc(logged, c.logged, strings.Contains) {
				t.Errorf("logged %q, want %q", logged, c.logged)
			}
			var armed []time.Duration
			for _, at := range timer.Arms() {
				armed = append(armed, time.Duration(at-opened))
			}
			if !slices.Equal(armed, c.armed) {
				t.Errorf("armed for %v after the login, want %v", armed, c.armed)
			}
		})
	}
}

// Keep arms for the earlier of the lock and the sync, and for nothing while the
// vault is closed or, with no lock to come, syncing.
func TestUpkeepAwait(t *testing.T) {
	const lockAfter, syncEvery = time.Minute, time.Hour
	for name, c := range map[string]struct {
		open, syncing bool
		lockAfter     time.Duration
		lastSync      timerfd.Boot
		want          []timerfd.Boot
	}{
		"closed":                {lockAfter: lockAfter},
		"both at once":          {open: true, lockAfter: lockAfter, lastSync: upkeepNow.Add(-59 * time.Minute), want: []timerfd.Boot{upkeepNow.Add(time.Minute)}},
		"the sync first":        {open: true, lockAfter: lockAfter, lastSync: upkeepNow.Add(-59*time.Minute - time.Second), want: []timerfd.Boot{upkeepNow.Add(time.Minute - time.Second)}},
		"the lock first":        {open: true, lockAfter: lockAfter, lastSync: upkeepNow, want: []timerfd.Boot{upkeepNow.Add(time.Minute)}},
		"syncing, no lock":      {open: true, syncing: true, lastSync: upkeepNow},
		"syncing, lock to come": {open: true, syncing: true, lockAfter: lockAfter, want: []timerfd.Boot{upkeepNow.Add(time.Minute)}},
	} {
		t.Run(name, func(t *testing.T) {
			timer := deadlinetest.NewTimer()
			s := openServiceWith(t, newHome(t), timedBy(timer))
			if c.open {
				s.mu.Lock()
				s.kr = &Keyring{}
				s.lastUse, s.lastSync = upkeepNow, c.lastSync
				s.status = vault.Status{State: vault.StateUnlocked, Syncing: c.syncing}
				s.mu.Unlock()
			}
			u := upkeep{s: s.Service, policy: Policy{LockAfter: c.lockAfter, SyncInterval: syncEvery}}
			u.await(deadline.New(timer))
			if got := timer.Arms(); !slices.Equal(got, c.want) {
				t.Errorf("armed for %v, want %v", got, c.want)
			}
		})
	}
}

func TestTheClockHasNoMonotonicReading(t *testing.T) {
	s := openService(t, newHome(t))
	if now := s.now(); now != now.Round(0) {
		t.Errorf("s.now() = %v carries a monotonic reading, which stops during a suspend", now)
	}
}
