package dm

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/logind"
	"github.com/stubbedev/lys/lib/posixsh"
	"github.com/stubbedev/lys/lib/uaccess"
	"github.com/stubbedev/lys/lib/userdb"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/login/internal/auth"
	"github.com/stubbedev/lys/login/internal/fprint"
)

// sessionPath is the PATH a session starts with when PAM sets none.
const sessionPath = "/run/wrappers/bin:/run/current-system/sw/bin:/usr/local/bin:/usr/bin:/bin"

// profileScript starts a session command the way a login does: the
// system and the user's profile first, then the command in its place.
const profileScript = `[ -f /etc/profile ] && . /etc/profile; [ -f "$HOME/.profile" ] && . "$HOME/.profile"; exec "$@"`

// stopGrace is how long a stopped greeter or session has to exit before it is
// killed.
const stopGrace = 5 * time.Second

// WorkerOptions are what every worker runs with.
type WorkerOptions struct {
	// Service is the PAM service.
	Service string
	// VT is the virtual terminal the sessions run on.
	VT int
	// RuntimeDir holds the lock a session worker keeps while its session runs.
	RuntimeDir string
	// Splash is lys-splash, which the greeter's worker takes the screen
	// from; empty means there is no splash to leave it.
	Splash             string
	Autologin          bool
	FingerprintService string
	// UserDB is the socket of the user database accounts are looked up in.
	UserDB string
}

// leaveSplash starts the splash's leave fade and returns when it began, the
// zero time when there is no splash, and what waits for its answer. The fade costs about 0.3 s and the greeter's PAM open needs none of
// it, so the caller runs the two at once and waits before it draws: see
// RunGreeter. No splash, or one that refuses, is logged and leaves the screen
// to the compositor, which is what a machine without a splash does anyway.
func (o WorkerOptions) leaveSplash() (time.Time, func() error) {
	if o.Splash == "" {
		return time.Time{}, func() error { return nil }
	}
	started := time.Now()
	exited := make(chan error, 1)
	go func() {
		out, err := exec.Command(o.Splash, "deactivate").CombinedOutput() //nolint:gosec // the splash the daemon was started with
		switch {
		case err == nil, errors.Is(err, fs.ErrNotExist), errors.Is(err, exec.ErrNotFound):
			exited <- nil
		case len(out) > 0:
			exited <- fmt.Errorf("%s deactivate: %w: %s", o.Splash, err, strings.TrimSpace(string(out)))
		default:
			exited <- fmt.Errorf("%s deactivate: %w", o.Splash, err)
		}
	}()
	return started, func() error {
		err := <-exited
		if err != nil {
			log.Printf("dm: the greeter: the splash did not leave the screen: %v", err)
			return nil
		}
		log.Printf("dm: the greeter: the splash left the screen after %dms", time.Since(started).Milliseconds())
		return nil
	}
}

// greeterSessionType is the type of the session the greeter's compositor
// runs in.
const greeterSessionType = "wayland"

// sessionEnv is the environment pam_systemd registers a session with.
func (o WorkerOptions) sessionEnv(class, sessionType string) []string {
	return []string{
		logind.SessionTypeEnv + "=" + sessionType,
		"XDG_SESSION_CLASS=" + class,
		"XDG_SEAT=" + uaccess.DefaultSeat,
		"XDG_VTNR=" + strconv.Itoa(o.VT),
	}
}

// loginEnv is sessionEnv for a login whose start request carries
// startEnv, which names the type of the session the user picked.
func (o WorkerOptions) loginEnv(startEnv []string) ([]string, error) {
	sessionType := lookupIn(startEnv)(logind.SessionTypeEnv)
	if sessionType == "" {
		return nil, fmt.Errorf("the start request names no %s: %q", logind.SessionTypeEnv, startEnv)
	}
	return o.sessionEnv("user", sessionType), nil
}

// account is who a process runs as.
type account struct {
	name, home, shell string
	uid, gid          uint32
	groups            []uint32
}

