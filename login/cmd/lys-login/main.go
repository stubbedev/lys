// Command lys-login is the login screen: one screen in two modes.
//
//	lys-login greet [--config PATH] [--runtime PATH] [--sessions DIR]... [--no-sessions]
//	                [--xsessions DIR]... [--no-xsessions] [--state PATH]
//	                [--env KEY=VAL]... [--system-account NAME]...
//	                [--hand-over] [-- <session argv...>]
//	lys-login kiosk [--compositor PATH] [-- <greet args...>]
//	lys-login lock [--standby]
//	lys-login apply-config [--config PATH] [--runtime PATH] <STAGED.yaml>
//	lys-login migrate-greeter [--config PATH] [--runtime PATH]
//	lys-login record-cursor
//	lys-login check-pam SERVICE
//	lys-login switch-user
//
// greet is the greetd greeter: the credential prompt over a session
// picker and the login users, run as the single client of a kiosk
// compositor; on success greetd starts the chosen session and replaces
// this process. kiosk is greetd's greeter command: it writes the lys-wm
// kiosk config the display manager's greeter runs in, with greet and
// its arguments as the one program, under $XDG_RUNTIME_DIR, and becomes
// lys-wm with it. lock locks the session with ext-session-lock-v1 and
// exits once it unlocks; the shell starts it for its lock triggers.
// The display manager in place of greetd is lys-login-daemon, which starts
// greet in a kiosk of its own.
// apply-config changes the login screen: run by the user logged in
// through the daemon it hands the change to it, run as root it
// writes it itself. migrate-greeter, run as root before greetd starts,
// moves the changes lys-login kept beside the greeter's system config to
// its runtime file. record-cursor hands the cursor of the session it
// runs in (XCURSOR_THEME, XCURSOR_SIZE) to the daemon, which keeps it
// for the next greeter. switch-user, run in a session started through it,
// locks the sessions and shows a greeter on a free VT for another user,
// whose own session, if it runs, the greeter switches to without a
// password. check-pam tells whether the lock can unlock the user running it
// through a PAM service, without a password: the service exists and its
// account stack accepts the user; it authenticates nothing.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/gcpolicy"
	"github.com/stubbedev/lys/desktop/shell/lockclient"
	"github.com/stubbedev/lys/lib/uaccess"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/login/cursorrecord"
	"github.com/stubbedev/lys/login/dmsocket"
	"github.com/stubbedev/lys/login/greeterconfig"
	"github.com/stubbedev/lys/login/internal/accounts"
	"github.com/stubbedev/lys/login/internal/auth"
	"github.com/stubbedev/lys/login/internal/dm"
	"github.com/stubbedev/lys/login/internal/greeter"
	"github.com/stubbedev/lys/login/internal/greeteroptions"
	"github.com/stubbedev/lys/login/internal/greeterstate"
	"github.com/stubbedev/lys/login/internal/keyboard"
	"github.com/stubbedev/lys/login/internal/kiosk"
	"github.com/stubbedev/lys/login/internal/lock"
	"github.com/stubbedev/lys/login/program"
)

const usage = "usage: lys-login greet [options] [-- <session argv...>] | lys-login kiosk [--compositor PATH] [-- <greet args...>] | lys-login lock [--standby] | lys-login apply-config [--config PATH] [--runtime PATH] <STAGED.yaml> | lys-login migrate-greeter [--config PATH] [--runtime PATH] | lys-login record-cursor | lys-login check-pam SERVICE | lys-login switch-user"

// vaultUnlockMode is the mode the lock screen runs lys-login in to
// unlock the vault with the session.
const vaultUnlockMode = "vault-unlock"

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	args := os.Args[2:]
	switch os.Args[1] {
	case greeteroptions.GreetMode:
		os.Exit(greet(args))
	case "kiosk":
		os.Exit(kioskMode(args))
	case "lock":
		os.Exit(lockSession(args))
	case vaultUnlockMode:
		os.Exit(vaultUnlock(args))
	case "apply-config":
		os.Exit(applyConfig(args))
	case "migrate-greeter":
		os.Exit(migrateGreeter(args))
	case "record-cursor":
		os.Exit(recordCursor(args))
	case "check-pam":
		os.Exit(checkPAM(args))
	case "switch-user":
		os.Exit(switchUser(args))
	default:
		fmt.Fprintf(os.Stderr, "lys-login: unknown mode %q\n%s\n", os.Args[1], usage)
		os.Exit(2)
	}
}

