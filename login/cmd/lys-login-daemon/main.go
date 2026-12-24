// Command lys-login-daemon is lys-login's display manager. It stays up as
// long as the machine, and one worker of it as long as each session, so it is
// a program of its own that links none of the screens: lys-login draws them.
//
//	lys-login-daemon run --vt N --service NAME --greeter-user NAME
//	                     --compositor PATH [--runtime-dir DIR] [--splash PATH]
//	                     [-- <greet args...>]
//	lys-login-daemon upgrade [-- <run args...>]
//
// run is the display manager in place of greetd: run as root on a VT, it
// shows the greeter, the lys-login beside it, in a lys-wm kiosk and starts the
// session a user logs in to (its workers are `lys-login-daemon worker`,
// started by it). upgrade, run as root from the new build, moves the running
// daemon to that build in place: its sessions keep running on the workers they
// have, and a failure leaves the old daemon running and says why.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"slices"

	"github.com/stubbedev/lys/lib/sdnotify"
	"github.com/stubbedev/lys/lib/userdb"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/login/cursorrecord"
	"github.com/stubbedev/lys/login/dmsocket"
	"github.com/stubbedev/lys/login/internal/auth"
	"github.com/stubbedev/lys/login/internal/dm"
	"github.com/stubbedev/lys/login/internal/greeteroptions"
	"github.com/stubbedev/lys/login/internal/greeterstate"
	"github.com/stubbedev/lys/login/internal/keyboard"
	"github.com/stubbedev/lys/login/internal/sessions"
	"github.com/stubbedev/lys/login/program"
)

const usage = "usage: lys-login-daemon run [options] [-- <greet args...>] | lys-login-daemon upgrade [-- <run args...>]"

func init() { runtime.LockOSThread() }

func releaseMainThreadUnlessWorker(mode string) {
	if mode != dm.WorkerMode {
		runtime.UnlockOSThread()
	}
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	releaseMainThreadUnlessWorker(os.Args[1])
	args := os.Args[2:]
	switch os.Args[1] {
	case "run":
		os.Exit(run(args))
	case dm.ResumeMode:
		os.Exit(daemonResume(args))
	case "upgrade":
		os.Exit(upgrade(args))
	case dm.WorkerMode:
		os.Exit(worker(args))
	default:
		fmt.Fprintf(os.Stderr, "lys-login-daemon: unknown mode %q\n%s\n", os.Args[1], usage)
		os.Exit(2)
	}
}

// workerFlags are the flags every worker takes.
func workerFlags(fs *flag.FlagSet) *dm.WorkerOptions {
	o := &dm.WorkerOptions{UserDB: userdb.SocketPath}
	fs.StringVar(&o.Service, "service", program.Login, "PAM service")
	fs.IntVar(&o.VT, "vt", 1, "virtual terminal")
	fs.StringVar(&o.Splash, "splash", "", "lys-splash, which the greeter takes the screen from")
	return o
}

func parseDaemonArgs(args []string) (dm.Options, int) {
	fs := flag.NewFlagSet("lys-login-daemon run", flag.ContinueOnError)
	wo := workerFlags(fs)
	greeterUser := fs.String("greeter-user", program.Greeter, "account the greeter runs as")
	compositor := fs.String("compositor", wmipc.Program, "the greeter's compositor")
	runtimeDir := fs.String("runtime-dir", dmsocket.DefaultRuntimeDir, "directory for the greeter's socket and the display manager's")
	autologinUser := fs.String("autologin", "", "log this user in once per boot, before the first greeter")
	autologinSession := fs.String("autologin-session", "", "the session id the autologin starts, else the last session or the first offered")
	if err := fs.Parse(args); err != nil {
		return dm.Options{}, 2
	}
	greet, err := greeteroptions.Parse(greeteroptions.SystemDefaults(xdg.OS), fs.Args())
	if err != nil {
		fmt.Fprintln(os.Stderr, "lys-login-daemon run: the greeter's arguments:", err)
		return dm.Options{}, 2
	}
	offered, err := greet.Sessions()
	if err != nil {
		fmt.Fprintln(os.Stderr, "lys-login-daemon run: the greeter would offer nothing to log into:", err)
		return dm.Options{}, 2
	}
	autologin, err := autologinFlags{user: *autologinUser, session: *autologinSession}.target(offered, greeterstate.LoadLast(greet.StatePath), greet.Env)
	if err != nil {
		fmt.Fprintln(os.Stderr, "lys-login-daemon run:", err)
		return dm.Options{}, 2
	}
	self, err := program.Self(program.Daemon)
	if err != nil {
		fmt.Fprintln(os.Stderr, "lys-login-daemon run:", err)
		return dm.Options{}, 1
	}
	return dm.Options{
		WorkerOptions: *wo, Self: self, GreeterUser: *greeterUser,
		Compositor: []string{*compositor}, Greeter: greet, Login: program.Beside(self, program.Login), RuntimeDir: *runtimeDir,
		CursorDir: cursorrecord.Dir,
		Keyboard:  keyboard.System,
		Splash:    wo.Splash, Args: args, Autologin: autologin,
	}, 0
}

type autologinFlags struct {
	user, session string
}