// lookupAccount is name's account in systemd's user database: its
// record, then the groups it is a member of besides its primary one.
func (o WorkerOptions) lookupAccount(name string) (account, error) {
	ctx := context.Background()
	c, err := userdb.Dial(ctx, o.UserDB)
	if err != nil {
		return account{}, fmt.Errorf("look up %s: %w", name, err)
	}
	defer func() { _ = c.Close() }()
	u, err := c.UserByName(ctx, name)
	if err != nil {
		return account{}, fmt.Errorf("look up %s: %w", name, err)
	}
	if u.Home == "" {
		return account{}, fmt.Errorf("%s's user record names no home directory", name)
	}
	memberships, err := c.Memberships(ctx, name)
	if err != nil {
		return account{}, fmt.Errorf("%s's groups: %w", name, err)
	}
	groups := make([]uint32, 1, 1+len(memberships))
	groups[0] = uint32(u.GID)
	for _, group := range memberships {
		g, err := c.GroupByName(ctx, group)
		if err != nil {
			return account{}, fmt.Errorf("%s's group %s: %w", name, group, err)
		}
		if !slices.Contains(groups, uint32(g.GID)) {
			groups = append(groups, uint32(g.GID))
		}
	}
	return account{name: name, home: u.Home, shell: cmp.Or(u.Shell, posixsh.Path), uid: uint32(u.UID), gid: uint32(u.GID), groups: groups}, nil
}

// environ is a session's environment: PAM's, then the account's
// basics where PAM set none, then extra.
func (a account) environ(pamEnv, extra []string) []string {
	env := append([]string(nil), pamEnv...)
	set := map[string]bool{}
	for _, kv := range env {
		for i := range len(kv) {
			if kv[i] == '=' {
				set[kv[:i]] = true
				break
			}
		}
	}
	for _, kv := range [][2]string{{"HOME", a.home}, {"USER", a.name}, {"LOGNAME", a.name}, {"SHELL", a.shell}, {"PATH", sessionPath}} {
		if !set[kv[0]] {
			env = append(env, kv[0]+"="+kv[1])
		}
	}
	return append(env, extra...)
}

// activeWait bounds how long logind has to make a session PAM opened
// the active one of its seat.
const activeWait = 10 * time.Second

// openedSession is the logind session pam_systemd registered for the
// session PAM opened with pamEnv.
func openedSession(pamEnv []string) (logind.SessionID, error) {
	id := lookupIn(pamEnv)(logind.SessionIDEnv)
	if id == "" {
		return "", errors.New("PAM opened a session without XDG_SESSION_ID: pam_systemd registered none with logind")
	}
	return logind.SessionID(id), nil
}

// awaitActive returns once logind has announced session id active on
// activations, the one in the foreground of its seat that udev has
// granted the seat's devices, or fails naming the session and its state
// when it is not announced active within the bound.
func (w *activeWatch) awaitActive(ctx context.Context, id logind.SessionID, within time.Duration) error {
	s, err := w.m.GetSession(ctx, id)
	if err != nil {
		return err
	}
	waitCtx, cancel := context.WithTimeout(ctx, within)
	defer cancel()
	err = w.activations.Wait(waitCtx, id)
	if !errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil {
		return err
	}
	notActive := fmt.Errorf("logind session %s was not announced active within %s", id, within)
	state, stateErr := s.State(ctx)
	if stateErr != nil {
		return errors.Join(notActive, stateErr)
	}
	return fmt.Errorf("%w: it is %s", notActive, state)
}

// activeWatch is logind followed for the session PAM is about to open
// becoming active. It is up before PAM opens the session, as logind may
// announce it before pam_systemd returns, and it needs nothing of the seat,
// so a session's worker sets it up while the greeter still holds the seat.
type activeWatch struct {
	conn        io.Closer
	m           logind.Manager
	activations *logind.Activations
}

func watchActive() (*activeWatch, error) {
	ctx := context.Background()
	conn, err := logind.Dial(ctx)
	if err != nil {
		return nil, fmt.Errorf("watch logind for the session to become active: %w", err)
	}
	m := logind.NewManager(conn)
	activations, err := m.WatchActivations(ctx)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("watch logind for the session to become active: %w", err), conn.Close())
	}
	return &activeWatch{conn: conn, m: m, activations: activations}, nil
}

func (w *activeWatch) Close() error { return w.conn.Close() }

// activeSession is a PAM session that is the active one of its seat: the
// environment PAM opened it with, and its logind session.
type activeSession struct {
	env []string
	id  logind.SessionID
}

