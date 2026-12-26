package dm

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/splashframe"
	"github.com/stubbedev/lys/lib/vtconsole"
	"github.com/stubbedev/lys/lib/xdisplay"
	"github.com/stubbedev/lys/login/greeterconfig"
	"github.com/stubbedev/lys/login/internal/accounts"
	"github.com/stubbedev/lys/login/internal/auth"
	"github.com/stubbedev/lys/login/internal/greeteroptions"
	"github.com/stubbedev/lys/login/internal/keyboard"
	"github.com/stubbedev/lys/login/internal/kiosk"
	"github.com/stubbedev/lys/login/program"
)

// Options configure the daemon.
type Options struct {
	WorkerOptions
	// Self is the lys-login-daemon the workers run.
	Self string
	// GreeterUser is the unprivileged account the greeter runs as.
	GreeterUser string
	// Compositor is the greeter's compositor command, lys-wm; the daemon
	// adds its kiosk config.
	Compositor []string
	// Greeter is the greeter's command line, resolved once here: the
	// greeter is started with all of it said, and the daemon reads the
	// same config and state files.
	Greeter greeteroptions.Options
	// Login is the lys-login the greeter runs.
	Login string
	// RuntimeDir holds the greeter's socket, ApplySocket, CursorSocket
	// and the kiosk config.
	RuntimeDir string
	// CursorDir holds the cursor records the sessions hand over.
	CursorDir string
	// HandOverDir is where the greeter records the frame a session takes its
	// screen over with; empty means the path the session's compositor reads
	// ([splashframe.GreeterFramePath]).
	HandOverDir string
	Keyboard    keyboard.Sources
	Autologin   *Autologin
	Splash      string
	Args        []string
}

type Autologin struct {
	User    string
	Session auth.Session
}

// WorkerMode is the mode the display manager starts itself in for a worker
// that runs a WorkerKind.
const WorkerMode = "worker"

// WorkerKind is what a worker runs: the greeter's compositor or a
// user's session.
type WorkerKind string

const (
	GreeterWorker WorkerKind = "greeter"
	SessionWorker WorkerKind = "session"
)

const greeterShowWait = 30 * time.Second

// StopSignals end a daemon: systemd stops one with SIGTERM and, as the service
// sets SendSIGHUP, SIGHUP right after it, whose default would kill the daemon
// before it could end the session.
var StopSignals = []os.Signal{syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP}

// Run shows the greeter on the VT and starts each session a user logs
// in to, until ctx ends. Meanwhile it takes changes of the login screen
// on ApplySocket from root and from the user whose session runs, and
// that session's cursor on CursorSocket. ready runs once the sockets
// listen, before the first greeter or session starts.
func Run(ctx context.Context, o Options, ready func() error) error {
	return systemHost(o).run(ctx, nil, ready)
}

