// Command lys-splash is the lys desktop's boot splash. Run as plymouthd, or
// as lys-splash with --mode first, it is the daemon; run as
// lys-splash-shutdown-hook, it is systemd-shutdown's last word to the
// splash; run as plymouth, or as lys-splash with anything else, it is the
// client.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/desktop/gcpolicy"
	"github.com/stubbedev/lys/desktop/splashframe"
	"github.com/stubbedev/lys/lib/atomicfile"
	"github.com/stubbedev/lys/lib/sdnotify"
	"github.com/stubbedev/lys/lib/vtconsole"
	"github.com/stubbedev/lys/splash/internal/asynclog"
	"github.com/stubbedev/lys/splash/internal/client"
	"github.com/stubbedev/lys/splash/internal/console"
	"github.com/stubbedev/lys/splash/internal/daemon"
	"github.com/stubbedev/lys/splash/internal/keymap"
	"github.com/stubbedev/lys/splash/internal/kms"
	"github.com/stubbedev/lys/splash/internal/kmsg"
	"github.com/stubbedev/lys/splash/internal/protocol"
	"github.com/stubbedev/lys/splash/internal/server"
	"github.com/stubbedev/lys/splash/internal/theme"
)

const (
	defaultTheme  = "/etc/lys-splash/theme.yaml"
	daemonizedEnv = "LYS_SPLASH_DAEMONIZED"
	readyTimeout  = 30 * time.Second
	logFlushWait  = 2 * time.Second
	selfExe       = "/proc/self/exe"
	shutdownHook  = "lys-splash-shutdown-hook"
)

func main() {
	os.Exit(run(os.Args))
}

// logTarget is where a detached daemon's or the shutdown hook's
// standard error leads.
type logTarget uint8

const (
	logsToStderr logTarget = iota
	logsToKmsg
)

var logTargets = [...]string{logsToStderr: "stderr", logsToKmsg: "kmsg"}

func (t logTarget) String() string { return logTargets[t] }

// daemonizedAs is what daemonizedEnv, set to value, says of this
// process: whether it is the daemon a plymouthd start detached, and the
// log target its standard error leads to. Unset is a process not
// detached, which logs to its own standard error.
func daemonizedAs(value string) (target logTarget, daemonized bool, err error) {
	if value == "" {
		return logsToStderr, false, nil
	}
	for t, name := range logTargets {
		if name == value {
			return logTarget(t), true, nil
		}
	}
	return 0, false, fmt.Errorf("%s=%q is no log target: %s or %s", daemonizedEnv, value, logsToStderr, logsToKmsg)
}

type role uint8

const (
	clientRole role = iota
	daemonRole
	plymouthdRole
	shutdownHookRole
)

func roleOf(argv []string) role {
	switch name := filepath.Base(strings.TrimPrefix(argv[0], string(daemon.RootStorageMarker))); {
	case name == shutdownHook:
		return shutdownHookRole
	case name == "plymouthd":
		return plymouthdRole
	case name == "plymouth":
		return clientRole
	case len(argv) > 1 && (argv[1] == "--mode" || strings.HasPrefix(argv[1], "--mode=")):
		return daemonRole
	}
	return clientRole
}

func run(argv []string) int {
	c := client.Client{Socket: protocol.SocketName, Stdout: os.Stdout, Stderr: os.Stderr, Command: client.RunCommand}
	switch roleOf(argv) {
	case clientRole:
		return c.Main(argv[1:])
	case shutdownHookRole:
		return shutdownHookMain(c, argv)
	case daemonRole:
		return runDaemon(argv, false)
	case plymouthdRole:
		return runDaemon(argv, true)
	}
	panic(fmt.Sprintf("lys-splash: role %d of %q", roleOf(argv), argv))
}

func shutdownHookMain(c client.Client, argv []string) (code int) {
	stderr, target, closeStderr := detachedStderr(kmsg.Path, slog.New(slog.NewTextHandler(os.Stderr, nil)))
	defer func() {
		if err := closeStderr(); err != nil {
			fmt.Fprintf(os.Stderr, "%s: closing %s: %v\n", argv[0], kmsg.Path, err)
		}
	}()
	log := slog.New(logHandler(stderr, target, slog.LevelInfo))
	lockMemory(unix.Mlockall, log)
	return runShutdownHook(c, argv, log)
}

const memoryLockFlags = unix.MCL_CURRENT | unix.MCL_FUTURE

func lockMemory(mlockall func(flags int) error, log *slog.Logger) {
	if err := mlockall(memoryLockFlags); err != nil {
		log.Error("running with memory that can be paged out, so code not yet read faults once the storage it is paged in from is gone",
			"err", fmt.Errorf("lock every page with mlockall(MCL_CURRENT|MCL_FUTURE): %w", err))
	}
}

func lockMemoryFor(mode daemon.Mode, mlockall func(flags int) error, log *slog.Logger) {
	if mode.Stopping() {
		lockMemory(mlockall, log.With("mode", mode))
	}
}