// openActive opens a PAM session with open, on the VT the daemon
// switched to, and returns it once
// logind has made the session the active one of its seat: the seat's
// devices, which a compositor opens at once, are granted to the active
// session alone. what names the session in the log line that marks it
// active.
func (w *activeWatch) openActive(what string, open func() ([]string, error)) (activeSession, error) {
	pamEnv, err := open()
	if err != nil {
		return activeSession{}, err
	}
	id, err := openedSession(pamEnv)
	if err != nil {
		return activeSession{}, err
	}
	if err := w.awaitActive(context.Background(), id, activeWait); err != nil {
		return activeSession{}, err
	}
	log.Printf("dm: %s: PAM opened logind session %s, now active", what, id)
	return activeSession{env: pamEnv, id: id}, nil
}

// openActive is activeWatch.openActive with the watch set up right before.
func openActive(what string, open func() ([]string, error)) (activeSession, error) {
	w, err := watchActive()
	if err != nil {
		return activeSession{}, err
	}
	defer func() { _ = w.Close() }()
	return w.openActive(what, open)
}

// startAs starts argv as a, in the active session openActive opened for
// it, in a session of its own with the VT as its controlling terminal
// and standard input; output goes to the worker's log. what names it in
// the log line that marks its start.
func (o WorkerOptions) startAs(what string, a account, argv, env []string) (*exec.Cmd, error) {
	tty, err := os.OpenFile(fmt.Sprintf("/dev/tty%d", o.VT), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		return nil, fmt.Errorf("open the VT: %w", err)
	}
	defer func() { _ = tty.Close() }()
	cmd := exec.Command(argv[0], argv[1:]...) //nolint:gosec // the session the user chose, run as them
	cmd.Env, cmd.Dir = env, a.home
	cmd.Stdin, cmd.Stdout, cmd.Stderr = tty, os.Stderr, os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setsid: true, Setctty: true, Ctty: 0,
		Credential: &syscall.Credential{Uid: a.uid, Gid: a.gid, Groups: a.groups},
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start %s as %s: %w", argv[0], a.name, err)
	}
	log.Printf("dm: %s: started %s as %s", what, argv[0], a.name)
	return cmd, nil
}

// RunGreeter is the greeter's worker: it opens the greeter user's
// session, runs the compositor as that user, and closes the session when
// the compositor exits or the daemon stops the worker (SIGTERM). It
// must run on the process's main thread, as auth.Login says.
func RunGreeter(o WorkerOptions, greeterUser string, compositor, extraEnv []string) error {
	// The splash leaves the screen while this opens: its fade is slow and
	// nothing about the greeter depends on it until the compositor starts.
	fadeBegan, left := o.leaveSplash()
	started := time.Now()
	if !fadeBegan.IsZero() {
		log.Printf("dm: the greeter: its PAM open began %dus after the splash's leave fade", started.Sub(fadeBegan).Microseconds())
	}
	a, err := o.lookupAccount(greeterUser)
	if err != nil {
		return err
	}
	login, err := auth.Greeter(o.Service, greeterUser)
	if err != nil {
		return err
	}
	defer func() {
		closing := time.Now()
		if err := login.Close(); err != nil {
			log.Printf("dm: greeter: %v", err)
			return
		}
		log.Printf("dm: the greeter: PAM closed its session after %dms", time.Since(closing).Milliseconds())
	}()
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT)
	defer signal.Stop(stop)
	opened, err := openActive("the greeter", func() ([]string, error) {
		return login.OpenSession(o.sessionEnv("greeter", greeterSessionType))
	})
	if err != nil {
		return fmt.Errorf("greeter session: %w", err)
	}
	log.Printf("dm: the greeter: PAM opened its session after %dms", time.Since(started).Milliseconds())
	// The splash must be off the screen before the compositor draws on it,
	// and no earlier: the greeter's frame replaced it either way.
	if err := left(); err != nil {
		return err
	}
	cmd, err := o.startAs("the greeter", a, compositor, a.environ(opened.env, extraEnv))
	if err != nil {
		return err
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	select {
	case err := <-exited:
		return fmt.Errorf("the greeter's compositor exited: %w", err)
	case <-stop:
		return stopGroup("the greeter", cmd, exited)
	}
}

// stopGroup ends the compositor cmd first, so it never draws a frame
// without what runs in it, then the rest of its process group; SIGKILL
// after the grace. what names it in the log.
func stopGroup(what string, cmd *exec.Cmd, exited <-chan error) error {
	stopping := time.Now()
	logUnstopped(what, cmd.Process.Signal(syscall.SIGTERM))
	select {
	case err := <-exited:
		log.Printf("dm: the compositor of %s stopped after %dms: %v", what, time.Since(stopping).Milliseconds(), err)
		logUnstopped("what is left of "+what, syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM))
		return nil
	case <-time.After(stopGrace):
		logUnstopped(what, syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL))
		err := <-exited
		return fmt.Errorf("%s did not stop in time and was killed: %w", what, err)
	}
}