// handOverDir creates the directory the greeter records the frame it hands
// to the session in, writable by the greeter's user and readable by the
// session's, which is that frame's whole readership. The greeter cannot make
// it: it runs unprivileged under a runtime directory root owns.
func (o Options) handOverDir() error {
	dir := o.HandOverDir
	if dir == "" {
		dir = filepath.Dir(splashframe.GreeterFramePath)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil { //nolint:gosec // the session's user reads the frame in it
		return fmt.Errorf("dm: create %s: %w", dir, err)
	}
	a, err := o.lookupAccount(o.GreeterUser)
	if err != nil {
		return fmt.Errorf("dm: %s, which records the frame a session takes over: %w", dir, err)
	}
	if err := os.Chown(dir, int(a.uid), int(a.gid)); err != nil {
		return fmt.Errorf("dm: give %s to %s, which records the frame a session takes over: %w", dir, o.GreeterUser, err)
	}
	return nil
}

// migrateGreeterRuntime moves the login screen's changes from beside the
// greeter's system config, where lys-login kept them before, to its
// runtime path, before a greeter reads them.
func (o Options) migrateGreeterRuntime() error {
	moved, err := greeterconfig.Migrate(o.Greeter.ConfigPath, o.Greeter.RuntimePath)
	if err != nil {
		return fmt.Errorf("dm: %w", err)
	}
	if moved {
		log.Printf("dm: moved the login screen's changes from beside %s to %s", o.Greeter.ConfigPath, o.Greeter.RuntimePath)
	}
	return nil
}

func alreadyReady() error { return nil }

type console struct {
	activate func(vt int) error
	// showText gives the VT's console its cursor back (true), or clears it and
	// hides the cursor (false).
	showText func(vt int, on bool) error
	say      func(vt int, text string) error
	clearX   func(uid uint32) ([]xdisplay.Number, error)
	clock    clock
	cards    *heldCards
	fbcon    *framebufferConsole
	stop     func(worker int) error
	freeVT   func() (int, io.Closer, error)
	release  func(vt int) error
	lock     func(session string) error
	switchTo func(session string) error
	warnings *log.Logger
}

func systemConsole() console {
	return console{
		activate: activateVT, showText: showVTText, say: sayOnVT, clearX: clearSharedX, clock: systemClock,
		cards: newHeldCards(), fbcon: newFramebufferConsole(vtconsole.System, takeOverOn), stop: stopWorker, freeVT: freeVT, release: disallocateVT,
		lock: lockLogindSession, switchTo: activateLogindSession,
		warnings: newWarningLogger(os.Stderr, os.Getenv(journalStreamEnv)),
	}
}

func clearSharedX(uid uint32) ([]xdisplay.Number, error) {
	return clearStaleX(xdisplay.Root(), uid, pidAlive)
}

// hideText leaves nothing on the kernel's console to see, should it show while
// no compositor holds the VT.
func (c console) hideText(vt int) {
	if err := c.showText(vt, false); err != nil {
		log.Printf("dm: %v", err)
	}
}

type listeners struct {
	apply, cursor, splash, upgrade, switchUser *net.UnixListener
}

func listen(runtimeDir string) (l *listeners, err error) {
	l = &listeners{}
	if l.apply, err = ApplySocket.listen(runtimeDir); err != nil {
		return nil, err
	}
	if l.cursor, err = CursorSocket.listen(runtimeDir); err != nil {
		return nil, errors.Join(err, l.close())
	}
	if l.splash, err = SplashSocket.listen(runtimeDir); err != nil {
		return nil, errors.Join(err, l.close())
	}
	if l.upgrade, err = UpgradeSocket.listen(runtimeDir); err != nil {
		return nil, errors.Join(err, l.close())
	}
	if l.switchUser, err = SwitchSocket.listen(runtimeDir); err != nil {
		return nil, errors.Join(err, l.close())
	}
	return l, nil
}

func (l *listeners) close() error {
	var errs []error
	for _, ln := range []*net.UnixListener{l.apply, l.cursor, l.splash, l.upgrade, l.switchUser} {
		if ln != nil {
			errs = append(errs, ln.Close())
		}
	}
	return errors.Join(errs...)
}

func stopWorker(worker int) error { return syscall.Kill(worker, syscall.SIGTERM) }

// The console ioctls of linux/vt.h, which x/sys/unix does not carry.
const (
	vtActivate   = 0x5606
	vtWaitActive = 0x5607
)

// activateVT switches the console to vt and waits until it shows.
func activateVT(vt int) error {
	tty, err := os.OpenFile(fmt.Sprintf("/dev/tty%d", vt), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		return fmt.Errorf("open VT %d: %w", vt, err)
	}
	defer func() { _ = tty.Close() }()
	fd := int(tty.Fd())
	if err := unix.IoctlSetInt(fd, vtActivate, vt); err != nil {
		return fmt.Errorf("activate VT %d: %w", vt, err)
	}
	if err := unix.IoctlSetInt(fd, vtWaitActive, vt); err != nil {
		return fmt.Errorf("wait for VT %d: %w", vt, err)
	}
	return nil
}

// The console sequences: clear the screen and its scrollback, home, and hide
// or show the cursor.
const (
	vtHideText = "\x1b[2J\x1b[3J\x1b[H\x1b[?25l"
	vtShowText = "\x1b[?25h"
)

// showVTText writes the sequence to the VT's console.
func showVTText(vt int, on bool) error {
	if on {
		return writeVT(vt, vtShowText)
	}
	return writeVT(vt, vtHideText)
}

func sayOnVT(vt int, text string) error {
	return writeVT(vt, vtHideText+strings.ReplaceAll(text, "\n", "\r\n"))
}

func writeVT(vt int, s string) error {
	tty, err := os.OpenFile(fmt.Sprintf("/dev/tty%d", vt), os.O_WRONLY|syscall.O_NOCTTY, 0)
	if err != nil {
		return fmt.Errorf("open VT %d: %w", vt, err)
	}
	defer func() { _ = tty.Close() }()
	if _, err := tty.WriteString(s); err != nil {
		return fmt.Errorf("write to VT %d: %w", vt, err)
	}
	return nil
}

func (o Options) kiosk() kiosk.Sources {
	return kiosk.Sources{ConfigPath: o.Greeter.ConfigPath, RuntimePath: o.Greeter.RuntimePath, StatePath: o.Greeter.StatePath, CursorDir: o.CursorDir, Keyboard: o.Keyboard}
}

type loginMethod int

const (
	passwordLogin loginMethod = iota
	passwordOrFingerprintLogin
	autoLogin
)

func greeterLoginMethod(g config.LoginGreeterConfig) loginMethod {
	if g.Fingerprint {
		return passwordOrFingerprintLogin
	}
	return passwordLogin
}

// pendingLogin is an authenticated login waiting for its session, which its
// worker, if it has one, is already preparing.
type pendingLogin struct {
	w        *worker
	user     string
	existing string
	cmd, env []string
}

type greeted struct {
	login   *pendingLogin
	upgrade *pendingUpgrade
}

func (g greeted) why(err error) string {
	switch {
	case g.login != nil:
		return g.login.user + " logged in"
	case g.upgrade != nil:
		return "an upgrade replaces this program"
	case err != nil:
		return err.Error()
	}
	return "its worker ended"
}

type greeterSeat struct {
	vt       int
	upgrades <-chan *pendingUpgrade
	drain    time.Duration
	existing func(user string) bool
}

type greeterRequests struct {
	greeterSeat
	method loginMethod
}

// greet runs the greeter until a user is authenticated and asks for a
// session, or an upgrade replaces this program, then stops it.
func (o Options) greet(ctx context.Context, seat greeterSeat, handOff func()) (greeted, error) {
	sources := o.kiosk()
	settings := sources.Settings()
	req := greeterRequests{greeterSeat: seat, method: greeterLoginMethod(settings)}
	sock := filepath.Join(o.RuntimeDir, "greeter.sock")
	ln, err := o.listen(sock)
	if err != nil {
		return greeted{}, err
	}
	defer func() { _ = ln.Close() }()
	users := accounts.Read()
	cfg, err := kiosk.Write(o.RuntimeDir, sources.Config(settings, users, o.greeterCommand(accounts.System(accounts.AccountsServiceDir, users))))
	if err != nil {
		return greeted{}, err
	}
	gw := exec.Command(o.Self, o.greeterWorkerArgs(sock, cfg, seat.vt)...) //nolint:gosec // lys-login-daemon itself
	tail := newOutputTail(os.Stderr)
	gw.Stdout, gw.Stderr, gw.WaitDelay = tail, tail, greeterOutputDrain
	if err := gw.Start(); err != nil {
		return greeted{}, fmt.Errorf("start the greeter worker: %w", err)
	}
	exited := make(chan struct{})
	var exitErr error
	go func() {
		exitErr = gw.Wait()
		if err := tail.flush(); err != nil {
			log.Printf("dm: forward the greeter's last output: %v", err)
		}
		close(exited)
	}()
	conns, done := make(chan net.Conn), make(chan struct{})
	defer close(done)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			select {
			case conns <- c:
			case <-done:
				_ = c.Close()
				return
			}
		}
	}()
	g, err := o.serveConns(ctx, conns, exited, req)
	if g.login != nil {
		handOff()
	}
	log.Printf("dm: stop the greeter: %s", g.why(err))
	stopping := time.Now()
	logUnstopped("the greeter", gw.Process.Signal(syscall.SIGTERM))
	// The login's session is being readied meanwhile, but its PAM session
	// opens only after this: the greeter's logind session holds the seat and
	// the VT, and its compositor the devices, until its worker has ended it.
	<-exited
	log.Printf("dm: the greeter's worker exited %dms after it was stopped", time.Since(stopping).Milliseconds())
	if g == (greeted{}) && err == nil {
		err = &greeterExit{err: exitErr, output: tail.last()}
	}
	return g, err
}

