package search

import (
	"context"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/opener"
	"github.com/stubbedev/lys/desktop/spawn"

	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/modes"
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
	}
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
