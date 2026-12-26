package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/kernfs"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/wm/internal/compositor"
	"github.com/stubbedev/lys/wm/internal/handover"
	"github.com/stubbedev/lys/wm/internal/ipc"
	"github.com/stubbedev/lys/wm/internal/loop"
	"github.com/stubbedev/lys/wm/internal/server"
	"github.com/stubbedev/lys/wm/internal/session"
	"github.com/stubbedev/lys/wm/internal/spawn"
	"github.com/stubbedev/lys/wm/internal/xwayland"
)

const (
	preflightLimit = 15 * time.Second
	quiesceLimit   = 5 * time.Second
	quiesceStep    = 5 * time.Millisecond
	restoreLimit   = 60 * time.Second
	stderrTail     = 4096
	stderrSettle   = time.Second
	stateReady     = "ready"
	stateCommit    = "commit"
	stateAck       = "ack"
	stateRetired   = "retired"
)

const takeoverGateEnv = "LYS_WM_TAKEOVER_GATE"

var errRefused = errors.New("refused, nothing changed")

var errNoHolder = fmt.Errorf("%w: this session started without --holder, so it cannot move to another binary. Add --holder to the command that starts lys-wm and log in again; until then, lysctl compositor reload reads the config and logging out moves to a new binary", errRefused)

