package modes

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/pango"
	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/desktop/terminal"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// failed reloads state saying summary, what failed in the launcher's
// words; the message line has no room for a detail, so err goes to the
// log.
func failed(state launcher.ModeState, summary string, err error) launcher.Action {
	log.Printf("launcher: %s: %v", summary, err)
	message := pango.Escape(summary)
	state.Message = &message
	return launcher.ActionReload{State: state}
}

// RanFailed is the summary of what, a command, an app or a file, that
// err kept from running or opening: no terminal to run it in, or a
// failure.
func RanFailed(what string, err error) string {
	if _, ok := errors.AsType[*terminal.NotFoundError](err); ok {
		return shelllocale.T("launcher-no-terminal", i18n.Str("what", what))
	}
	return shelllocale.T("launcher-failed", i18n.Str("what", what))
}

// IsIgnored reports whether an entry is one the user keeps out of
// history (rofi -ignored-prefixes). It matches the command - the
// executable for run, the desktop id for drun - because that is what
// history stores; an empty prefix matches nothing.
func IsIgnored(entry string, prefixes []string) bool {
	for _, p := range prefixes {
		if p != "" && strings.HasPrefix(entry, p) {
			return true
		}
	}
	return false
}

// RunConfig is the run mode's knobs (rofi's -run-* family).
type RunConfig struct {
	// Spawner starts what the mode runs.
	Spawner *spawn.Spawner
	// RunCommand is the plain accept template ({cmd}).
	RunCommand string
	// ShellCommand is the alt accept template ({terminal}, {cmd}).
	ShellCommand string
	// ListCommand adds its stdout lines as entries.
	ListCommand string
	// Path is the search path the executables are listed from ($PATH).
	Path string
	// Terminal finds the terminal emulator (launcher.FindTerminal).
	Terminal launcher.TerminalFinder
	// MaxHistory caps the recorded history.
	MaxHistory uint32
	// IgnoredPrefixes keeps matching commands out of history.
	IgnoredPrefixes []string
}

// DefaultRunConfig is the run mode without any flag or config, starting
// what it runs through sp, in the terminal term finds when asked.
func DefaultRunConfig(sp *spawn.Spawner, term launcher.TerminalFinder) RunConfig {
	return RunConfig{Spawner: sp, Terminal: term, RunCommand: "{cmd}", ShellCommand: "{terminal} -e {cmd}", MaxHistory: 25}
}

// Run executes commands found on $PATH.
type Run struct {
	cfg      RunConfig
	history  *launcher.History
	commands []string
}

// NewRun builds the mode; a nil history disables recency and recording.
func NewRun(cfg RunConfig, history *launcher.History) *Run {
	return &Run{cfg: cfg, history: history}
}

// Name is "run".
func (*Run) Name() string { return config.LauncherModeRun }

func runVars(command string) map[string]string { return map[string]string{"cmd": command} }

// commandLine is command as the run command line, or, for the
// alternate activation, as the shell command run in the terminal.
func (r *Run) commandLine(command string, kind launcher.ActivateKind) (string, error) {
	if _, alt := kind.(launcher.ActivateAlt); !alt {
		return launcher.Render(r.cfg.RunCommand, launcher.Values(runVars(command))), nil
	}
	rendered, err := launcher.RenderInTerminal(r.cfg.ShellCommand, r.cfg.Terminal, runVars(command))
	if err != nil {
		return "", fmt.Errorf("run %q in a terminal: %w", command, err)
	}
	return rendered, nil
}

func (r *Run) execute(command, rendered string) {
	launcher.RunShell(r.cfg.Spawner, rendered)
	if IsIgnored(command, r.cfg.IgnoredPrefixes) || r.history == nil {
		return
	}
	if err := r.history.Record(config.LauncherModeRun, command, r.cfg.MaxHistory); err != nil {
		log.Printf("launcher: run history record failed: %v", err)
	}
}

// Load lists the $PATH executables (plus the list command's lines),
// recently used first, then alphabetically.
func (r *Run) Load(ctx context.Context) launcher.ModeState {
	names := scanPath(ctx, r.cfg.Path)
	if ctx.Err() != nil {
		return launcher.ModeState{Prompt: config.LauncherModeRun}
	}
	if strings.TrimSpace(r.cfg.ListCommand) != "" {
		for _, n := range listCommandEntries(ctx, r.cfg.ListCommand) {
			names[n] = true
		}
	}
	r.commands = orderByRecent(names, recentIn(r.history, config.LauncherModeRun))
	items := make([]launcher.Item, len(r.commands))
	for i, c := range r.commands {
		items[i] = launcher.NewItem(c)
	}
	return launcher.ModeState{Items: items, Prompt: config.LauncherModeRun}
}