func (o Options) greeterCommand(systemAccounts []string) []string {
	g := o.Greeter
	g.HandOver = true
	g.SystemAccounts = append(slices.Clone(g.SystemAccounts), systemAccounts...)
	return g.Argv(o.Login)
}

func (o Options) greeterWorkerArgs(sock, kioskConfig string, vt int) []string {
	args := []string{
		WorkerMode, string(GreeterWorker), "--service", o.Service, "--vt", strconv.Itoa(vt), "--user", o.GreeterUser,
		"--env", auth.GreetdSockEnv + "=" + sock, "--env", RuntimeDirEnv + "=" + o.RuntimeDir, "--",
	}
	if o.Splash != "" {
		args = slices.Insert(args, 2, "--splash", o.Splash)
	}
	return append(append(args, o.Compositor...), "--config", kioskConfig)
}

func (o Options) isGreeter(uid uint32) bool {
	a, err := o.lookupAccount(o.GreeterUser)
	return err == nil && a.uid == uid
}

// serveConns serves the greeter's connections, each on its own, as the
// greeter opens one per login attempt, until one hands over a session to
// start, the greeter's worker ends (neither a login nor an error), ctx
// does, or an upgrade that passed its check has let the logins under way
// finish. A conversation the greeter holds open on its own, waiting on
// the password or the fingerprint reader, is no login under way. The
// connections still open then are closed, which cancels their logins.
func (o Options) serveConns(ctx context.Context, conns <-chan net.Conn, exited <-chan struct{}, r greeterRequests) (greeted, error) {
	logins := make(chan *pendingLogin)
	open := map[net.Conn]bool{}
	ended := make(chan net.Conn)
	changed := make(chan connLogin)
	defer func() {
		for c := range open {
			_ = c.Close()
		}
		for remaining := len(open); remaining > 0; {
			select {
			case <-ended:
				remaining--
			case <-changed:
			case late := <-logins:
				// A second login that finished at the same moment
				// starts nothing.
				late.w.cancel()
			}
		}
	}()
	var attempt *pendingUpgrade
	var drained <-chan time.Time
	for {
		requests := r.upgrades
		if attempt != nil {
			requests = nil
		}
		select {
		case <-ctx.Done():
			return greeted{upgrade: attempt}, ctx.Err()
		case <-exited:
			return greeted{upgrade: attempt}, nil
		case req := <-requests:
			if !anyUnderWay(open) {
				log.Printf("dm: an upgrade at the greeter goes ahead: no login is under way")
				return greeted{upgrade: req}, nil
			}
			log.Printf("dm: an upgrade waits for the logins under way, %s at most", r.drain)
			attempt, drained = req, time.After(r.drain)
		case <-drained:
			return greeted{upgrade: attempt}, nil
		case c := <-changed:
			open[c.conn] = c.underWay
			if attempt != nil && !anyUnderWay(open) {
				return greeted{upgrade: attempt}, nil
			}
		case conn := <-conns:
			open[conn] = false
			go func() {
				login, err := o.serveGreeter(conn, r, func(underWay bool) { changed <- connLogin{conn: conn, underWay: underWay} })
				_ = conn.Close()
				switch {
				case login != nil:
					logins <- login
				case err != nil:
					log.Printf("dm: greeter connection: %v", err)
				}
				ended <- conn
			}()
		case login := <-logins:
			// The winning connection's goroutine still reports its end.
			return greeted{login: login, upgrade: attempt}, nil
		case conn := <-ended:
			delete(open, conn)
			if attempt != nil && !anyUnderWay(open) {
				return greeted{upgrade: attempt}, nil
			}
		}
	}
}