// runShutdownHook runs as systemd-shutdown runs a hook: it asks the splash
// spared from the killing to fade its group out, and returns once the frame
// is the logo alone.
func runShutdownHook(c client.Client, argv []string, log *slog.Logger) int {
	var stderr bytes.Buffer
	c.Stderr = &stderr
	log = log.With("args", argv[1:])
	log.Info("asking the splash to fade its status group out")
	switch code := c.Main([]string{"quit", "--retain-splash"}); code {
	case client.ExitOK:
		log.Info("the splash faded its status group out")
		return code
	case client.ExitNoDaemon:
		log.Info("no splash runs, so there is no status group to fade out")
		return client.ExitOK
	default:
		log.Error("asking the splash to fade its status group out", "exit", code, "err", strings.TrimSpace(stderr.String()))
		return code
	}
}

type options struct {
	mode     daemon.Mode
	theme    string
	pidFile  string
	noDaemon bool
	debug    bool
}

func parseOptions(name string, args []string, stderr io.Writer) (options, error) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	mode := fs.String("mode", "boot", "what the splash shows for: boot, shutdown, reboot, kexec or updates")
	o := options{}
	fs.StringVar(&o.theme, "theme", defaultTheme, "the theme.yaml")
	fs.StringVar(&o.pidFile, "pid-file", "", "write the daemon's pid here")
	fs.BoolVar(&o.noDaemon, "no-daemon", false, "as plymouthd, stay in the foreground")
	fs.BoolVar(&o.debug, "debug", false, "log at debug level")
	fs.Bool("attach-to-session", true, "accepted for plymouthd's command line; the splash always runs on the console's session")
	if err := fs.Parse(args); err != nil {
		return options{}, err
	}
	if fs.NArg() > 0 {
		return options{}, fmt.Errorf("%s: unexpected %q", name, fs.Arg(0))
	}
	var err error
	o.mode, err = daemon.ParseMode(*mode)
	return o, err
}

func runDaemon(argv []string, plymouthd bool) int {
	signal.Ignore(syscall.SIGPIPE)
	o, err := parseOptions(filepath.Base(argv[0]), argv[1:], os.Stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	target, daemonized, err := daemonizedAs(os.Getenv(daemonizedEnv))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	level := slog.LevelInfo
	if o.debug {
		level = slog.LevelDebug
	}
	log := slog.New(logHandler(os.Stderr, target, level))
	initrd, err := daemon.InInitrd()
	if err != nil {
		log.Error("starting", "err", err)
		return 1
	}
	closeBeforeRemoval, err := kms.SystemPaths.ClientsMustCloseBeforeRemoval()
	if err != nil {
		log.Error("starting", "err", err)
		return 1
	}
	if daemon.NeedsReexec(o.mode, argv[0], initrd, closeBeforeRemoval) {
		marked := append([]string{string(daemon.RootStorageMarker) + argv[0]}, argv[1:]...)
		err := unix.Exec(selfExe, marked, os.Environ())
		log.Error("re-executing with argv[0] marked for systemd to spare the splash", "err", err)
		return 1
	}
	if plymouthd && !o.noDaemon && !daemonized {
		if err := daemonize(argv, log); err != nil {
			log.Error("daemonizing", "err", err)
			return 1
		}
		return 0
	}
	lockMemoryFor(o.mode, unix.Mlockall, log)
	gcpolicy.Apply(gcpolicy.Resident)
	if err := serve(o, log); err != nil {
		log.Error("the splash failed", "err", err)
		return 1
	}
	return 0
}

// logHandler logs to w as a log target of detachedStderr's.
func logHandler(w io.Writer, target logTarget, level slog.Level) slog.Handler {
	if target == logsToKmsg {
		return kmsg.NewHandler(w, os.Getpid(), level)
	}
	return slog.NewTextHandler(w, &slog.HandlerOptions{Level: level})
}

func daemonize(argv []string, log *slog.Logger) error {
	addr := "@lys-splash-ready-" + rand.Text()
	ready, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: addr, Net: "unixgram"})
	if err != nil {
		return fmt.Errorf("listen for the daemon's readiness: %w", err)
	}
	err = startDetached(argv, addr, ready, log)
	if cerr := ready.Close(); cerr != nil {
		err = errors.Join(err, fmt.Errorf("close the readiness socket: %w", cerr))
	}
	return err
}

// detachedStderr opens where a detached daemon or the shutdown hook logs: the
// kernel's log buffer, with this process's own standard error for a kernel
// without one. It names the log target for logHandler.
func detachedStderr(path string, log *slog.Logger) (stderr *os.File, target logTarget, closeFile func() error) {
	f, err := os.OpenFile(path, os.O_WRONLY, 0) //nolint:gosec // the path is the kernel's device
	if err != nil {
		log.Warn("logging to this standard error, not the kernel's log", "err", err)
		return os.Stderr, logsToStderr, func() error { return nil }
	}
	return f, logsToKmsg, f.Close
}

