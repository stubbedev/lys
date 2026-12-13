package launcher

import (
	"log"
	"os/exec"
	"strings"

	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/desktop/terminal"
)

// RunShell spawns `sh -c command` through sp, detached.
// Failures are logged, not returned: the surface has already closed by
// the time a child could fail. A blank command runs nothing.
func RunShell(sp *spawn.Spawner, command string) {
	if strings.TrimSpace(command) == "" {
		return
	}
	if err := sp.Detached(exec.Command("sh", "-c", command), strings.Fields(command)[0]); err != nil { //nolint:gosec // the user's own launcher command
		log.Printf("launcher: spawn %q failed: %v", command, err)
	}
}

// RunArgv spawns an argv through sp directly, no shell, detached.
func RunArgv(sp *spawn.Spawner, argv []string) {
	if len(argv) == 0 {
		return
	}
	if err := sp.Detached(exec.Command(argv[0], argv[1:]...), argv[0]); err != nil { //nolint:gosec // an argv the user configured
		log.Printf("launcher: spawn %q failed: %v", argv, err)
	}
}

// TerminalFinder resolves the terminal emulator to run in when one is
// needed; with none it fails with a *terminal.NotFoundError.
type TerminalFinder func() (string, error)

// FindTerminal resolves as terminal.Detect does from configured and
// the environment getenv reads.
func FindTerminal(configured string, getenv func(string) string) TerminalFinder {
	return func() (string, error) { return terminal.Detect(configured, getenv) }
}

// InTerminal is argv run inside the terminal find resolves, as
// `<terminal> -e <argv>`.
func InTerminal(find TerminalFinder, argv ...string) ([]string, error) {
	term, err := find()
	if err != nil {
		return nil, err
	}
	return append([]string{term, "-e"}, argv...), nil
}

// RenderInTerminal renders template with values, and with {terminal} as
// find resolves it. The terminal is resolved only when the template
// names it: a template that names a terminal of its own needs none
// found.
func RenderInTerminal(template string, find TerminalFinder, values map[string]string) (string, error) {
	var missing error
	rendered := Render(template, func(key string) (string, bool) {
		if key != "terminal" {
			return Values(values)(key)
		}
		term, err := find()
		if err != nil {
			missing = err
			return "", false
		}
		return term, true
	})
	if missing != nil {
		return "", missing
	}
	return rendered, nil
}

// AppContext is what the shell starts a desktop entry or a file's
// default app with: sp starts it, token raises its window ("" hands
// none), and a Terminal=true entry runs inside the terminal find
// resolves, asked only for such an entry: with no terminal the error
// wraps its *terminal.NotFoundError.
func AppContext(sp *spawn.Spawner, find TerminalFinder, token string) desktopentry.LaunchContext {
	return desktopentry.LaunchContext{ActivationToken: token, Terminal: find, Spawner: sp}
}
