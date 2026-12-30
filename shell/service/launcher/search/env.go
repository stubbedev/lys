package search

import (
	"context"
	"os"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/opener"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/lib/fileuri"
	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/modes"
	"github.com/stubbedev/lys/shell/service/undoing"
)

// Env is how providers reach out of the process: a seam, so a test's
// launches and opens land in a list instead of on the desktop.
type Env struct {
	// Spawn runs an argv detached; nothing waits for it.
	Spawn func(argv []string)
	// SpawnShell runs a shell line detached.
	SpawnShell func(line string)
	// Open hands an absolute path or a URI to the user's default app.
	Open func(target string) error
	// Terminal finds the terminal emulator (launcher.FindTerminal).
	Terminal launcher.TerminalFinder
	// Spawner starts the desktop entries the apps provider launches.
	Spawner *spawn.Spawner
	// RunPower runs a built-in session action in process; nil has none
	// to run.
	RunPower func(context.Context, config.PowerBuiltin) error
	// ShowItem shows a file selected in its folder in the file manager
	// (launcher.ShowItem); nil offers no Reveal in Files.
	ShowItem func(ctx context.Context, path string) error
	// Undo says what was done, and offers to undo it.
	Undo undoing.Offer
	// FileApps lists the apps that open a file, its default first; nil
	// offers no Open With.
	FileApps func(path string) ([]FileApp, error)
	// URLAppsBesides lists the apps that open a link, its default first,
	// but the one whose windows carry the app id besides; nil offers no
	// Open in Another Browser.
	URLAppsBesides func(link, besides string) ([]FileApp, error)
}

// FileApp is an app a file opens with: its name and icon, and how the
// file opens in it.
type FileApp struct {
	Name, Icon string
	Open       func() error
}

// RealEnv spawns through sp, opens with the default app resolve gives,
// and runs the session's built-ins through runPower.
func RealEnv(sp *spawn.Spawner, resolve func() opener.Resolver, terminal launcher.TerminalFinder, runPower func(context.Context, config.PowerBuiltin) error) Env {
	return Env{
		RunPower:   runPower,
		Spawn:      func(argv []string) { launcher.RunArgv(sp, argv) },
		SpawnShell: func(line string) { launcher.RunShell(sp, line) },
		Open:       func(target string) error { return resolve().Open(target, launcher.AppContext(sp, terminal, "")) },
		Terminal:   terminal,
		Spawner:    sp,
		ShowItem:   launcher.ShowItem,
		FileApps: func(path string) ([]FileApp, error) {
			apps, err := resolve().FileApps(path)
			if err != nil {
				return nil, err
			}
			return appsOpening(apps, fileuri.FromPath(path), launcher.AppContext(sp, terminal, "")), nil
		},
		URLAppsBesides: func(link, besides string) ([]FileApp, error) {
			target, err := opener.ParseTarget(link)
			if err != nil {
				return nil, err
			}
			apps, err := resolve().TargetAppsBesides(target, besides)
			if err != nil {
				return nil, err
			}
			return appsOpening(apps, target.URI(), launcher.AppContext(sp, terminal, "")), nil
		},
	}
}

// appsOpening is apps as FileApps opening uri in the launch context ctx.
func appsOpening(apps []desktopentry.App, uri string, ctx desktopentry.LaunchContext) []FileApp {
	out := make([]FileApp, len(apps))
	for i, app := range apps {
		out[i] = FileApp{Name: app.DisplayName(), Icon: app.Icon(), Open: func() error { return app.Open(uri, ctx) }}
	}
	return out
}

func failed(what string, err error) Outcome {
	return Failed{Summary: modes.RanFailed(what, err), Err: err}
}

func (env Env) open(what, target string) Outcome {
	if err := env.Open(target); err != nil {
		return failed(what, err)
	}
	return Close{}
}

// openPathAction opens path with its default app, titled title; a path
// gone by then says so.
func (env Env) openPathAction(title, path string) Action {
	return Action{Title: title, Icon: symbolic.Open, Run: func(context.Context) Outcome {
		if gone := pathGone(path); gone != nil {
			return gone
		}
		return env.open(title, path)
	}}
}

// pathGone is a file or folder chosen after it left the disk, said
// rather than failed over; nil while it is still there.
func pathGone(path string) Outcome {
	if _, err := os.Stat(path); err != nil {
		return goneFailure(path, err)
	}
	return nil
}

// goneFailure says path left the disk, err the reason it is found gone.
func goneFailure(path string, err error) Failed {
	return Failed{Summary: shelllocale.T("launcher-path-gone", i18n.Str("path", path)), Err: err}
}

// reveal shows path selected in its folder in the file manager.
func (env Env) reveal(ctx context.Context, path string) Outcome {
	if gone := pathGone(path); gone != nil {
		return gone
	}
	if err := env.ShowItem(ctx, path); err != nil {
		return failed(shelllocale.T("launcher-action-reveal"), err)
	}
	return Close{}
}

// revealAction is Reveal in Files on path; none without a file manager
// to ask.
func (env Env) revealAction(path string) []Action {
	if env.ShowItem == nil {
		return nil
	}
	return []Action{{Title: shelllocale.T("launcher-action-reveal"), Icon: symbolic.FolderOpen, Run: func(ctx context.Context) Outcome {
		return env.reveal(ctx, path)
	}}}
}

// terminalAt opens the user's shell in the terminal in dir.
func (env Env) terminalAt(what, dir string) Outcome {
	return env.inTerminal(what, "sh", "-c", `cd "$1" && exec "${SHELL:-sh}"`, "sh", dir)
}

// inTerminal runs argv inside the terminal and closes the panel; with no
// terminal to run it in the panel stays and says why what failed.
func (env Env) inTerminal(what string, argv ...string) Outcome {
	in, err := launcher.InTerminal(env.Terminal, argv...)
	if err != nil {
		return failed(what, err)
	}
	env.Spawn(in)
	return Close{}
}
