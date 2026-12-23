package bitwarden

import (
	"context"
	"errors"
	"time"

	"github.com/stubbedev/lys/lib/timerfd"
	"github.com/stubbedev/lys/secrets/internal/deadline"
	"github.com/stubbedev/lys/secrets/vault"
)

// Policy is how the open vault is kept: locked once unused for
// LockAfter (0 never), synced every SyncInterval (0 only on unlock and
// when asked).
type Policy struct {
	LockAfter, SyncInterval time.Duration
}

// Keep upholds p until ctx ends. A periodic sync that fails is
// reported to failed once per run of failures, and every time it logs
// the account out.
func (s *Service) Keep(ctx context.Context, p Policy, failed func(error)) {
	u := upkeep{s: s, policy: p, failed: failed}
	due := deadline.New(s.timer)
	for {
		u.await(due)
		select {
		case <-ctx.Done():
			return
		case <-s.keepWake:
		case <-s.timer.C():
			due.Fired()
			u.run(ctx, s.timer.Now())
		}
	}
}

// upkeep is Keep's state: when it last tried to sync, and whether the
// periodic syncs keep failing.
type upkeep struct {
	s           *Service
	policy      Policy
	failed      func(error)
	lastAttempt timerfd.Boot
	failing     bool
}

// await has due fire once run has something to do, and not at all while the
// vault is closed or syncing, whose end wakes Keep. A touch since then only
// makes run find the lock not yet due. A vault nothing would wake Keep to
// lock is locked now.
func (u *upkeep) await(due *deadline.Deadline) {
	use := u.s.usage()
	lockAt, locks := use.lastUse.Add(u.policy.LockAfter), use.open && u.policy.LockAfter > 0
	at, syncs := syncAt(use, u.policy.SyncInterval, u.lastAttempt)
	if syncs && (!locks || at < lockAt) {
		if err := due.By(at); err != nil {
			u.s.logf("bitwarden: the vault will not sync by itself: %v", err)
		}
	}
	if !locks {
		return
	}
	if err := due.By(lockAt); err != nil {
		u.s.logf("bitwarden: locked the vault, which would not lock by itself: %v", err)
		u.s.Lock()
	}
}

// run locks the vault once unused for LockAfter and syncs it every
// SyncInterval, counted from the last sync or the last attempt, so a
// server that is down is retried once an interval.
func (u *upkeep) run(ctx context.Context, now timerfd.Boot) {
	if u.policy.LockAfter > 0 {
		u.s.lockIdle(u.policy.LockAfter)
	}
	if !syncDue(u.s.usage(), u.policy.SyncInterval, u.lastAttempt, now) {
		return
	}
	u.lastAttempt = now
	u.report(u.s.Sync(ctx))
}

// report passes on the first failure of a run of periodic syncs and a
// forced logout.
func (u *upkeep) report(err error) {
	switch {
	case err == nil:
		u.failing = false
		return
	case errors.Is(err, vault.ErrLoginRequired):
		u.failing = false
	case u.failing:
		u.s.logf("bitwarden: periodic sync: %v", err)
		return
	default:
		u.failing = true
	}
	u.s.logf("bitwarden: periodic sync: %v", err)
	u.failed(err)
}

// usage is when the vault was last used and synced, whether it is open to
// lock, and whether it can be synced now.
type usage struct {
	open, syncable    bool
	lastUse, lastSync timerfd.Boot
}

// syncAt is when an open vault is due its periodic sync, false when
// none is coming.
func syncAt(use usage, every time.Duration, lastAttempt timerfd.Boot) (timerfd.Boot, bool) {
	if every == 0 || !use.syncable {
		return 0, false
	}
	return max(use.lastSync, lastAttempt).Add(every), true
}

// syncDue reports whether an open vault is due its periodic sync.
func syncDue(use usage, every time.Duration, lastAttempt, now timerfd.Boot) bool {
	at, ok := syncAt(use, every, lastAttempt)
	return ok && now >= at
}
