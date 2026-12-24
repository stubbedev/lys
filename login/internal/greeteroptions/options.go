// Package greeteroptions is the command line of `lys-login greet`, which the
// display manager and `lys-login kiosk` read to start the greeter and the
// greeter parses. It links no part of the screen.
package greeteroptions

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/login/internal/sessions"
	"github.com/stubbedev/lys/login/program"
)

// The directories of session files under a data directory.
const (
	waylandSessionsDir = "wayland-sessions"
	xSessionsDir       = "xsessions"
)

// GreetMode is the mode of lys-login that is the greeter.
const GreetMode = "greet"

const (
	lastSessionFile = "last-session"
)

// SystemStatePath is the state file of the greeter the display manager
// runs: under the directory every package gives the greeter's account.
const SystemStatePath = "/var/lib/" + program.Greeter + "/" + lastSessionFile

// Defaults are what a command line leaves unsaid: the session
// directories and the state file.
type Defaults struct {
	dataDirs  []string
	statePath string
	stateErr  error
}

// UserDefaults are the defaults of a greeter its own account runs, as
// under greetd: the session directories of env's system data
// directories, and the state file under env's state directory. The data
// home is left out: the greeter's account installs no sessions. Where
// env names no absolute state directory, a command line without --state
// is refused.
func UserDefaults(env xdg.Env) Defaults {
	d := Defaults{dataDirs: env.DataDirs()}
	dir, ok := env.StateDir(program.Greeter)
	if !ok {
		d.stateErr = UsageError{"--state is not given, and neither XDG_STATE_HOME nor HOME holds an absolute path to keep the last session under"}
		return d
	}
	d.statePath = filepath.Join(dir, lastSessionFile)
	return d
}

// SystemDefaults are the defaults the display manager resolves for the
// greeter it starts: the session directories of env's system data
// directories and SystemStatePath. The display manager's own home and
// state directory are root's, where the greeter's account cannot write,
// so they take no part.
func SystemDefaults(env xdg.Env) Defaults {
	return Defaults{dataDirs: env.DataDirs(), statePath: SystemStatePath}
}

func (d Defaults) sessionDirs(name string) []string {
	dirs := make([]string, len(d.dataDirs))
	for i, dir := range d.dataDirs {
		dirs[i] = filepath.Join(dir, name)
	}
	return dirs
}

// Options are the parsed command line (config.rs Options).
type Options struct {
	// ConfigPath is the lys-shell config the greeter themes from.
	ConfigPath string
	// RuntimePath is the runtime overrides on it the login screen's
	// changes go to.
	RuntimePath string
	// SessionDirs and XSessionDirs are scanned for session files; none
	// offers no session of that kind.
	SessionDirs, XSessionDirs []string
	// StatePath remembers the last session id; the last username sits
	// in a last-user file beside it.
	StatePath string
	// Command is the explicit fallback session from `-- <argv>`.
	Command []string
	// Env holds extra KEY=value entries for the session.
	Env []string
	// SystemAccounts are left out of the user list.
	SystemAccounts []string
	HandOver       bool
}

// ApplyCacheDir keeps the greeter's caches beside its state, the one
// place its user can write on every setup: greetd's greeter account often
// has an unwritable home such as /var/empty, and the system font scan
// fails without a cache directory.
func ApplyCacheDir(statePath string) error {
	dir := filepath.Join(filepath.Dir(statePath), "cache")
	if err := os.Setenv("XDG_CACHE_HOME", dir); err != nil {
		return fmt.Errorf("greeter: cache dir %q: %w", dir, err)
	}
	return nil
}

// UsageError is a malformed command line; the greeter exits 2 with it.
type UsageError struct{ detail string }

func (e UsageError) Error() string {
	return e.detail + "\nusage: lys-login greet [--config PATH] [--runtime PATH] [--sessions DIR]... [--no-sessions] [--xsessions DIR]... [--no-xsessions] " +
		"[--state PATH] [--env KEY=VAL]... [--system-account NAME]... [--hand-over] [-- <session argv...>]"
}

// The command line's flags.
const (
	configFlag        = "--config"
	runtimeFlag       = "--runtime"
	sessionsFlag      = "--sessions"
	noSessionsFlag    = "--no-sessions"
	xSessionsFlag     = "--xsessions"
	noXSessionsFlag   = "--no-xsessions"
	stateFlag         = "--state"
	envFlag           = "--env"
	systemAccountFlag = "--system-account"
	handOverFlag      = "--hand-over"
	commandFlag       = "--"
)

type sessionDirFlags struct {
	dirs []string
	none bool
}

func (f sessionDirFlags) resolved(dirFlag, noneFlag string, defaults []string) ([]string, error) {
	switch {
	case f.none && len(f.dirs) > 0:
		return nil, UsageError{noneFlag + " contradicts " + dirFlag + " " + f.dirs[0]}
	case f.none:
		return nil, nil
	case len(f.dirs) > 0:
		return f.dirs, nil
	}
	return defaults, nil
}