// connLogin is whether a greeter connection's login is under way: the
// greeter answered a prompt that asked for input, or the login
// authenticated.
type connLogin struct {
	conn     net.Conn
	underWay bool
}

func anyUnderWay(open map[net.Conn]bool) bool {
	for _, underWay := range open {
		if underWay {
			return true
		}
	}
	return false
}

// listen binds the greeter's socket, reachable by the greeter user alone.
func (o Options) listen(path string) (*net.UnixListener, error) {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("remove the stale %s: %w", path, err)
	}
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, fmt.Errorf("listen on %s: %w", path, err)
	}
	a, err := o.lookupAccount(o.GreeterUser)
	if err != nil {
		_ = ln.Close()
		return nil, err
	}
	if err := os.Chown(path, int(a.uid), int(a.gid)); err != nil {
		_ = ln.Close()
		return nil, fmt.Errorf("give %s to %s: %w", path, o.GreeterUser, err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		_ = ln.Close()
		return nil, fmt.Errorf("restrict %s: %w", path, err)
	}
	return ln, nil
}

// serveGreeter answers the greeter's greetd requests, relaying each
// login to a session worker, until a login asks to start its session or
// the greeter goes away. It calls underWay as its login comes to be
// under way and stops being so, before the greeter hears of it.
func (o Options) serveGreeter(conn net.Conn, r greeterRequests, underWay func(bool)) (*pendingLogin, error) {
	done := make(chan struct{})
	defer close(done)
	requests := greeterRequestsFrom(conn, done)
	var l *authenticating
	state := loginState{stage: endedLogin}
	user, existing := "", ""
	asksInput, busy := false, false
	mark := func(b bool) {
		if b != busy {
			busy = b
			underWay(b)
		}
	}
	defer func() {
		if l != nil {
			l.cancel()
		}
	}()
	for {
		var events <-chan workerEvent
		if l != nil {
			events = l.events
		}
		select {
		case in := <-requests:
			if errors.Is(in.err, io.EOF) || errors.Is(in.err, net.ErrClosed) {
				return nil, nil
			}
			if in.err != nil {
				return nil, fmt.Errorf("read the greeter's request: %w", in.err)
			}
			req := in.req
			switch req.Type {
			case auth.GreetdCreateSession:
				if l != nil {
					l.cancel()
				}
				l, user, existing, state = nil, req.Username, "", loginState{stage: endedLogin}
				mark(false)
				if r.existing(req.Username) {
					log.Printf("dm: %s already has a session: the greeter switches to it", req.Username)
					existing, state = req.Username, loginState{stage: authenticatedLogin}
					mark(true)
					if err := auth.WriteGreetdSuccess(conn); err != nil {
						return nil, err
					}
					continue
				}
				w, err := o.startSessionWorker(req.Username, r.vt, r.method)
				if err != nil {
					if err := auth.WriteGreetdError(conn, err.Error()); err != nil {
						return nil, err
					}
					continue
				}
				l, state = authenticate(w), loginState{stage: workingLogin}
			case auth.GreetdPostResponse:
				switch {
				case state.unanswered:
					state.unanswered = false
				case l == nil || !state.awaiting():
					if err := auth.WriteGreetdError(conn, "no login is waiting for an answer"); err != nil {
						return nil, err
					}
				default:
					mark(busy || asksInput)
					if err := l.w.ch.send(request{Op: opAnswer, Answer: req.Response}); err != nil {
						return nil, err
					}
					state = loginState{stage: workingLogin}
				}
			case auth.GreetdCancelSession:
				if l != nil {
					l.cancel()
				}
				l, state, existing = nil, loginState{stage: endedLogin}, ""
				mark(false)
				if err := auth.WriteGreetdSuccess(conn); err != nil {
					return nil, err
				}
			case auth.GreetdStartSession:
				if !state.authenticated() || len(req.Cmd) == 0 {
					if err := auth.WriteGreetdError(conn, "no authenticated login to start, or no command"); err != nil {
						return nil, err
					}
					continue
				}
				var w *worker
				if l != nil {
					if err := l.w.prepare(req.Cmd, req.Env); err != nil {
						l.cancel()
						l, state = nil, loginState{stage: endedLogin}
						mark(false)
						if err := auth.WriteGreetdError(conn, err.Error()); err != nil {
							return nil, err
						}
						continue
					}
					w, l = l.w, nil
				}
				if err := auth.WriteGreetdSuccess(conn); err != nil {
					if w != nil {
						w.cancel()
					}
					return nil, err
				}
				return &pendingLogin{w: w, user: user, existing: existing, cmd: req.Cmd, env: req.Env}, nil
			}
		case ev := <-events:
			if ev.err == nil {
				switch ev.ev.Kind {
				case evPrompt:
					asksInput = ev.ev.Prompt != nil && ev.ev.Prompt.WantsInput()
				case evAuthenticated:
					mark(true)
				}
			}
			next, err := relay(conn, l, state, ev)
			state = next
			if state.ended() {
				l = nil
				mark(false)
			}
			if err != nil {
				return nil, err
			}
		}
	}
}