func (f autologinFlags) target(offered []sessions.Session, last string, env []string) (*dm.Autologin, error) {
	if f.user == "" {
		if f.session != "" {
			return nil, fmt.Errorf("--autologin-session %q without --autologin names nobody to log in", f.session)
		}
		return nil, nil
	}
	want := f.session
	if want == "" {
		want = last
	}
	picked := offered[0]
	if i := slices.IndexFunc(offered, func(s sessions.Session) bool { return s.ID == want }); i >= 0 {
		picked = offered[i]
	} else if f.session != "" {
		return nil, fmt.Errorf("--autologin-session %q is none of the sessions offered", f.session)
	}
	return &dm.Autologin{User: f.user, Session: picked.Started(env)}, nil
}

func run(args []string) int {
	o, code := parseDaemonArgs(args)
	if code != 0 {
		return code
	}
	if err := o.CheckLogin(); err != nil {
		fmt.Fprintln(os.Stderr, "lys-login-daemon run:", err)
		return 1
	}
	notify := os.Getenv(sdnotify.Env)
	if err := os.Unsetenv(sdnotify.Env); err != nil {
		fmt.Fprintln(os.Stderr, "lys-login-daemon run: keep the notify socket from the sessions:", err)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), dm.StopSignals...)
	defer stop()
	if err := dm.Run(ctx, o, func() error { return sdnotify.Notify(notify, "READY=1") }); err != nil {
		fmt.Fprintln(os.Stderr, "lys-login-daemon run:", err)
		return 1
	}
	return 0
}

func daemonResume(args []string) int {
	fs := flag.NewFlagSet("lys-login-daemon "+dm.ResumeMode, flag.ContinueOnError)
	check := fs.Bool(dm.ResumeCheckFlag, false, "only check that the handover can be resumed")
	stateFD := fs.Int(dm.ResumeStateFlag, -1, "the descriptor of the handed-over state")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	o, code := parseDaemonArgs(fs.Args())
	if code != 0 {
		return code
	}
	if *check {
		if err := auth.CheckLibrary(); err != nil {
			fmt.Fprintln(os.Stderr, "lys-login-daemon "+dm.ResumeMode+":", err)
			return 1
		}
		if err := dm.CheckResume(*stateFD, o, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "lys-login-daemon "+dm.ResumeMode+":", err)
			return 1
		}
		return 0
	}
	ctx, stop := signal.NotifyContext(context.Background(), dm.StopSignals...)
	defer stop()
	if err := dm.Resume(ctx, o, *stateFD); err != nil {
		fmt.Fprintln(os.Stderr, "lys-login-daemon "+dm.ResumeMode+":", err)
		return 1
	}
	return 0
}

func upgrade(args []string) int {
	fs := flag.NewFlagSet("lys-login-daemon upgrade", flag.ContinueOnError)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	o, code := parseDaemonArgs(fs.Args())
	if code != 0 {
		return code
	}
	running, err := dm.UpgradeSocket.Send(context.Background(), o.RuntimeDir, dm.UpgradeRequest{Exec: o.Self, Args: o.Args})
	if err != nil {
		fmt.Fprintln(os.Stderr, "lys-login-daemon upgrade:", err)
		return 1
	}
	fmt.Println("the display manager now runs", running)
	return 0
}

func worker(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "lys-login-daemon worker: greeter or session")
		return 2
	}
	kind := dm.WorkerKind(args[0])
	fs := flag.NewFlagSet("lys-login-daemon worker "+string(kind), flag.ContinueOnError)
	wo := workerFlags(fs)
	user := fs.String("user", program.Greeter, "the greeter's account")
	var env multiFlag
	fs.Var(&env, "env", "KEY=value for the greeter's compositor (repeatable)")
	fs.StringVar(&wo.RuntimeDir, "runtime-dir", dmsocket.DefaultRuntimeDir, "directory for the lock a session holds while it runs")
	fs.BoolVar(&wo.Autologin, "autologin", false, "log the user in with the autologin PAM service, which asks nothing")
	fs.StringVar(&wo.FingerprintService, "fingerprint-service", "", "verify a fingerprint with fprintd alongside the password, and log a match in through this PAM service")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	if wo.Autologin && wo.FingerprintService != "" {
		fmt.Fprintln(os.Stderr, "lys-login-daemon worker: --autologin asks nothing, so it takes no --fingerprint-service")
		return 2
	}
	var err error
	switch kind {
	case dm.GreeterWorker:
		if fs.NArg() == 0 {
			fmt.Fprintln(os.Stderr, "lys-login-daemon worker greeter: no compositor command after --")
			return 2
		}
		err = dm.RunGreeter(*wo, *user, fs.Args(), env)
	case dm.SessionWorker:
		ch := os.NewFile(3, "dm")
		if ch == nil {
			fmt.Fprintln(os.Stderr, "lys-login-daemon worker session: no channel on fd 3")
			return 2
		}
		err = dm.RunSession(*wo, ch)
	default:
		fmt.Fprintf(os.Stderr, "lys-login-daemon worker: unknown kind %q\n", kind)
		return 2
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "lys-login-daemon worker %s: %v\n", kind, err)
		return 1
	}
	return 0
}

// multiFlag collects a repeated flag.
type multiFlag []string

func (m *multiFlag) String() string     { return fmt.Sprint(*m) }
func (m *multiFlag) Set(v string) error { *m = append(*m, v); return nil }
