package lock

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/stubbedev/memory-go"
	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/imagedecode"
	"github.com/stubbedev/lys/desktop/logging"
	"github.com/stubbedev/lys/desktop/outputsize"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/lockclient"
	"github.com/stubbedev/lys/desktop/shell/lockview"
	"github.com/stubbedev/lys/desktop/shell/reveal"
	"github.com/stubbedev/lys/desktop/useraccount"
	"github.com/stubbedev/lys/lib/logind"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/wallclock"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/login/dmsocket"
	"github.com/stubbedev/lys/login/internal/accounts"
	"github.com/stubbedev/lys/login/internal/auth"
	"github.com/stubbedev/lys/login/internal/layouts"
	"github.com/stubbedev/lys/login/program"
	"github.com/stubbedev/lys/ui/app"
)

// Errors Run ends with, which `lys-login lock` maps to lockclient's exit
// codes.
var (
	ErrHeld         = errors.New("lock: another lys-login holds the session locked")
	ErrRefused      = errors.New("lock: the session was not locked")
	ErrStandbyEnded = errors.New("lock: the standby ended before a lock was asked for")
)

// Run is `lys-login lock`: it locks the session with the login screen in
// its lock mode and returns once it unlocks, by password or by logind's
// Unlock. It writes the lines of the lockclient contract to stdout. One
// lys-login per session holds the lock: a second Run returns ErrHeld.
//
// With standby, `lys-login lock --standby`, it makes everything a lock
// needs first, its connection, fonts, theme and background, and locks only
// when standby yields lockclient.StandbyLockLine, so the lock that follows
// costs no start. A standby that ends before that line returns
// ErrStandbyEnded without having locked; once the line came, standby is
// read no more, so the shell that held it may go away.
func Run(cfg *config.Config, stdout io.Writer, standby io.Reader, vaultHelper []string) error {
	vu := newVaultUnlock(cfg.Bitwarden.UnlockWithSession, vaultHelper)
	defer vu.wait()
	verified := auth.NewVerified(vu.start)
	defer verified.Wait()
	release := func() {}
	defer func() { release() }()
	if standby == nil {
		held, err := holdSession(xdg.OS)
		if err != nil {
			return err
		}
		release = held
	}
	app.SetLogger(logging.Library())
	sess, err := app.Connect()
	if err != nil {
		return fmt.Errorf("lock: connect: %w", err)
	}
	defer sess.Close()
	backdrops, err := lockview.SystemBackdrops()
	if err != nil {
		log.Printf("lock: every lock makes the background anew: %v", err)
	}
	var backdropMem memory.Shared
	preparedFor := outputsize.Devices(sess.Outputs())
	prepare := backdrops.Start
	if standby != nil {
		prepare = backdrops.StandBy
	}
	prepared := prepare(&backdropMem, cfg.Login, cfg.Wallpaper.Wallpaper, preparedFor)
	defer func() {
		if err := prepared.Discard(); err != nil {
			log.Printf("lock: freeing the background never shown: %v", err)
		}
	}()
	a := app.NewApplication(sess)
	a.SetPopoverMotion(reveal.PopoverMotion(cfg.Animations))
	defer apptheme.Setup(a)()
	base, err := app.Font(cfg.General.FontSans, 16)
	if err != nil {
		return fmt.Errorf("lock: font %q: %w", cfg.General.FontSans, err)
	}
	wall, err := wallclock.NewSystemClock(a.Invoke, wallclock.LocaltimePath)
	if err != nil {
		return fmt.Errorf("lock: %w", err)
	}
	defer func() {
		if err := wall.Close(); err != nil {
			log.Printf("lock: close the clock: %v", err)
		}
	}()
	lines := newLatest("the reader of the lock's state", func(line string) {
		if _, err := fmt.Fprintln(stdout, line); err != nil {
			log.Printf("lock: tell the shell the session is %s: %v", line, err)
		}
	})
	defer func() { lines.drain(time.After(drainWait)) }()
	var s *Screen
	ld := connectLogind(func(e logind.Event) { a.Invoke(func() { s.onLogind(e) }) })
	defer ld.close()
	hints := newLatest("logind", func(locked bool) {
		session := ld.wait()
		if session == nil {
			return
		}
		if err := session.SetLockedHint(ld.life, locked); err != nil {
			log.Printf("lock: SetLockedHint failed (non-fatal): %v", err)
		}
	})
	defer func() { hints.drain(time.After(drainWait)) }()
	watches := &busWatches{invoke: a.Invoke}
	defer watches.wait()
	deps := Deps{
		Locker: appLocker{a: a},
		Loop:   a,
		Now:    wall.Now,
		Wall:   wall,
		NewTimer: func(fn func()) Timer {
			t := time.AfterFunc(time.Hour, func() { a.Invoke(fn) })
			t.Stop()
			return runtimeTimer{t}
		},
		Auth: func(service string, onEvent func(auth.Event)) authHandle {
			return auth.Spawn(auth.NewPAM(service, verified), auth.CurrentUsername(), onEvent)
		},
		Backdrops: backdrops,
		Prepared:  prepared,
		Outputs:   func() []image.Point { return outputsize.Devices(sess.Outputs()) },
		Forget:    a.ForgetImage,
		Tell:      lines.set,
		OnEnded:   a.Quit,
		OnCapsLock: func(fn func(on bool)) func() {
			return a.OnLocks(func(l app.Locks) { fn(l.Caps) })
		},
		SetLockedHint:    hints.set,
		Media:            newSessionMedia(watches, cfg.Media),
		Events:           newSessionEvents(watches, time.Now),
		Battery:          watches.battery(dialSystemBus),
		Fingerprint:      watches.fingerprint(auth.CurrentUsername()),
		OnKeyboardLayout: a.OnKeyboardLayout,
		NextLayout:       layouts.Switcher("lock", wmclient.Session(os.Getenv)),
		LabelLayouts:     layouts.LabeledOnSystem,
		SwitchUser:       switchUser(cfg.Login.Lock.ShowSwitchUser),
	}
	account := sessionAccount()
	styles, err := config.Dir(os.Getenv)
	if err != nil {
		log.Printf("lock: user styles disabled: %v", err)
	}
	s = New(cfg, account.RealName, app.FontFallback(base), apptheme.NewWithUserStyles(cfg, styles).Sheet, deps)
	defer s.stopWatches()
	scale := lockview.MaxScale(sess.Outputs())
	go func() {
		if img := lockview.AvatarPicture(imagedecode.Open, account.Avatar, scale); img != nil {
			a.Invoke(func() { s.SetPicture(img) })
		}
	}()
	lock := func() error {
		if err := s.Lock(); err != nil {
			return fmt.Errorf("%w: %w", ErrRefused, err)
		}
		return nil
	}
	// The lock is requested before the loop runs: Run returns at once
	// while there is neither a window nor a lock to drive.
	var asked error
	if standby == nil {
		if err := lock(); err != nil {
			return err
		}
	} else {
		asked = ErrStandbyEnded
		idle := a.Hold()
		log.Print("lock: standing by")
		go func() {
			told := awaitStandbyLock(standby)
			a.Invoke(func() {
				defer idle()
				if !told {
					return
				}
				if release, asked = holdSession(xdg.OS); asked != nil {
					release = func() {}
					return
				}
				if !slices.Equal(preparedFor, outputsize.Devices(sess.Outputs())) {
					if err := s.d.Prepared.Discard(); err != nil {
						log.Printf("lock: freeing the background made for other outputs: %v", err)
					}
					s.d.Prepared = nil
				}
				asked = lock()
			})
		}()
	}
	if err := a.Run(); err != nil && !errors.Is(err, app.ErrClosed) {
		return fmt.Errorf("lock: %w", err)
	}
	if asked != nil {
		return asked
	}
	if !s.unlocked {
		return ErrRefused
	}
	// The end of the loop settled the unlock with the compositor. The next
	// lock starts on this line, so the session has to be free by then.
	release()
	lines.set(lockclient.UnlockedLine)
	return nil
}