// Activate runs the row's command or the typed one; Alt runs it in a
// terminal, and with no terminal to run it in stays open and says so.
func (r *Run) Activate(ctx context.Context, target launcher.Target, kind launcher.ActivateKind, _ string) launcher.Action {
	var command string
	if row, ok := target.Row(); ok {
		if int(row) >= len(r.commands) {
			return launcher.ActionNothing{}
		}
		command = r.commands[row]
	} else if custom, ok := kind.(launcher.ActivateCustom); ok {
		command = custom.Text
	} else {
		return launcher.ActionNothing{}
	}
	if strings.TrimSpace(command) == "" {
		return launcher.ActionNothing{}
	}
	rendered, err := r.commandLine(command, kind)
	if err != nil {
		return failed(r.Load(ctx), RanFailed(command, err), err)
	}
	r.execute(command, rendered)
	return launcher.ActionClose{}
}

// Delete forgets the row's history entry and reloads.
func (r *Run) Delete(ctx context.Context, index uint32) launcher.Action {
	if r.history == nil || int(index) >= len(r.commands) {
		return launcher.ActionNothing{}
	}
	if err := r.history.Remove(config.LauncherModeRun, r.commands[index]); err != nil {
		log.Printf("launcher: run history delete failed: %v", err)
	}
	return launcher.ActionReload{State: r.Load(ctx)}
}

// RowActions run the row's command, in a terminal or not, and forget
// it from the history when there is one.
func (r *Run) RowActions(index uint32) []launcher.RowAction {
	if int(index) >= len(r.commands) {
		return nil
	}
	return withForget(r.history,
		launcher.RowAction{Label: shelllocale.T("launcher-action-run"), Verb: launcher.ActivateDefault{}},
		launcher.RowAction{Label: shelllocale.T("launcher-action-run-in-terminal"), Verb: launcher.ActivateAlt{}})
}

// withForget are actions, then Forget, which removes the row from
// history, when the mode records one.
func withForget(history *launcher.History, actions ...launcher.RowAction) []launcher.RowAction {
	if history == nil {
		return actions
	}
	return append(actions, launcher.RowAction{Label: shelllocale.T("launcher-action-forget"), Verb: launcher.DeleteRow{}})
}

// recentIn is what mode launched, the last first; nothing without a history
// or, logged, from one that cannot be read.
func recentIn(history *launcher.History, mode string) []string {
	if history == nil {
		return nil
	}
	recent, err := history.Recent(mode)
	if err != nil {
		log.Printf("launcher: %s history read failed: %v", mode, err)
	}
	return recent
}

// orderByRecent is recently used first (rofi's run order), then the
// alphabetical rest.
func orderByRecent(names map[string]bool, recent []string) []string {
	var ordered []string
	for _, e := range recent {
		if names[e] {
			ordered = append(ordered, e)
		}
	}
	var rest []string
	for n := range names {
		if !slices.Contains(recent, n) {
			rest = append(rest, n)
		}
	}
	slices.Sort(rest)
	return append(ordered, rest...)
}

// scanPath collects the executable file names on the search path path.
func scanPath(ctx context.Context, path string) map[string]bool {
	names := map[string]bool{}
	for _, dir := range filepath.SplitList(path) {
		collectExecutables(ctx, dir, names)
	}
	return names
}

// collectExecutables adds dir's executable files. Symlinks are
// followed: on NixOS nearly every PATH entry is one.
func collectExecutables(ctx context.Context, dir string, names map[string]bool) {
	if ctx.Err() != nil {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if ctx.Err() != nil {
			return
		}
		st, err := os.Stat(filepath.Join(dir, e.Name()))
		if err != nil || !st.Mode().IsRegular() || st.Mode()&0o111 == 0 {
			continue
		}
		names[e.Name()] = true
	}
}

// listCommandEntries runs -run-list-command and returns its non-empty
// stdout lines.
func listCommandEntries(ctx context.Context, command string) []string {
	out, err := exec.CommandContext(ctx, "sh", "-c", command).Output() //nolint:gosec // the user's list command
	if err != nil && len(out) == 0 {
		if exitErr := (*exec.ExitError)(nil); !errors.As(err, &exitErr) {
			log.Printf("launcher: run-list-command %q failed: %v", command, err)
		}
		return nil
	}
	var lines []string
	sc := bufio.NewScanner(strings.NewReader(strings.ToValidUTF8(string(out), "�")))
	for sc.Scan() {
		if line := strings.TrimSuffix(sc.Text(), "\r"); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}