// logUnstopped logs why the signal that stops what did not reach it; one that
// ended before it needed none.
func logUnstopped(what string, err error) {
	if err != nil && !errors.Is(err, os.ErrProcessDone) && !errors.Is(err, syscall.ESRCH) {
		log.Printf("dm: stop %s: %v", what, err)
	}
}

// keyringWait bounds how long a session's keyring has to start before
// its login password is dropped.
const keyringWait = time.Minute

// unlockKeyringAs hands password to the login keyring of a's session,
// whose environment is env, once one runs there, and reports where it went
// and how long that took, or why none took it, on the returned channel. The
// session never waits for it. The thread also activates the keyring on
// the session's bus, whose authentication goes by its credentials.
//
// The keyring takes the password from its own user alone, so it is
// handed over from an OS thread of this process that takes a's
// credentials first, as pam_gnome_keyring hands it over from a child of
// gdm's worker that takes them, and ends with the hand-over. Nothing is
// executed for it: under SELinux the session's domain may not enter
// this program, which is labelled as a display manager's. It takes
// password over and clears it before it reports.
func unlockKeyringAs(a account, env []string, secret auth.Secret) <-chan keyringHandover {
	done := make(chan keyringHandover, 1)
	go func() {
		start := time.Now()
		runtime.LockOSThread()
		handover, err := handOverAs(a, env, secret)
		secret.Clear()
		done <- keyringHandover{handover: handover, err: err, took: time.Since(start)}
	}()
	return done
}

// keyringHandover is what came of handing the login password to a session's
// keyring: where it went, or why nowhere, and how long that took.
type keyringHandover struct {
	handover auth.Handover
	err      error
	took     time.Duration
}

func reportKeyring(ch *channel, name string, unlocked <-chan keyringHandover) {
	h := <-unlocked
	if h.err == nil {
		log.Printf("dm: the login keyring of %s after %v: %v", name, h.took.Round(time.Millisecond), h.handover)
		return
	}
	text := fmt.Sprintf("dm: the login keyring of %s stays locked after %v: %v", name, h.took.Round(time.Millisecond), h.err)
	if sendErr := ch.send(event{Kind: evKeyringLocked, Text: text}); sendErr != nil {
		log.Printf("%s; and the daemon could not be told: %v", text, sendErr)
	}
}

// handOverAs is unlockKeyringAs on its locked thread.
func handOverAs(a account, env []string, secret auth.Secret) (auth.Handover, error) {
	if err := becomeOnThread(a); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), keyringWait)
	defer cancel()
	return auth.AwaitLoginKeyring(ctx, lookupIn(env), secret)
}

// becomeOnThread gives the calling OS thread a's groups, gid and uid,
// real, effective and saved: the thread can never take root's back, so
// its goroutine must stay locked to it, which ends the thread with the
// goroutine. The raw system calls change this thread alone, where the
// syscall package's Setuid and the others change every thread.
func becomeOnThread(a account) error {
	var groups unsafe.Pointer
	if len(a.groups) > 0 {
		groups = unsafe.Pointer(&a.groups[0]) //nolint:gosec // setgroups(2) reads len(a.groups) gid_t values here
	}
	if _, _, errno := unix.RawSyscall(unix.SYS_SETGROUPS, uintptr(len(a.groups)), uintptr(groups), 0); errno != 0 {
		return fmt.Errorf("give the keyring's thread %s's groups: %w", a.name, errno)
	}
	if _, _, errno := unix.RawSyscall(unix.SYS_SETRESGID, uintptr(a.gid), uintptr(a.gid), uintptr(a.gid)); errno != 0 {
		return fmt.Errorf("give the keyring's thread %s's gid %d: %w", a.name, a.gid, errno)
	}
	if _, _, errno := unix.RawSyscall(unix.SYS_SETRESUID, uintptr(a.uid), uintptr(a.uid), uintptr(a.uid)); errno != 0 {
		return fmt.Errorf("give the keyring's thread %s's uid %d: %w", a.name, a.uid, errno)
	}
	return nil
}

