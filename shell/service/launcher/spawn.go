package launcher

import (
	"log"
	"os"
	"os/exec"
	"strings"

	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/opener"
	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/desktop/terminal"
)

// RunShell spawns `sh -c command`, detached.
// Failures are logged, not returned: the surface has already closed by
// the time a child could fail. A blank command runs nothing.
func RunShell(command string) {
	if strings.TrimSpace(command) == "" {
		return
	}
	if err := spawn.Detached(exec.Command("sh", "-c", command), strings.Fields(command)[0]); err != nil { //nolint:gosec // the user's own launcher command
		log.Printf("launcher: spawn %q failed: %v", command, err)
	}
}

// RunArgv spawns an argv directly, no shell, detached.
func RunArgv(argv []string) {
	if len(argv) == 0 {
		return
	}
	if err := spawn.Detached(exec.Command(argv[0], argv[1:]...), argv[0]); err != nil { //nolint:gosec // an argv the user configured
		log.Printf("launcher: spawn %q failed: %v", argv, err)
	}
}

// InTerminal is argv run inside the terminal terminal.Detect resolves
// from configured, as `<terminal> -e <argv>`.
func InTerminal(configured string, argv ...string) ([]string, error) {
	term, err := terminal.Detect(configured, os.Getenv)
	if err != nil {
		return nil, err
	}
	return append([]string{term, "-e"}, argv...), nil
}

// RenderInTerminal renders template with values, and with {terminal} as
// terminal.Detect resolves it from configured. The terminal is resolved
// only when the template names it: a template that names a terminal of
// its own needs none found.
func RenderInTerminal(template, configured string, values map[string]string) (string, error) {
	var missing error
	rendered := Render(template, func(key string) (string, bool) {
		if key != "terminal" {
			return Values(values)(key)
		}
		term, err := terminal.Detect(configured, os.Getenv)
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

// Open opens target, an absolute path or a URI, with the default app r
// resolves for its mimetype, handing the app token to raise its window ("" hands
// none). A Terminal=true app runs inside the terminal terminal.Detect
// resolves from configured, which is asked only for such an app: with no terminal the
// error wraps its *terminal.NotFoundError.
func Open(r opener.Resolver, target, configured, token string) error {
	return r.Open(target, AppContext(configured, token))
}

// AppContext is what the shell starts a desktop entry with: token raises
// its window ("" hands none), and a Terminal=true entry runs inside
// the terminal terminal.Detect resolves from configured, asked only for
// such an entry.
func AppContext(configured, token string) desktopentry.LaunchContext {
	return desktopentry.LaunchContext{
		ActivationToken: token,
		Terminal:        func() (string, error) { return terminal.Detect(configured, os.Getenv) },
	}
}