// onLogind follows what logind sends about the session: an Unlock, a Lock
// that comes while an unlock is under way, and a LockedHint cleared behind
// the lock's back.
func (s *Screen) onLogind(e logind.Event) {
	switch e := e.(type) {
	case logind.Unlocked:
		if s.Locked() {
			s.ForceUnlock()
		}
	case logind.Locked:
		if s.leaving {
			s.cancelExit()
		}
	case logind.LockedHintChanged:
		if !e.Locked {
			s.LockedHintCleared()
		}
	}
}

// awaitStandbyLock reads standby until the line that asks for the lock,
// and reports whether it came before standby ended.
func awaitStandbyLock(standby io.Reader) bool {
	sc := bufio.NewScanner(standby)
	for sc.Scan() {
		if sc.Text() == lockclient.StandbyLockLine {
			return true
		}
	}
	return false
}

// sessionAccount is the account the lock asks for. A lock must lock even
// when the account cannot be looked up, so that shows the login name
// with no picture.
func sessionAccount() useraccount.Account {
	account, err := useraccount.Current()
	if err != nil {
		name := auth.CurrentUsername()
		log.Printf("lock: %v; showing the login name %q without a picture", err, name)
		return useraccount.Account{Name: name, RealName: name}
	}
	return account
}

// pendingLogind is the user's logind session being resolved off the way of
// the lock: a system bus that does not answer must not hold the session
// unlocked, so the lock goes ahead and what needs logind waits for it, each
// step bounded by logind.CallTimeout. Its calls and its watch end with close.
type pendingLogind struct {
	life    context.Context
	end     context.CancelFunc
	done    chan struct{}
	conn    *dbus.Conn
	session *logind.Session
	watch   *logind.Watch
}