type greeterRequest struct {
	req auth.GreetdRequest
	err error
}

func greeterRequestsFrom(conn net.Conn, done <-chan struct{}) <-chan greeterRequest {
	out := make(chan greeterRequest)
	go func() {
		for {
			req, err := auth.ReadGreetdRequest(conn)
			select {
			case out <- greeterRequest{req: req, err: err}:
			case <-done:
				return
			}
			if err != nil {
				return
			}
		}
	}()
	return out
}

type loginStage uint8

const (
	// awaitingAnswer: a prompt is with the greeter.
	awaitingAnswer loginStage = iota
	workingLogin
	authenticatedLogin
	// endedLogin: the login failed and its worker is gone.
	endedLogin
)

type loginState struct {
	stage      loginStage
	unanswered bool
}

func (s loginState) awaiting() bool { return s.stage == awaitingAnswer }

func (s loginState) working() bool { return s.stage == workingLogin }

func (s loginState) authenticated() bool { return s.stage == authenticatedLogin }

func (s loginState) ended() bool { return s.stage == endedLogin }

func (s loginState) settle(stage loginStage) loginState {
	return loginState{stage: stage, unanswered: s.awaiting()}
}

type authenticating struct {
	w      *worker
	events <-chan workerEvent
	stop   chan struct{}
}