// Parse parses the arguments after the program name, taking
// what they leave unsaid from d. Everything after "--" is the fallback
// session argv; the repeatable --sessions and --xsessions replace their
// defaults once given, and --no-sessions and --no-xsessions replace
// them with nothing. Every path is absolute: the greeter does not run
// where its command line was written.
func Parse(d Defaults, args []string) (Options, error) {
	o := Options{ConfigPath: config.GreeterConfigPath, RuntimePath: config.GreeterRuntimePath}
	var wayland, x11 sessionDirFlags
	value := func(i *int, flag, need string) (string, error) {
		if *i+1 >= len(args) {
			return "", UsageError{flag + " requires " + need}
		}
		*i++
		return args[*i], nil
	}
	absolute := func(i *int, flag, need string) (string, error) {
		v, err := value(i, flag, need)
		if err == nil && !filepath.IsAbs(v) {
			err = UsageError{fmt.Sprintf("%s requires an absolute path, not %q", flag, v)}
		}
		return v, err
	}
	for i := 0; i < len(args); i++ {
		var err error
		var v string
		switch args[i] {
		case commandFlag:
			o.Command = append(o.Command, args[i+1:]...)
			i = len(args)
		case configFlag:
			v, err = absolute(&i, configFlag, "a path")
			o.ConfigPath = v
		case runtimeFlag:
			v, err = absolute(&i, runtimeFlag, "a path")
			o.RuntimePath = v
		case sessionsFlag:
			v, err = absolute(&i, sessionsFlag, "a DIR")
			wayland.dirs = append(wayland.dirs, v)
		case noSessionsFlag:
			wayland.none = true
		case xSessionsFlag:
			v, err = absolute(&i, xSessionsFlag, "a DIR")
			x11.dirs = append(x11.dirs, v)
		case noXSessionsFlag:
			x11.none = true
		case stateFlag:
			v, err = absolute(&i, stateFlag, "a path")
			o.StatePath = v
		case handOverFlag:
			o.HandOver = true
		case envFlag:
			v, err = value(&i, envFlag, "KEY=VAL")
			if err == nil && !strings.Contains(v, "=") {
				err = UsageError{envFlag + " value must be KEY=VAL"}
			}
			o.Env = append(o.Env, v)
		case systemAccountFlag:
			v, err = value(&i, systemAccountFlag, "a login NAME")
			if err == nil && v == "" {
				err = UsageError{systemAccountFlag + " requires a login NAME, not an empty one"}
			}
			o.SystemAccounts = append(o.SystemAccounts, v)
		default:
			err = UsageError{"unexpected argument: " + args[i]}
		}
		if err != nil {
			return Options{}, err
		}
	}
	var err error
	if o.SessionDirs, err = wayland.resolved(sessionsFlag, noSessionsFlag, d.sessionDirs(waylandSessionsDir)); err != nil {
		return Options{}, err
	}
	if o.XSessionDirs, err = x11.resolved(xSessionsFlag, noXSessionsFlag, d.sessionDirs(xSessionsDir)); err != nil {
		return Options{}, err
	}
	if o.StatePath == "" {
		if d.stateErr != nil {
			return Options{}, d.stateErr
		}
		o.StatePath = d.statePath
	}
	return o, nil
}

// Argv starts program, a lys-login, as the greeter with o.
func (o Options) Argv(program string) []string {
	return append([]string{program, GreetMode}, o.Args()...)
}

// Args is the command line that parses back to o under any Defaults:
// it says everything, so a greeter started with it resolves nothing
// from its own environment.
func (o Options) Args() []string {
	args := make([]string, 0, 9+2*(len(o.SessionDirs)+len(o.XSessionDirs)+len(o.Env)+len(o.SystemAccounts))+len(o.Command))
	args = append(args, configFlag, o.ConfigPath, runtimeFlag, o.RuntimePath, stateFlag, o.StatePath)
	args = appendSessionDirs(args, sessionsFlag, noSessionsFlag, o.SessionDirs)
	args = appendSessionDirs(args, xSessionsFlag, noXSessionsFlag, o.XSessionDirs)
	for _, kv := range o.Env {
		args = append(args, envFlag, kv)
	}
	for _, name := range o.SystemAccounts {
		args = append(args, systemAccountFlag, name)
	}
	if o.HandOver {
		args = append(args, handOverFlag)
	}
	if len(o.Command) > 0 {
		args = append(append(args, commandFlag), o.Command...)
	}
	return args
}

func appendSessionDirs(args []string, dirFlag, noneFlag string, dirs []string) []string {
	if len(dirs) == 0 {
		return append(args, noneFlag)
	}
	for _, dir := range dirs {
		args = append(args, dirFlag, dir)
	}
	return args
}

var ErrNoSessions = errors.New("no sessions to log into")

// Sessions are the sessions o offers, the one after "--" last.
func (o Options) Sessions() ([]sessions.Session, error) {
	offered := sessions.Discover(o.SessionDirs, sessions.Wayland)
	offered = append(offered, sessions.Discover(o.XSessionDirs, sessions.X11)...)
	sessions.Sort(offered)
	if len(o.Command) > 0 {
		offered = append(offered, sessions.Session{ID: "custom", Kind: sessions.Wayland, Exec: o.Command})
	}
	if len(offered) == 0 {
		return nil, fmt.Errorf("%w: no session files in the Wayland session dirs %q (--sessions) or the X11 session dirs %q (--xsessions), and no `-- <argv>` fallback session",
			ErrNoSessions, o.SessionDirs, o.XSessionDirs)
	}
	return offered, nil
}