// connectLogind resolves the session and runs handle, on a watch goroutine,
// for every signal logind sends about it until close. The session counts as
// resolved once the watch is up, so handle hears of every change made after
// what this process tells logind.
func connectLogind(handle func(logind.Event)) *pendingLogind {
	life, end := context.WithCancel(context.Background())
	p := &pendingLogind{life: life, end: end, done: make(chan struct{})}
	go func() {
		defer close(p.done)
		conn, err := logind.Dial(life)
		if err != nil {
			log.Printf("lock: logind unavailable: %v", err)
			return
		}
		session, err := logind.NewManager(conn).GetSession(life, logind.AutoSession)
		if err != nil {
			log.Printf("lock: logind unavailable: %v", err)
			_ = conn.Close()
			return
		}
		p.conn, p.session = conn, &session
		p.watch, err = session.Watch(life, func(e logind.Event, err error) {
			if err != nil {
				log.Printf("lock: %v", err)
				return
			}
			handle(e)
		})
		if err != nil {
			log.Printf("lock: logind Unlock unavailable: %v", err)
		}
	}()
	return p
}

// wait is the session once resolved, nil without logind.
func (p *pendingLogind) wait() *logind.Session {
	<-p.done
	return p.session
}

// close ends every call and watch and drops the connection.
func (p *pendingLogind) close() {
	p.end()
	<-p.done
	if p.watch != nil {
		if err := p.watch.Stop(); err != nil {
			log.Printf("lock: logind Unlock no longer followed: %v", err)
		}
	}
	if p.conn != nil {
		_ = p.conn.Close()
	}
}

// runtimeTimer is a time.Timer as a Timer.
type runtimeTimer struct{ t *time.Timer }

func (r runtimeTimer) Reset(d time.Duration) { r.t.Reset(d) }
func (r runtimeTimer) Stop()                 { r.t.Stop() }

// holdSession takes the session's lys-login lock file under env's
// $XDG_RUNTIME_DIR/lys-login, held until the returned release; another
// holder is ErrHeld. Without a runtime dir there is no session to share
// it with: the lock goes ahead unguarded, and the log says so.
func holdSession(env xdg.Env) (release func(), err error) {
	dir, ok := env.RuntimeDir(program.Login)
	if !ok {
		log.Print("lock: XDG_RUNTIME_DIR is not an absolute path; locking without the one-lock-per-session guard")
		return func() {}, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("lock: create %s: %w", dir, err)
	}
	f, err := os.OpenFile(filepath.Join(dir, "lock.lock"), os.O_RDWR|os.O_CREATE, 0o600) //nolint:gosec // our own runtime file
	if err != nil {
		return nil, fmt.Errorf("lock: open the session lock file: %w", err)
	}
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		_ = f.Close()
		if errors.Is(err, unix.EWOULDBLOCK) {
			return nil, ErrHeld
		}
		return nil, fmt.Errorf("lock: take the session lock file: %w", err)
	}
	return func() { _ = f.Close() }, nil
}

func switchUser(shown bool) func() {
	if !shown {
		return nil
	}
	if users := accounts.Read(); len(users) < 2 {
		return nil
	}
	if _, err := os.Stat(dmsocket.Switch.Path(dmsocket.DefaultRuntimeDir)); err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			log.Printf("lock: no Switch user: %v", err)
		}
		return nil
	}
	return func() {
		go func() {
			if _, err := dmsocket.Switch.Send(context.Background(), dmsocket.DefaultRuntimeDir, dmsocket.SwitchRequest{}); err != nil {
				log.Printf("lock: switch user: %v", err)
			}
		}()
	}
}