func authenticate(w *worker) *authenticating {
	stop := make(chan struct{})
	return &authenticating{w: w, events: w.authEvents(stop), stop: stop}
}

func (l *authenticating) cancel() {
	close(l.stop)
	l.w.cancel()
}

func (l *authenticating) end() {
	close(l.stop)
	if err := l.w.wait(); err != nil {
		log.Printf("dm: a failed login: %v", err)
	}
}

func (w *worker) authEvents(stop <-chan struct{}) <-chan workerEvent {
	events := make(chan workerEvent)
	go func() {
		for {
			var ev event
			err := w.ch.recv(&ev)
			select {
			case events <- workerEvent{ev, err}:
			case <-stop:
				return
			}
			if err != nil || ev.Kind == evAuthenticated || ev.Kind == evFailed {
				return
			}
		}
	}()
	return events
}

// relay forwards the worker's next event to the greeter: a prompt
// waits for the greeter's answer, authenticated is a success, a failure
// an authentication error that ends the worker.
func relay(conn net.Conn, l *authenticating, state loginState, we workerEvent) (loginState, error) {
	if we.err != nil {
		l.cancel()
		return state.settle(endedLogin), auth.WriteGreetdError(conn, "the login ended: "+we.err.Error())
	}
	switch ev := we.ev; ev.Kind {
	case evPrompt:
		if ev.Prompt == nil || !state.working() {
			l.cancel()
			return loginState{stage: endedLogin}, fmt.Errorf("dm: a prompt event %+v while the login stands at %+v", ev.Prompt, state)
		}
		return loginState{stage: awaitingAnswer}, auth.WriteGreetdPrompt(conn, *ev.Prompt)
	case evFingerprint:
		return state, auth.WriteGreetdFingerprint(conn, ev.Fingerprint)
	case evAuthenticated:
		return state.settle(authenticatedLogin), auth.WriteGreetdSuccess(conn)
	case evFailed:
		l.end()
		return state.settle(endedLogin), auth.WriteGreetdAuthFailure(conn, ev.Text)
	default:
		l.cancel()
		return loginState{stage: endedLogin}, fmt.Errorf("dm: unexpected event %q while authenticating", ev.Kind)
	}
}

type session struct {
	w    *worker
	cmd  []string
	uid  *uint32
	vt   int
	user string
	id   string
	stop chan struct{}
	held io.Closer
}

