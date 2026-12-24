package idle

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"sync"
	"time"

	"github.com/stubbedev/lys/desktop/service/idle/idlepolicy"
	"github.com/stubbedev/lys/lib/logind"
	"github.com/stubbedev/lys/shell/internal/clock"
	"github.com/stubbedev/lys/ui/identity"
)

// sleepWho is the inhibitor's owner as `systemd-inhibit --list` shows it.
const sleepWho = identity.Name

const sleepWhy = "Lock the screen before sleep"

// sleepLockWait is how long a sleep is held for the lock screen, counted on
// the clock LockBeforeSleep is given; logind's own InhibitDelayMaxSec bounds
// the whole delay.
const sleepLockWait = 5 * time.Second

var errLockUnconfirmed = fmt.Errorf("no LockedHint within %v", sleepLockWait)

// LockBeforeSleep holds a logind delay inhibitor on sleep, and when the
// system is about to sleep has the session locked and lets go of the
// inhibitor, under idlepolicy.SleepAwaitsLock once the lock screen has set
// LockedHint, so the machine wakes locked, or sleepLockWait has passed. On
// wake it takes the inhibitor again. It returns once the signal is watched
// and the inhibitor held; stop ends it and lets go of the inhibitor. Under
// idlepolicy.SleepAsIs it does nothing.
func LockBeforeSleep(login Login, lock idlepolicy.SleepLock, clk clock.Clock) (stop func(), err error) {
	if lock == idlepolicy.SleepAsIs {
		return func() {}, nil
	}
	l := &sleepLock{login: login, lock: lock, clock: clk}
	life, end := context.WithCancel(context.Background())
	w, err := login.Session.Watch(life, func(e logind.Event, err error) {
		if err != nil {
			log.Printf("idle: lock before sleep: %v", err)
			return
		}
		if s, ok := e.(logind.Sleep); ok {
			l.follow(life, s)
		}
	})
	if err != nil {
		end()
		return nil, fmt.Errorf("idle: watch PrepareForSleep: %w", err)
	}
	inhibitor, err := inhibitSleep(life, login.Manager)
	if err != nil {
		end()
		return nil, fmt.Errorf("idle: lock before sleep: %w", errors.Join(err, w.Stop()))
	}
	l.hold(inhibitor)
	return func() {
		end()
		if err := w.Stop(); err != nil {
			log.Printf("idle: lock before sleep: %v", err)
		}
		l.hold(nil)
	}, nil
}

type sleepLock struct {
	login Login
	lock  idlepolicy.SleepLock
	clock clock.Clock

	mu        sync.Mutex
	inhibitor *os.File
}

func (l *sleepLock) hold(inhibitor *os.File) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.inhibitor != nil {
		_ = l.inhibitor.Close()
	}
	l.inhibitor = inhibitor
}

func (l *sleepLock) holding() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.inhibitor != nil
}

func (l *sleepLock) follow(ctx context.Context, s logind.Sleep) {
	if s.Start {
		l.lockForSleep(ctx)
		l.hold(nil)
		return
	}
	if l.holding() {
		return
	}
	inhibitor, err := inhibitSleep(ctx, l.login.Manager)
	if err != nil {
		log.Printf("idle: lock before sleep: the next sleep will not wait for the lock: %v", err)
		return
	}
	l.hold(inhibitor)
}

func (l *sleepLock) lockForSleep(ctx context.Context) {
	if err := l.login.Session.Lock(ctx); err != nil {
		log.Printf("idle: lock before sleep: %v", err)
		return
	}
	if l.lock != idlepolicy.SleepAwaitsLock {
		return
	}
	waiting, giveUp := context.WithCancelCause(ctx)
	defer giveUp(nil)
	disarm := l.clock.AfterFunc(sleepLockWait, func() { giveUp(errLockUnconfirmed) })
	defer disarm()
	if err := l.login.Session.WaitLocked(waiting); err != nil {
		if cause := context.Cause(waiting); cause != nil {
			err = cause
		}
		log.Printf("idle: lock before sleep: the lock screen never confirmed: %v", err)
	}
}

func inhibitSleep(ctx context.Context, m logind.Manager) (*os.File, error) {
	return m.Inhibit(ctx, logind.InhibitSleep, sleepWho, sleepWhy, logind.InhibitDelay)
}
