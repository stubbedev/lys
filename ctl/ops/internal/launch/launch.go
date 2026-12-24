// Package launch starts applications for lysctl: the one named, or the one
// that opens a target, each in a scope of its own that outlives the
// command.
package launch

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"sync"

	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/ops/internal/named"
	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/opener"
	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/desktop/terminal"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/xdg"
)

// Target is the URI of a file or a link to open.
type Target string

// UnmarshalText reads a path, relative to the working directory or
// absolute, or a URI.
func (t *Target) UnmarshalText(text []byte) error {
	if len(text) == 0 {
		return locale.Fail("ctl-error-empty")
	}
	parsed, err := opener.ParseTargetIn(string(text), os.Getwd)
	if err != nil {
		return err
	}
	*t = Target(parsed.URI())
	return nil
}

// Apps is the installed applications.
type Apps struct {
	// Files knows the types of files.
	Files    *mime.Database
	resolver func() opener.Resolver
	spawner  *spawn.Spawner
}

// On is the applications of the user, read when the first is asked for.
// Starting one asks on the connection that session gives.
func On(session func(context.Context) (*dbus.Conn, error)) Apps {
	files := mime.Load(xdg.OS.DataSearchPath())
	return Apps{
		Files:    files,
		resolver: sync.OnceValue(func() opener.Resolver { return opener.Scan(xdg.OS, files) }),
		spawner:  spawn.On(session),
	}
}

// Resolver says which application opens what.
func (a Apps) Resolver() opener.Resolver { return a.resolver() }

// Find is the application with an id or, failing that, the one with a
// name, in whatever case.
func (a Apps) Find(name string) (desktopentry.App, error) {
	installed := a.resolver()
	for _, id := range desktopentry.FileIDsOf(name) {
		if app, ok := installed.App(id); ok {
			return app, nil
		}
	}
	return named.One(named.Kind{NoneCalled: "ctl-error-no-app-called", SeveralCalled: "ctl-error-several-apps-called"}, installed.All(), name, func(app desktopentry.App, name string) bool {
		return strings.EqualFold(app.DisplayName(), name)
	})
}

// Opener is the application that opens target.
func (a Apps) Opener(target Target) (desktopentry.App, error) {
	parsed, err := opener.ParseTarget(string(target))
	if err != nil {
		return desktopentry.App{}, err
	}
	app, _, err := a.resolver().Handler(parsed)
	return app, err
}

// OpenFolder shows the folder at path in the file manager.
func (a Apps) OpenFolder(path string) error {
	defer a.spawner.Settle()
	return a.resolver().Open(path, a.context())
}

// Launch starts app, on targets when there are any.
func (a Apps) Launch(app desktopentry.App, targets []Target) error {
	defer a.spawner.Settle()
	if len(targets) == 0 {
		return app.Launch(a.context())
	}
	uris := make([]string, len(targets))
	for i, target := range targets {
		uris[i] = string(target)
	}
	return app.OpenAll(uris, a.context())
}

// Action starts one of the actions of app.
func (a Apps) Action(app desktopentry.App, action string) error {
	defer a.spawner.Settle()
	return app.LaunchAction(action, a.context())
}

// Run starts a program with its arguments.
func (a Apps) Run(command []string) error {
	defer a.spawner.Settle()
	return a.spawner.Detached(exec.Command(command[0], command[1:]...), command[0]) //nolint:gosec // the command the user asked to run
}

func (a Apps) context() desktopentry.LaunchContext {
	return desktopentry.LaunchContext{
		ActivationToken: os.Getenv(xdg.ActivationTokenEnv),
		Spawner:         a.spawner,
		Terminal:        func() (string, error) { return terminal.Detect("", os.Getenv) },
	}
}