type workerEvent struct {
	ev  event
	err error
}

func (w *worker) events(stop <-chan struct{}) <-chan workerEvent {
	events := make(chan workerEvent)
	go func() {
		defer close(events)
		for {
			var ev event
			err := w.ch.recv(&ev)
			select {
			case events <- workerEvent{ev, err}:
			case <-stop:
				return
			}
			if err != nil {
				return
			}
		}
	}()
	return events
}

// worker is a session worker process and its channel.
type worker struct {
	proc *os.Process
	ch   *channel
	f    *os.File
}

// startSessionWorker starts a session worker and asks it to
// authenticate user by method.
func (o Options) startSessionWorker(user string, vt int, method loginMethod) (*worker, error) {
	if user == "" {
		return nil, errors.New("no user name")
	}
	args, err := o.sessionWorkerArgs(vt, method)
	if err != nil {
		return nil, fmt.Errorf("start a session worker for %s: %w", user, err)
	}
	pair, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("socket pair: %w", err)
	}
	if err := unix.SetNonblock(pair[0], true); err != nil {
		_ = unix.Close(pair[0])
		_ = unix.Close(pair[1])
		return nil, fmt.Errorf("socket pair: %w", err)
	}
	mine, theirs := os.NewFile(uintptr(pair[0]), "dm"), os.NewFile(uintptr(pair[1]), "worker")
	defer func() { _ = theirs.Close() }()
	cmd := exec.Command(o.Self, args...) //nolint:gosec // lys-login-daemon itself
	cmd.ExtraFiles = []*os.File{theirs}
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	if err := cmd.Start(); err != nil {
		_ = mine.Close()
		return nil, fmt.Errorf("start a session worker: %w", err)
	}
	w := &worker{proc: cmd.Process, ch: newChannel(mine), f: mine}
	if err := w.ch.send(request{Op: opAuth, User: user}); err != nil {
		w.cancel()
		return nil, err
	}
	return w, nil
}

func (o Options) sessionWorkerArgs(vt int, method loginMethod) ([]string, error) {
	args := []string{WorkerMode, string(SessionWorker), "--vt", strconv.Itoa(vt), "--runtime-dir", o.RuntimeDir}
	switch method {
	case autoLogin:
		return append(args, "--service", program.AutologinService, "--autologin"), nil
	case passwordOrFingerprintLogin:
		return append(args, "--service", o.Service, "--fingerprint-service", program.FingerprintService), nil
	case passwordLogin:
		return append(args, "--service", o.Service), nil
	}
	return nil, fmt.Errorf("unknown login method %d", method)
}

// prepare names the session an authenticated worker is to start, cmd run
// with env, and has it ready all of the session that needs no seat. Its PAM
// session opens only on open, once the greeter's is closed: see seat.start.
func (w *worker) prepare(cmd, env []string) error {
	if err := w.ch.send(request{Op: opStart, Cmd: cmd, Env: env}); err != nil {
		return fmt.Errorf("prepare the session of worker %d: %w", w.proc.Pid, err)
	}
	return nil
}

// cancel ends a worker that has not started a session, or ended by itself.
func (w *worker) cancel() {
	if err := w.ch.send(request{Op: opCancel}); err != nil && !errors.Is(err, syscall.EPIPE) {
		log.Printf("dm: ask worker %d to drop its login: %v", w.proc.Pid, err)
	}
	if err := w.wait(); err != nil {
		log.Printf("dm: cancel a login: %v", err)
	}
}

// wait reaps the worker and closes the channel. A worker that could not
// be reaped has its process handle released all the same.
func (w *worker) wait() error {
	pid := w.proc.Pid
	var errs []error
	if _, err := w.proc.Wait(); err != nil {
		errs = append(errs, fmt.Errorf("wait for worker %d: %w", pid, err))
		if err := w.proc.Release(); err != nil {
			errs = append(errs, fmt.Errorf("release worker %d: %w", pid, err))
		}
	}
	if err := w.f.Close(); err != nil {
		errs = append(errs, fmt.Errorf("close the channel of worker %d: %w", pid, err))
	}
	return errors.Join(errs...)
}