// lookupIn is env, KEY=value pairs, as an xdg.Env: the last value of a
// key, as getenv(3) finds the first.
func lookupIn(env []string) xdg.Env {
	return func(name string) string {
		for _, kv := range slices.Backward(env) {
			if k, v, ok := strings.Cut(kv, "="); ok && k == name {
				return v
			}
		}
		return ""
	}
}

const fingerprintDialTimeout = 5 * time.Second

func (o WorkerOptions) authenticate(user string, ask auth.AskUntil, ch *channel) (*auth.Login, error) {
	switch {
	case o.Autologin:
		return auth.Passwordless(o.Service, user)
	case o.FingerprintService != "":
		return auth.AuthenticateOrFingerprint(auth.FingerprintServices{Typed: o.Service, Fingerprint: o.FingerprintService}, user, ask, fingerprintScanner(ch))
	}
	return auth.Authenticate(o.Service, user, func(p auth.Prompt) (string, bool) { return ask(p, nil) })
}

func logPasswordless(login *auth.Login) {
	switch {
	case login.Typed():
	case login.HasSecret():
		log.Printf("dm: %s logged in without a password: the disk passphrase from the kernel keyring goes to the login keyring", login.User())
	default:
		log.Printf("dm: %s logged in without a password and with no disk passphrase in the kernel keyring, so the login keyring stays locked until the lock screen opens it", login.User())
	}
}

func fingerprintScanner(ch *channel) auth.Scanner {
	return func(user string) (<-chan struct{}, func()) {
		ctx, cancel := context.WithCancel(context.Background())
		matched := make(chan struct{})
		match := sync.OnceFunc(func() { close(matched) })
		ended := make(chan struct{})
		go func() {
			defer close(ended)
			err := verifyFingerprint(ctx, user, func(r fprint.Result) {
				if ctx.Err() != nil {
					return
				}
				if r.Matched() {
					log.Printf("dm: the fingerprint of %s matched", user)
					match()
					return
				}
				if err := ch.send(event{Kind: evFingerprint, Fingerprint: r}); err != nil {
					log.Printf("dm: tell the daemon what the fingerprint reader did: %v", err)
				}
			})
			if err != nil {
				log.Printf("dm: the fingerprint of %s: %v; the password alone logs in", user, err)
			}
		}()
		return matched, func() {
			cancel()
			<-ended
		}
	}
}

func verifyFingerprint(ctx context.Context, user string, onResult func(fprint.Result)) error {
	conn, err := dbusx.DialSystem(ctx, fingerprintDialTimeout)
	if err != nil {
		return fmt.Errorf("reach fprintd on the system bus: %w", err)
	}
	defer func() {
		if err := conn.Close(); err != nil {
			log.Printf("dm: close the system bus connection fprintd was reached on: %v", err)
		}
	}()
	return fprint.VerifyWhileLidOpen(ctx, conn, user, onResult)
}

func askThrough(ch *channel, requests <-chan incoming) auth.AskUntil {
	return func(p auth.Prompt, withdrawn <-chan struct{}) (string, bool) {
		select {
		case <-withdrawn:
			return "", false
		default:
		}
		if err := ch.send(event{Kind: evPrompt, Prompt: &p}); err != nil {
			return "", false
		}
		select {
		case in, ok := <-requests:
			if !ok || in.err != nil || in.req.Op != opAnswer || in.req.Answer == nil {
				return "", false
			}
			return *in.req.Answer, true
		case <-withdrawn:
			return "", false
		}
	}
}

// preparedSession is what a login's session needs before PAM opens it, none
// of which needs the seat: the account it runs as, the environment
// pam_systemd registers it with, and the watch for logind making it active.
type preparedSession struct {
	account account
	env     []string
	watch   *activeWatch
}

// prepareSession readies user's session, whose start request carries
// startEnv, while the greeter still holds the seat and its PAM session is
// open. what names the session in the log line that marks it ready.
func (o WorkerOptions) prepareSession(what, user string, startEnv []string) (preparedSession, error) {
	began := time.Now()
	a, err := o.lookupAccount(user)
	if err != nil {
		return preparedSession{}, err
	}
	env, err := o.loginEnv(startEnv)
	if err != nil {
		return preparedSession{}, err
	}
	watch, err := watchActive()
	if err != nil {
		return preparedSession{}, err
	}
	log.Printf("dm: %s: ready to open after %dms", what, time.Since(began).Milliseconds())
	return preparedSession{account: a, env: env, watch: watch}, nil
}