func greet(args []string) int {
	gcpolicy.Apply(gcpolicy.Resident)
	opts, err := greeteroptions.Parse(greeteroptions.UserDefaults(xdg.OS), args)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	if err := greeteroptions.ApplyCacheDir(opts.StatePath); err != nil {
		fmt.Fprintln(os.Stderr, "lys-login greet:", err)
		return 1
	}
	cfg, err := config.LoadGreeter(opts.ConfigPath, opts.RuntimePath, config.StderrDiagnostics)
	if err != nil {
		log.Printf("greeter: config load failed; using defaults: %v", err)
	}

	sessions, err := opts.Sessions()
	if err != nil {
		fmt.Fprintln(os.Stderr, "lys-login greet:", err)
		return 2
	}

	err = greeter.Run(greeter.Init{
		Config:      cfg,
		Sessions:    sessions,
		Users:       accounts.Load(opts.SystemAccounts),
		LastSession: greeterstate.LoadLast(opts.StatePath),
		LastUser:    greeterstate.LoadLast(greeterstate.LastUserPath(opts.StatePath)),
		Layouts:     greeter.LoadLayouts(opts.StatePath),
		A11y:        loadAccessibility(opts.StatePath),
		StatePath:   opts.StatePath,
		SessionEnv:  opts.Env,
		OnPresented: dm.TakeScreenFromSplash(os.Getenv(dm.RuntimeDirEnv)),
		HandOver:    opts.HandOver,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "lys-login greet:", err)
		return 1
	}
	return 0
}

func kioskMode(args []string) int {
	fs := flag.NewFlagSet("lys-login kiosk", flag.ContinueOnError)
	compositor := fs.String("compositor", wmipc.Program, "the greeter's compositor, started with the kiosk config")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	greet, err := greeteroptions.Parse(greeteroptions.UserDefaults(xdg.OS), fs.Args())
	if err != nil {
		fmt.Fprintln(os.Stderr, "lys-login kiosk: the greeter's arguments:", err)
		return 2
	}
	if _, err := greet.Sessions(); err != nil {
		fmt.Fprintln(os.Stderr, "lys-login kiosk: the greeter would offer nothing to log into:", err)
		return 2
	}
	exe, err := program.Self(program.Login)
	if err != nil {
		fmt.Fprintln(os.Stderr, "lys-login kiosk:", err)
		return 1
	}
	if err := greeteroptions.ApplyCacheDir(greet.StatePath); err != nil {
		fmt.Fprintln(os.Stderr, "lys-login kiosk:", err)
		return 1
	}
	if err := kiosk.AwaitDevices(xdg.OS, uaccess.SystemRoots); err != nil {
		fmt.Fprintln(os.Stderr, "lys-login kiosk:", err)
		return 1
	}
	sources := kiosk.Sources{ConfigPath: greet.ConfigPath, RuntimePath: greet.RuntimePath, StatePath: greet.StatePath, CursorDir: cursorrecord.Dir, Keyboard: keyboard.System}
	err = kiosk.Exec(xdg.OS, *compositor, sources.Config(sources.Settings(), accounts.Read(), greet.Argv(exe)))
	fmt.Fprintln(os.Stderr, "lys-login kiosk:", err)
	return 1
}