func startDetached(argv []string, addr string, ready *net.UnixConn, log *slog.Logger) (err error) {
	stderr, target, closeStderr := detachedStderr(kmsg.Path, log)
	defer func() { err = errors.Join(err, closeStderr()) }()
	cmd := exec.Command(selfExe, argv[1:]...) //nolint:gosec // the daemon re-runs itself with its own arguments
	cmd.Args[0] = argv[0]
	cmd.Stderr = stderr
	cmd.Env = append(os.Environ(), daemonizedEnv+"="+target.String(), sdnotify.Env+"="+addr)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start the daemon: %w", err)
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	got := make(chan error, 1)
	go func() { got <- awaitReady(ready) }()
	select {
	case err := <-got:
		if err != nil {
			return errors.Join(err, cmd.Process.Kill())
		}
		return nil
	case err := <-exited:
		return fmt.Errorf("the daemon exited before it was ready: %w", err)
	}
}

func awaitReady(c *net.UnixConn) error {
	if err := c.SetReadDeadline(time.Now().Add(readyTimeout)); err != nil {
		return err
	}
	buf := make([]byte, 256)
	for {
		n, err := c.Read(buf)
		if err != nil {
			return fmt.Errorf("wait for the daemon to be ready: %w", err)
		}
		for line := range strings.SplitSeq(string(buf[:n]), "\n") {
			if line == "READY=1" {
				return nil
			}
		}
	}
}

func writePid(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { //nolint:gosec // the pid file is world-readable, as plymouthd's is
		return fmt.Errorf("create the pid file's directory: %w", err)
	}
	return atomicfile.WriteFile(path, []byte(strconv.Itoa(os.Getpid())+"\n"), 0o644)
}

// listen takes the protocol's socket. With another daemon listening it
// reports ready to notify and returns no server, as plymouthd exits 0 when
// one is already running.
func listen(socket, notify string, log *slog.Logger) (*server.Server, error) {
	srv, err := server.Listen(socket, 0, log)
	if errors.Is(err, server.ErrRunning) {
		log.Info("a splash is already running", "socket", socket)
		return nil, sdnotify.Notify(notify, "READY=1")
	}
	return srv, err
}

func forgetLastFrame() error {
	if err := os.Remove(splashframe.LastFramePath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove the record of the last frame: %w", err)
	}
	return nil
}

func serve(o options, base *slog.Logger) (err error) {
	logs := asynclog.New(base.Handler())
	defer logs.Flush(logFlushWait)
	log := slog.New(logs)
	notify := os.Getenv(sdnotify.Env)
	srv, err := listen(protocol.SocketName, notify, log)
	if srv == nil {
		return err
	}
	t, err := theme.Load(o.theme)
	if err != nil {
		log.Warn("falling back to the default theme", "err", err)
	}
	bgrt, err := splashframe.LoadBGRT(splashframe.BGRTDir)
	if err != nil {
		log.Warn("drawing without the firmware's logo", "err", err)
	}
	var vt daemon.Terminal
	switch v, err := console.OpenActive(console.SystemPaths); {
	case errors.Is(err, console.ErrNoVT):
		log.Info("no VT: no keys are read, so prompts get no answer", "err", err)
	case err != nil:
		log.Warn("running without the VT", "err", err)
	default:
		vt = v
	}
	var capture daemon.Console
	if c, err := console.CaptureConsole(console.SystemPaths); err != nil {
		log.Warn("showing no boot messages", "err", err)
	} else {
		capture = c
	}
	display, err := kms.Open(kms.SystemPaths, log)
	if err != nil {
		err = errors.Join(err, srv.Close())
		if vt != nil {
			err = errors.Join(err, vt.Restore())
		}
		if capture != nil {
			err = errors.Join(err, capture.Leave())
		}
		return err
	}
	if o.pidFile != "" {
		if err := writePid(o.pidFile); err != nil {
			log.Warn("writing the pid file", "err", err)
		} else {
			defer func() {
				if rerr := os.Remove(o.pidFile); rerr != nil && !errors.Is(rerr, os.ErrNotExist) { //nolint:gosec // the pid file is the administrator's --pid-file
					err = errors.Join(err, rerr)
				}
			}()
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	cfg := daemon.Config{
		Mode:                      o.mode,
		ThemePath:                 o.theme,
		Server:                    srv,
		Notify:                    notify,
		Chroot:                    daemon.SwitchRoot,
		BootDuration:              daemon.BootDurationFile,
		LoadBootDuration:          daemon.LoadBootDuration,
		SaveBootDuration:          daemon.SaveBootDuration,
		LoadTheme:                 theme.Load,
		BGRT:                      bgrt,
		RasterizeLogo:             theme.RasterizeLogo,
		SaveLastFrame:             func(f splashframe.LastFrame) error { return splashframe.SaveLastFrame(splashframe.LastFramePath, f) },
		ForgetLastFrame:           forgetLastFrame,
		UnbindFramebufferConsoles: vtconsole.System.UnbindFramebuffer,
		LoadKeymap:                func() (string, error) { return keymap.Load("/") },
		Clock:                     daemon.SystemClock{},
		Log:                       log,
	}
	return daemon.Run(ctx, cfg, t, daemon.Devices{Display: &daemon.KMS{Display: display}, VT: vt, Console: capture})
}