// awaitOpen waits for the daemon to free the seat for the session: true once
// it may open, false when the login is cancelled instead. The session's PAM
// open waits for it, and a preparation that failed is reported only after it,
// so the daemon hears every outcome where it reads the session's events.
func awaitOpen(requests <-chan incoming) (bool, error) {
	in, ok := <-requests
	switch {
	case !ok:
		return false, errClosed
	case in.err != nil:
		return false, in.err
	case in.req.Op == opOpen:
		return true, nil
	case in.req.Op == opCancel:
		return false, nil
	}
	return false, fmt.Errorf("dm: a session worker's request after start is %q, want open or cancel", in.req.Op)
}

func awaitStart(requests <-chan incoming) (request, error) {
	for in := range requests {
		if in.err != nil {
			return request{}, in.err
		}
		if in.req.Op != opAnswer {
			return in.req, nil
		}
	}
	return request{}, errClosed
}

// RunSession is one login's worker, serving the daemon over rw: it
// authenticates the user the daemon names, relaying PAM's prompts; once
// told to start, readies all of the session that needs no seat; once told
// to open, which the daemon does only after the greeter's PAM session has
// closed, opens the session, runs the command as the user until it exits,
// and closes the session. It must run on the process's
// main thread, as auth.Login says.
func RunSession(o WorkerOptions, rw io.ReadWriter) error {
	ch := newChannel(rw)
	done := make(chan struct{})
	defer close(done)
	requests := ch.requests(done)
	first, ok := <-requests
	if !ok {
		return errClosed
	}
	if first.err != nil {
		return first.err
	}
	req := first.req
	if req.Op != opAuth || req.User == "" {
		return fmt.Errorf("dm: a session worker's first request is %q, want auth", req.Op)
	}
	login, err := o.authenticate(req.User, askThrough(ch, requests), ch)
	if err != nil {
		log.Printf("dm: login of %s: %v", req.User, err)
		return ch.send(event{Kind: evFailed, Text: err.Error()})
	}
	defer func() {
		if err := login.Close(); err != nil {
			log.Printf("dm: session of %s: %v", req.User, err)
		}
	}()
	logPasswordless(login)
	secret := login.TakeSecret()
	defer func() { secret.Clear() }()
	if err := ch.send(event{Kind: evAuthenticated}); err != nil {
		return err
	}
	if req, err = awaitStart(requests); err != nil {
		return err
	}
	if req.Op != opStart || len(req.Cmd) == 0 {
		return nil
	}
	what := "the session of " + login.User()
	p, unready := o.prepareSession(what, login.User(), req.Env)
	if unready == nil {
		defer func() { _ = p.watch.Close() }()
	}
	if open, err := awaitOpen(requests); err != nil || !open {
		return err
	}
	if unready != nil {
		return ch.send(event{Kind: evFailed, Text: unready.Error()})
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT)
	defer signal.Stop(stop)
	opening := time.Now()
	opened, err := p.watch.openActive(what, func() ([]string, error) { return login.OpenSession(p.env) })
	if err != nil {
		return ch.send(event{Kind: evFailed, Text: err.Error()})
	}
	log.Printf("dm: %s: PAM opened its session after %dms", what, time.Since(opening).Milliseconds())
	a := p.account
	env := a.environ(opened.env, req.Env)
	argv := append([]string{posixsh.Path, "-c", profileScript, "sh"}, req.Cmd...)
	held, err := holdSessionLock(o.RuntimeDir, o.VT)
	if err != nil {
		return ch.send(event{Kind: evFailed, Text: err.Error()})
	}
	defer func() { _ = held.Close() }()
	cmd, err := o.startAs(what, a, argv, env)
	if err != nil {
		return ch.send(event{Kind: evFailed, Text: err.Error()})
	}
	if err := ch.send(event{Kind: evStarted, UID: a.uid, SessionID: string(opened.id)}); err != nil {
		log.Printf("dm: tell the daemon the session started: %v", err)
	}
	if secret.Password != nil {
		unlocked := unlockKeyringAs(a, env, secret)
		secret = auth.Secret{}
		go reportKeyring(ch, a.name, unlocked)
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	var waitErr error
	select {
	case waitErr = <-exited:
	case <-stop:
		waitErr = stopGroup("the session of "+a.name, cmd, exited)
	}
	text := "exited"
	if waitErr != nil {
		text = waitErr.Error()
	}
	log.Printf("dm: the session of %s ended: %s", a.name, text)
	return ch.send(event{Kind: evEnded, Text: text})
}