func lockSession(args []string) int {
	var standby io.Reader
	switch {
	case len(args) == 1 && args[0] == lockclient.StandbyFlag:
		standby = os.Stdin
	case len(args) != 0:
		fmt.Fprintf(os.Stderr, "lys-login lock: unexpected argument %q\n", args[0])
		return 2
	}
	// The shell that reads stdout may restart while the session is locked. A
	// caught SIGPIPE makes the write fail, where the default ends the process
	// and leaves the session locked with nobody to unlock it.
	signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)
	gcpolicy.Apply(gcpolicy.Resident)
	svc, err := config.Open(os.Getenv)
	if err != nil {
		log.Printf("lock: config: %v", err)
	}
	cfg := config.Defaults()
	if svc != nil {
		defer svc.Close()
		cfg = svc.Config()
	}
	var vaultHelper []string
	if exe, err := program.Self(program.Login); err != nil {
		log.Printf("lock: vault: %v; not unlocking it with the session", err)
	} else {
		vaultHelper = []string{exe, vaultUnlockMode}
	}
	switch err := lock.Run(cfg, os.Stdout, standby, vaultHelper); {
	case err == nil, errors.Is(err, lock.ErrStandbyEnded):
		return 0
	case errors.Is(err, lock.ErrHeld):
		log.Print(err)
		return lockclient.ExitHeld
	case errors.Is(err, lock.ErrRefused):
		log.Print(err)
		return lockclient.ExitRefused
	default:
		fmt.Fprintln(os.Stderr, "lys-login lock:", err)
		return 1
	}
}

func vaultUnlock(args []string) int {
	if len(args) != 0 {
		fmt.Fprintf(os.Stderr, "lys-login vault-unlock: unexpected argument %q\n", args[0])
		return 2
	}
	if err := lock.UnlockVault(os.Stdin); err != nil {
		log.Printf("lock: vault: %v", err)
		return 1
	}
	return 0
}

// applyConfig is `lys-login apply-config [--config PATH] [--runtime PATH]
// <STAGED.yaml>`: it stages the login keys of STAGED, and the background
// image an image background names, with the caller's rights, and puts
// them in the greeter's runtime file. Root writes them itself, into the
// runtime file at --runtime, after moving the one lys-login kept beside
// the system config at --config before; anyone else hands them to the
// display manager, which takes them from the user whose session it runs.
func applyConfig(args []string) int {
	fs := flag.NewFlagSet("lys-login apply-config", flag.ContinueOnError)
	configPath := fs.String("config", config.GreeterConfigPath, "as root, the greeter's system config, beside which lys-login kept its changes before")
	runtimePath := fs.String("runtime", config.GreeterRuntimePath, "as root, the greeter's runtime file the change goes to")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: lys-login apply-config [--config PATH] [--runtime PATH] <STAGED.yaml>")
		return 2
	}
	asRoot := os.Geteuid() == 0
	if !asRoot {
		var rootsFlag string
		fs.Visit(func(f *flag.Flag) { rootsFlag = f.Name })
		if rootsFlag != "" {
			fmt.Fprintf(os.Stderr, "lys-login apply-config: --%s is root's: a user's change goes to the display manager, which writes the config it shows\n", rootsFlag)
			return 2
		}
	}
	c, err := greeterconfig.Stage(fs.Arg(0))
	if err != nil {
		fmt.Fprintln(os.Stderr, "lys-login apply-config:", err)
		return 1
	}
	var dest string
	if asRoot {
		dest, err = writeConfig(c, *configPath, *runtimePath)
	} else {
		dest, err = dmsocket.Apply.Send(context.Background(), dmsocket.DefaultRuntimeDir, c)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "lys-login apply-config:", err)
		return 1
	}
	fmt.Println("wrote", dest)
	return 0
}

func writeConfig(c greeterconfig.Change, configPath, runtimePath string) (string, error) {
	checked, err := c.Check()
	if err != nil {
		return "", err
	}
	if _, err := migrateGreeterRuntime(configPath, runtimePath, "lys-login apply-config"); err != nil {
		return "", err
	}
	return greeterconfig.Write(checked, runtimePath)
}