type preflightInfo struct {
	Format   int      `json:"format"`
	Holder   int      `json:"holder_protocol"`
	Config   string   `json:"config_error,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
}

type handoverState struct {
	Format     int
	Compositor *compositor.HandoverState
	IPC        int
	IPCVersion int
	Reply      int
	X          *xwayland.HandoverState
	Watchers   []int
	Watches    map[int]ipc.Watch
	Stderr     int
}

// watch is what the watcher at an index of Watchers follows: every event
// for one that an older lys-wm hands over, which does not say.
func (st *handoverState) watch(watcher int) ipc.Watch { return st.Watches[watcher] }

// ipcVersion is the version of the IPC protocol the old lys-wm and the
// clients it hands over speak; one that does not say speaks version 1.
func (st *handoverState) ipcVersion() int {
	return max(st.IPCVersion, 1)
}

type upgrader struct {
	loop    *loop.Loop
	comp    *compositor.Compositor
	display *server.Display
	srv     *ipc.Server
	xw      *xwayland.Server
	args    []string
	path    string
	runtime string
	holder  *session.Holder
	spawner *spawn.Spawner
	opened  opened
	held    []*os.File
	running bool
	spawned bool
	x11Wait bool
	x11Err  error
}

func preflight(spawner *spawn.Spawner, binary, configPath, runtime string) (preflightInfo, error) {
	var out, errOut bytes.Buffer
	args := []string{binary, "--handover-info", "--config", configPath}
	if runtime != "" {
		args = append(args, "--runtime", runtime)
	}
	p, err := spawner.Spawn(spawn.Command{Path: binary, Args: args, Env: os.Environ(), Stdout: &out, Stderr: &errOut})
	if err != nil {
		return preflightInfo{}, fmt.Errorf("%s does not answer as a lys-wm that can take over: %w", binary, err)
	}
	if err := waitWithin(p, preflightLimit); err != nil {
		return preflightInfo{}, fmt.Errorf("%s does not answer as a lys-wm that can take over: %w: %s", binary, err, strings.TrimSpace(errOut.String()))
	}
	var info preflightInfo
	if err := json.Unmarshal(out.Bytes(), &info); err != nil {
		return preflightInfo{}, fmt.Errorf("%s answered %q, which is not a handover description: %w", binary, out.String(), err)
	}
	return info, nil
}

// waitWithin waits for p to exit, and kills it when it has not by limit.
func waitWithin(p *spawn.Process, limit time.Duration) error {
	killed := make(chan error, 1)
	timer := time.AfterFunc(limit, func() { killed <- p.Signal(syscall.SIGKILL) })
	err := p.Wait()
	if timer.Stop() {
		return err
	}
	if kill := <-killed; !errors.Is(kill, os.ErrProcessDone) {
		return errors.Join(fmt.Errorf("still running after %v", limit), kill, err)
	}
	return err
}

func refusal(binary string, info preflightInfo) error {
	if info.Format != handover.Format {
		return fmt.Errorf("%w: %s hands over in format %d, this lys-wm in format %d; log out to move between them", errRefused, binary, info.Format, handover.Format)
	}
	if info.Holder != session.HolderProtocol {
		return fmt.Errorf("%w: %s speaks holder protocol %d, this session's holder %d; log out to move between them", errRefused, binary, info.Holder, session.HolderProtocol)
	}
	if info.Config != "" {
		return fmt.Errorf("%s rejects the config: %s", binary, info.Config)
	}
	return nil
}

func (u *upgrader) blockers(x11 string) error {
	why := u.comp.UpgradeBlockers()
	if u.opened.native != nil && u.opened.native.paused() {
		why = append(why, "this session is not on the active VT")
	}
	for _, k := range u.display.Unkeepable(u.skipClient) {
		if k.PID == 0 {
			why = append(why, k.Reason)
			continue
		}
		why = append(why, fmt.Sprintf("the client of pid %d cannot be kept: %s", k.PID, k.Reason))
	}
	if x11 != "" {
		why = append(why, x11)
	}
	if len(why) > 0 {
		return fmt.Errorf("%w: %s", errRefused, strings.Join(why, "; "))
	}
	return nil
}

func (u *upgrader) prepareX11(then func(x11 string) error) error {
	if u.xw == nil {
		return then("")
	}
	return u.xw.PrepareHandover(func(_ []xwayland.Client, err error) error {
		if err != nil {
			return then(err.Error())
		}
		return then("")
	})
}

func (u *upgrader) releaseX11() error {
	if u.xw == nil {
		return nil
	}
	return u.xw.HandoverFailed()
}

func (u *upgrader) skipClient(c *server.Client) bool {
	return u.xw != nil && u.xw.LeftBehind(c)
}

func (u *upgrader) start(params wmipc.UpgradeParams, conn *os.File, done func(wmipc.UpgradeResult, error)) {
	binary := params.Binary
	done = refusedAsResult(done)
	if params.Notice {
		done = u.noticed(binary, done)
	}
	if !filepath.IsAbs(binary) {
		done(wmipc.UpgradeResult{}, fmt.Errorf("the binary %q is not an absolute path", binary))
		return
	}
	same, err := runsBinary(binary)
	if err != nil {
		done(wmipc.UpgradeResult{}, err)
		return
	}
	if same {
		done(wmipc.UpgradeResult{PID: os.Getpid(), Binary: binary, Clients: len(u.display.Clients()), Windows: len(u.comp.Snapshot().Windows), Unchanged: true}, nil)
		return
	}
	if u.holder == nil {
		done(wmipc.UpgradeResult{}, errNoHolder)
		return
	}
	if u.running {
		done(wmipc.UpgradeResult{}, errors.New("an upgrade is already running"))
		return
	}
	u.running = true
	finish := func(err error) {
		u.running = false
		done(wmipc.UpgradeResult{}, errors.Join(err, u.releaseX11()))
	}
	go func() {
		info, err := preflight(u.spawner, binary, u.path, u.runtime)
		u.loop.Hand("the upgrade preflight of "+binary, func() error {
			if err == nil {
				err = refusal(binary, info)
			}
			if err != nil {
				finish(err)
				return nil
			}
			return u.prepareX11(func(x11 string) error {
				if err := u.blockers(x11); err != nil {
					finish(err)
					return nil
				}
				u.quiesce(binary, conn, finish)
				return nil
			})
		})
	}()
}

// refusedAsResult answers an upgrade refused with nothing changed as a
// result that says why, so that only an upgrade that failed is an error.
func refusedAsResult(done func(wmipc.UpgradeResult, error)) func(wmipc.UpgradeResult, error) {
	return func(result wmipc.UpgradeResult, err error) {
		if errors.Is(err, errRefused) {
			done(wmipc.UpgradeResult{Refused: err.Error()}, nil)
			return
		}
		done(result, err)
	}
}

func (u *upgrader) noticed(binary string, done func(wmipc.UpgradeResult, error)) func(wmipc.UpgradeResult, error) {
	return func(result wmipc.UpgradeResult, err error) {
		failure := compositor.UpgradeFailure{}
		if err != nil {
			failure = compositor.UpgradeFailure{Binary: binary, Reason: err.Error()}
		}
		u.comp.ShowUpgradeFailure(failure)
		done(result, err)
	}
}

func runsBinary(binary string) (bool, error) {
	self, err := os.Stat(kernfs.SelfExecutable)
	if err != nil {
		return false, fmt.Errorf("find the binary this lys-wm runs: %w", err)
	}
	next, err := os.Stat(binary)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read %s: %w", binary, err)
	}
	return os.SameFile(self, next), nil
}

func (u *upgrader) quiesce(binary string, conn *os.File, finish func(error)) {
	resume := func(cause error) {
		var unpark error
		switch {
		case u.opened.native == nil:
		case u.spawned:
			unpark = u.opened.native.reclaim()
		default:
			unpark = u.opened.native.unpark()
		}
		u.spawned = false
		for _, f := range u.held {
			_ = f.Close()
		}
		u.held = nil
		finish(errors.Join(cause, unpark, u.srv.ResumeAccept(), u.display.Resume(), u.comp.Resume()))
	}
	if err := errors.Join(u.srv.PauseAccept(), u.display.Park(), u.comp.Settle()); err != nil {
		resume(fmt.Errorf("stop for the handover: %w", err))
		return
	}
	native := u.opened.native
	if native != nil {
		if err := native.parkInput(); err != nil {
			resume(fmt.Errorf("stop for the handover: %w", err))
			return
		}
	}
	deadline := time.Now().Add(quiesceLimit)
	var timer *loop.Timer
	var err error
	timer, err = u.loop.AddTimer(func() error {
		var devices []displayDevice
		if native != nil {
			devices = native.displayDevices()
		}
		why, parkErr := quiet(u.comp, devices)
		if parkErr != nil {
			resume(fmt.Errorf("stop for the handover: %w", parkErr))
			return timer.Remove()
		}
		if why == "" && u.xw != nil {
			switch {
			case u.xw.Unprepared():
				if !u.x11Wait && u.x11Err == nil {
					u.x11Wait = true
					if err := u.xw.PrepareHandover(func(_ []xwayland.Client, err error) error {
						u.x11Wait = false
						u.x11Err = err
						return nil
					}); err != nil {
						u.x11Wait = false
						u.x11Err = err
					}
				}
				if u.x11Err != nil {
					why = u.x11Err.Error()
				} else {
					why = "Xwayland started again while the upgrade was under way"
				}
			case u.x11Err != nil:
				why = u.x11Err.Error()
			default:
				why = u.xw.Busy()
			}
		}
		if why == "" {
			if u.xw != nil {
				if err := u.xw.GrabForHandover(); err != nil {
					resume(fmt.Errorf("stop for the handover: %w", err))
					return timer.Remove()
				}
			}
			if err := timer.Remove(); err != nil {
				return err
			}
			u.spawn(binary, conn, resume)
			return nil
		}
		if time.Now().After(deadline) {
			resume(fmt.Errorf("%w: %s for over %v", errRefused, why, quiesceLimit))
			return timer.Remove()
		}
		return timer.Arm(quiesceStep)
	})
	if err != nil {
		resume(err)
		return
	}
	if err := timer.Arm(quiesceStep); err != nil {
		resume(err)
	}
}

type quiescent interface {
	Busy() string
	Park()
}

type displayDevice interface {
	Flipping() string
	Park() error
}

func quiet(comp quiescent, devices []displayDevice) (string, error) {
	if why := comp.Busy(); why != "" {
		return why, nil
	}
	comp.Park()
	for _, d := range devices {
		if why := d.Flipping(); why != "" {
			return why, nil
		}
	}
	var errs []error
	for _, d := range devices {
		errs = append(errs, d.Park())
	}
	return "", errors.Join(errs...)
}

func (u *upgrader) state(conn *os.File, t *handover.FDs) (*handoverState, error) {
	if u.xw != nil && u.xw.Unprepared() {
		return nil, fmt.Errorf("%w: an X11 client started Xwayland again while the upgrade was under way; repeat the upgrade", errRefused)
	}
	cs, kept, err := u.comp.HandoverState(t, u.skipClient)
	if err != nil {
		return nil, err
	}
	ln, err := u.srv.ListenerFD()
	if err != nil {
		return nil, fmt.Errorf("the IPC listener: %w", err)
	}
	u.held = append(u.held, ln)
	st := &handoverState{Format: handover.Format, Compositor: cs, IPCVersion: wmipc.Version}
	if st.IPC, err = passOn(t, "the IPC listener", ln); err != nil {
		return nil, err
	}
	if st.Reply, err = passOn(t, "the upgrade request", conn); err != nil {
		return nil, err
	}
	if st.Stderr, err = passOn(t, "stderr", os.Stderr); err != nil {
		return nil, err
	}
	if u.xw != nil {
		x, err := u.xw.HandoverState(t, kept)
		if err != nil {
			return nil, err
		}
		st.X = &x
	}
	watchers, err := u.srv.WatchFiles()
	if err != nil {
		return nil, err
	}
	for _, w := range watchers {
		u.held = append(u.held, w.File)
	}
	st.Watches = make(map[int]ipc.Watch, len(watchers))
	for _, w := range watchers {
		i, err := passOn(t, "an IPC watcher", w.File)
		if err != nil {
			return nil, err
		}
		st.Watchers = append(st.Watchers, i)
		st.Watches[i] = w.Watch
	}
	return st, nil
}

func passOn(t *handover.FDs, what string, c syscall.Conn) (int, error) {
	raw, err := c.SyscallConn()
	if err != nil {
		return 0, fmt.Errorf("keep %s for the new process: %w", what, err)
	}
	var i int
	if err := raw.Control(func(fd uintptr) { i = t.Add(int(fd)) }); err != nil {
		return 0, fmt.Errorf("keep %s for the new process: %w", what, err)
	}
	return i, nil
}

type tail struct {
	mu     sync.Mutex
	buf    []byte
	closed chan struct{}
}

func (w *tail) follow(f *os.File) {
	defer close(w.closed)
	defer f.Close()
	if _, err := io.Copy(w, f); err != nil {
		fmt.Fprintf(w, "lys-wm: %v\n", err)
	}
}

func (w *tail) settled() string {
	select {
	case <-w.closed:
	case <-time.After(stderrSettle):
	}
	return w.String()
}

func (w *tail) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf = append(w.buf, p...)
	if len(w.buf) > stderrTail {
		w.buf = w.buf[len(w.buf)-stderrTail:]
	}
	_, _ = os.Stderr.Write(p)
	return len(p), nil
}

func (w *tail) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return strings.TrimSpace(string(w.buf))
}

func (u *upgrader) spawn(binary string, conn *os.File, resume func(error)) {
	pair, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		resume(fmt.Errorf("socketpair for the handover: %w", err))
		return
	}
	var stderrPipe [2]int
	if err := unix.Pipe2(stderrPipe[:], unix.O_CLOEXEC); err != nil {
		resume(errors.Join(fmt.Errorf("pipe for the new lys-wm's stderr: %w", err), unix.Close(pair[0]), unix.Close(pair[1])))
		return
	}
	logs := &tail{closed: make(chan struct{})}
	go logs.follow(os.NewFile(uintptr(stderrPipe[0]), "the new lys-wm's stderr"))
	t := &handover.FDs{}
	st, err := u.state(conn, t)
	if err != nil {
		t.CloseOwned()
		resume(errors.Join(fmt.Errorf("describe the session: %w", err), unix.Close(pair[0]), unix.Close(pair[1]), unix.Close(stderrPipe[1])))
		return
	}
	peer := &handoverPeer{fd: pair[0]}
	end := u.handoverEnd(resume)
	u.spawned = true
	pid, err := u.holder.Spawn(session.Successor{Binary: binary, Args: u.args, Handover: pair[1], Stderr: stderrPipe[1]}, func() {
		peer.shutdown()
		end.exit()
	})
	err = errors.Join(err, unix.Close(pair[1]), unix.Close(stderrPipe[1]))
	if err != nil {
		t.CloseOwned()
		resume(errors.Join(fmt.Errorf("start %s: %w", binary, err), unix.Close(pair[0])))
		return
	}
	go u.drive(successor{binary: binary, pid: pid, peer: peer, logs: logs, end: end}, st, t)
}

func (u *upgrader) handoverEnd(resume func(error)) *handoverEnd {
	return &handoverEnd{resume: func(cause error) { resume(errors.Join(cause, u.reclaimX11())) }}
}

func (u *upgrader) reclaimX11() error {
	if u.xw == nil {
		return nil
	}
	return u.xw.OwnDisplay()
}

type handoverEnd struct {
	resume func(error)
	cause  error
	failed bool
	exited bool
}

func (e *handoverEnd) fail(cause error) {
	e.cause, e.failed = cause, true
	e.settle()
}

func (e *handoverEnd) exit() {
	e.exited = true
	e.settle()
}

func (e *handoverEnd) settle() {
	if e.failed && e.exited {
		e.resume(e.cause)
	}
}

type handoverPeer struct {
	mu sync.Mutex
	fd int
}

func (p *handoverPeer) shutdown() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.fd >= 0 {
		_ = unix.Shutdown(p.fd, unix.SHUT_RDWR)
	}
}

func (p *handoverPeer) close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.fd >= 0 {
		_ = unix.Close(p.fd)
		p.fd = -1
	}
}

type successor struct {
	binary string
	pid    int
	peer   *handoverPeer
	logs   *tail
	end    *handoverEnd
}

func (u *upgrader) drive(next successor, st *handoverState, t *handover.FDs) {
	fd, binary := next.peer.fd, next.binary
	fail := func(cause error) {
		_ = unix.Kill(next.pid, unix.SIGKILL)
		next.peer.close()
		why := next.logs.settled()
		u.loop.Hand("the failed handover to "+binary, func() error {
			next.end.fail(fmt.Errorf("%s did not take over and this lys-wm keeps running: %w: %s", binary, cause, why))
			return nil
		})
	}
	timer := time.AfterFunc(restoreLimit, next.peer.shutdown)
	defer timer.Stop()
	err := handover.Send(fd, st, t)
	t.CloseOwned()
	if err != nil {
		fail(err)
		return
	}
	var ready string
	if _, err := handover.Receive(fd, &ready); err != nil {
		fail(fmt.Errorf("wait for it to be ready: %w", err))
		return
	}
	if ready != stateReady {
		fail(fmt.Errorf("it answered %q", ready))
		return
	}
	if err := handover.Send(fd, stateCommit, nil); err != nil {
		fail(err)
		return
	}
	var ack string
	if _, err := handover.Receive(fd, &ack); err != nil || ack != stateAck {
		fail(fmt.Errorf("wait for it to take the commit: %q, %w", ack, err))
		return
	}
	u.loop.Hand("the committed handover to "+binary, func() error {
		defer os.Exit(0)
		if err := u.leave(); err != nil {
			fmt.Fprintf(os.Stderr, "lys-wm: %v\n", err)
		}
		if err := handover.Send(fd, stateRetired, nil); err != nil {
			fmt.Fprintf(os.Stderr, "lys-wm: tell %s this session stood down: %v\n", binary, err)
		}
		return nil
	})
}

func (u *upgrader) leave() error {
	u.display.HandOver()
	var errs []error
	if u.xw != nil {
		errs = append(errs, u.xw.RetainHandover())
	}
	if u.opened.native != nil {
		errs = append(errs, u.opened.native.retire())
	}
	return errors.Join(errs...)
}

func dialHolder(l *loop.Loop) (*session.Holder, error) {
	value := os.Getenv(holderEnv)
	if value == "" {
		return nil, nil
	}
	if err := os.Unsetenv(holderEnv); err != nil {
		return nil, fmt.Errorf("clear %s: %w", holderEnv, err)
	}
	fd, err := strconv.Atoi(value)
	if err != nil {
		return nil, fmt.Errorf("%s %q: %w", holderEnv, value, err)
	}
	unix.CloseOnExec(fd)
	return session.DialHolder(fd, l)
}

func holds(args []string, getenv func(string) string) bool {
	if getenv(holderEnv) != "" {
		return false
	}
	wanted := false
	for _, a := range args {
		switch strings.TrimLeft(a, "-") {
		case "check-config", "effective-config", "default-config", "config-schema", "handover-info", "h", "help":
			return false
		case "holder":
			wanted = true
		}
	}
	return wanted
}

type adoption struct {
	fd    int
	state *handoverState
	fds   *handover.FDs
}

func receiveHandover(fd int) (*adoption, error) {
	st := &handoverState{}
	t, err := handover.Receive(fd, st)
	if err != nil {
		return nil, fmt.Errorf("receive the session: %w", err)
	}
	if st.Format != handover.Format {
		return nil, fmt.Errorf("the session is in handover format %d, this lys-wm reads %d", st.Format, handover.Format)
	}
	return &adoption{fd: fd, state: st, fds: t}, nil
}

func (a *adoption) file(i int, name string) (*os.File, error) {
	fd, err := a.fds.Get(i)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), name), nil
}

type adopted struct {
	a         *adoption
	loop      *loop.Loop
	comp      *compositor.Compositor
	xw        *xwayland.Server
	srv       *ipc.Server
	holder    *session.Holder
	release   func() error
	reply     *os.File
	binary    string
	committed *bool
	stop      func(error)
	gate      func(then func() error) error
}

func (a *adopted) begin() error {
	release, err := a.comp.AdoptHandover(a.a.state.Compositor, a.a.fds)
	if err != nil {
		return err
	}
	a.release = release
	if a.xw != nil {
		if err := a.xw.RestoreHandover(); err != nil {
			return err
		}
	}
	if a.reply, err = a.a.file(a.a.state.Reply, "upgrade-reply"); err != nil {
		return err
	}
	return a.watch()
}

func (a *adopted) watch() error {
	var timer *loop.Timer
	var err error
	settled := false
	waits := ""
	wait := func(why string) error {
		if why != waits {
			waits = why
			fmt.Fprintln(os.Stderr, "lys-wm: taking over waits for "+why)
		}
		return timer.Arm(quiesceStep)
	}
	timer, err = a.loop.AddTimer(func() error {
		if !settled {
			if why := a.comp.Busy(); why != "" {
				return wait(why)
			}
			if err := a.comp.FinishAdoption(); err != nil {
				return err
			}
			settled = true
		}
		if unshown := a.comp.AdoptionUnshown(); len(unshown) > 0 {
			return wait("a frame on " + strings.Join(unshown, ", "))
		}
		if err := timer.Remove(); err != nil {
			return err
		}
		go a.handshake()
		return nil
	})
	if err != nil {
		return err
	}
	return timer.Arm(quiesceStep)
}

func (a *adopted) handshake() {
	abort := func(err error) {
		a.loop.Hand("the aborted adoption", func() error {
			a.stop(fmt.Errorf("the handover: %w", err))
			return nil
		})
	}
	if err := handover.Send(a.a.fd, stateReady, nil); err != nil {
		abort(err)
		return
	}
	var commit string
	if _, err := handover.Receive(a.a.fd, &commit); err != nil || commit != stateCommit {
		abort(fmt.Errorf("wait for the commit: %q, %w", commit, err))
		return
	}
	if err := a.holder.Commit(); err != nil {
		abort(fmt.Errorf("tell the holder this process took over: %w", err))
		return
	}
	stderr, err := a.a.fds.Get(a.a.state.Stderr)
	if err != nil {
		abort(err)
		return
	}
	if err := unix.Dup3(stderr, unix.Stderr, 0); err != nil {
		abort(fmt.Errorf("keep the session's stderr: %w", err))
		return
	}
	if a.xw != nil {
		if err := a.xw.OwnDisplay(); err != nil {
			abort(err)
			return
		}
	}
	if err := handover.Send(a.a.fd, stateAck, nil); err != nil {
		abort(err)
		return
	}
	var retired string
	if _, err := handover.Receive(a.a.fd, &retired); err != nil || retired != stateRetired {
		abort(fmt.Errorf("wait for the old lys-wm to stand down: %q, %w", retired, err))
		return
	}
	time.Sleep(200 * time.Millisecond)
	a.loop.Hand("the adoption commit", a.commit)
}

func (a *adopted) commit() error {
	*a.committed = true
	a.comp.Display().TakeOver()
	if err := a.release(); err != nil {
		return fmt.Errorf("release the clients: %w", err)
	}
	if err := a.comp.CompleteAdoption(); err != nil {
		return err
	}
	a.srv.Start()
	for _, n := range a.a.state.Watchers {
		f, err := a.a.file(n, "ipc-watcher")
		if err != nil {
			return err
		}
		if a.a.state.ipcVersion() != wmipc.Version {
			if err := f.Close(); err != nil {
				return fmt.Errorf("end an IPC watcher of another protocol version: %w", err)
			}
			continue
		}
		if err := a.srv.AdoptWatcher(f, a.a.state.watch(n)); err != nil {
			return err
		}
	}
	if a.xw == nil {
		return a.replyUpgrade()
	}
	return a.gate(func() error { return a.xw.TakeOver(a.replyUpgrade) })
}

func takeoverGate(l *loop.Loop) (func(then func() error) error, error) {
	path := os.Getenv(takeoverGateEnv)
	if path == "" {
		return func(then func() error) error { return then() }, nil
	}
	if err := os.Unsetenv(takeoverGateEnv); err != nil {
		return nil, fmt.Errorf("clear %s: %w", takeoverGateEnv, err)
	}
	return func(then func() error) error {
		go func() {
			err := awaitGate(path)
			l.Hand("the opened takeover gate", func() error { return errors.Join(err, then()) })
		}()
		return nil
	}, nil
}

func awaitGate(path string) error {
	f, err := os.Open(path) //nolint:gosec // the path the session was started with in LYS_WM_TAKEOVER_GATE
	if err != nil {
		return fmt.Errorf("open the takeover gate %s: %w", path, err)
	}
	_, err = f.Read(make([]byte, 1))
	if err = errors.Join(err, f.Close()); err != nil {
		return fmt.Errorf("wait at the takeover gate %s: %w", path, err)
	}
	return nil
}

func (a *adopted) replyUpgrade() error {
	snap := a.comp.Snapshot()
	err := ipc.ReplyUpgrade(a.reply, a.a.state.ipcVersion(), wmipc.UpgradeResult{PID: os.Getpid(), Binary: a.binary, Clients: len(a.a.state.Compositor.Display.Clients), Windows: len(snap.Windows)})
	return errors.Join(err, a.reply.Close(), unix.Close(a.a.fd))
}