// migrateGreeterRuntime moves the login screen's changes lys-login kept beside
// the greeter's system config, with the background image it wrote there, to
// runtimePath, saying so as who when there were some, and reports whether it
// moved any. apply-config runs it before it writes; migrate-greeter runs it as
// root before the greeter starts, under greetd, which starts no daemon to do it.
func migrateGreeterRuntime(configPath, runtimePath, who string) (bool, error) {
	moved, err := greeterconfig.Migrate(configPath, runtimePath)
	if err != nil {
		return false, err
	}
	if moved {
		fmt.Fprintf(os.Stderr, "%s: moved the login screen's changes from beside %s to %s\n", who, configPath, runtimePath)
	}
	return moved, nil
}

// migrateGreeter is `lys-login migrate-greeter [--config PATH] [--runtime
// PATH]`: run as root, it moves the login screen's changes lys-login kept
// beside the greeter's system config to the greeter's runtime file, with the
// background image it wrote there. A second run, or a system that kept none
// there, moves nothing and succeeds: the root oneshot a greetd system starts
// before greetd runs it at every boot, which no unprivileged greeter can do
// for itself.
func migrateGreeter(args []string) int {
	fs := flag.NewFlagSet("lys-login migrate-greeter", flag.ContinueOnError)
	configPath := fs.String("config", config.GreeterConfigPath, "the greeter's system config, beside which lys-login kept its changes before")
	runtimePath := fs.String("runtime", config.GreeterRuntimePath, "the greeter's runtime file the changes go to")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "usage: lys-login migrate-greeter [--config PATH] [--runtime PATH]")
		return 2
	}
	if os.Geteuid() != 0 {
		fmt.Fprintln(os.Stderr, "lys-login migrate-greeter: only root moves the login screen's changes out of the system config's directory; a user's change goes to the display manager")
		return 2
	}
	if _, err := migrateGreeterRuntime(*configPath, *runtimePath, "lys-login migrate-greeter"); err != nil {
		fmt.Fprintln(os.Stderr, "lys-login migrate-greeter:", err)
		return 1
	}
	return 0
}

// recordCursor is `lys-login record-cursor`: run in a session the
// display manager started, it hands the session's cursor to it, which
// records it for the greeter. A session that names no cursor records
// nothing.
func recordCursor(args []string) int {
	if len(args) != 0 {
		fmt.Fprintf(os.Stderr, "lys-login record-cursor: unexpected argument %q\n", args[0])
		return 2
	}
	c, ok, err := cursorrecord.FromEnv(xdg.OS)
	if err != nil {
		fmt.Fprintln(os.Stderr, "lys-login record-cursor:", err)
		return 1
	}
	if !ok {
		return 0
	}
	dest, err := dmsocket.Cursor.Send(context.Background(), dmsocket.DefaultRuntimeDir, c)
	if err != nil {
		fmt.Fprintln(os.Stderr, "lys-login record-cursor:", err)
		return 1
	}
	fmt.Println("wrote", dest)
	return 0
}

func checkPAM(args []string) int {
	if len(args) != 1 {
		fmt.Fprintf(os.Stderr, "lys-login check-pam: want one PAM service, got %d arguments\n", len(args))
		return 2
	}
	if err := auth.CheckService(args[0], auth.CurrentUsername()); err != nil {
		fmt.Fprintln(os.Stderr, "lys-login check-pam:", err)
		return 1
	}
	return 0
}

func switchUser(args []string) int {
	if len(args) != 0 {
		fmt.Fprintf(os.Stderr, "lys-login switch-user: unexpected argument %q\n", args[0])
		return 2
	}
	if _, err := dmsocket.Switch.Send(context.Background(), dmsocket.DefaultRuntimeDir, dmsocket.SwitchRequest{}); err != nil {
		fmt.Fprintln(os.Stderr, "lys-login switch-user:", err)
		return 1
	}
	return 0
}

func loadAccessibility(statePath string) greeterstate.Accessibility {
	a, err := greeterstate.LoadAccessibility(statePath)
	if err != nil {
		log.Printf("greeter: starting with every accessibility option off: %v", err)
	}
	return a
}
