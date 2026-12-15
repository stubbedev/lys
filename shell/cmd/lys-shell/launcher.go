package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shlex"
	"github.com/stubbedev/lys/lib/buildinfo"

	"github.com/stubbedev/lys/shell/internal/cli"
	"github.com/stubbedev/lys/shell/internal/launcheripc"
	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/rowid"
)

const launcherHelp = `lys-shell launcher — rofi-compatible application launcher / dmenu

USAGE:
    lys-shell launcher                    open the search panel: apps, windows,
                                          files, sums, commands and more
    lys-shell launcher -show <mode>       open a mode (search, drun, run, window, ssh, ...)
    lys-shell launcher -show selection    act on the primary selection: text, a link,
                                          an address, a path or files
    lys-shell launcher run <row>          run a search panel row, <source>/<row> or a
                                          lys-launcher://run/ link, without the panel
    lys-shell launcher -dmenu [...]       dmenu mode: rows from stdin, selection to stdout
    lys-shell launcher -e <message>       message dialog

Accepts the common rofi option surface (-p, -mesg, -multi-select, -matching,
-location, -drun-*, -window-*, -kb-*, ...). rasi theming options (-theme,
-theme-str) are accepted but ignored — style via lys-settings instead.
Exit codes match rofi: 0 accept, 1 cancel, 10-28 for kb-custom-N.

GEOMETRY (per invocation, overriding launcher in config.yaml):
    -width 60        percent of the monitor's width
    -width -30       width in characters
    -width 600px     width in pixels
    -lines N         visible result lines (alias of -l)
    -xoffset N       pixel offset from the anchored edge (needs -location 1-8)
    -yoffset N       pixel offset from the anchored edge (needs -location 1-8)

APPEARANCE (per invocation):
    -font 'Inter 12'   font, as a Pango description
    -style <name>      a named look from launcher.styles in config.yaml

EVENT HOOKS (a command, run detached; {input} {entry} {mode} {error} are
substituted, one placeholder per argument, and no shell is involved):
    -on-selection-changed <cmd>   the highlighted row changed
    -on-entry-accepted <cmd>      a row (or custom input) was accepted
    -on-mode-changed <cmd>        the active mode changed
    -on-menu-canceled <cmd>       the menu was dismissed
    -on-menu-error <cmd>          the menu could not be built

THUMBNAILS:
    A row asks for a thumbnail by prefixing its icon with thumbnail://, e.g.
    printf 'Name\\0icon\\x1fthumbnail:///path/to/file'
    filebrowser and recursivebrowser ask for one per file. lys makes it with
    its own decoders; rofi's -preview-cmd is refused.

MOUSE BINDINGS (-me-* buttons, -ml-* scroll; see -list-keybindings):
    -me-accept-entry MouseDPrimary     accept on a double click only
    -ml-row-down ScrollDown            wheel moves the selection

HISTORY:
    -clear-history   forget every launch the launcher ranks by

Local commands: -help, -version, -dump-config, -dump-theme, -list-keybindings,
-clear-history`

// launcherDumpTheme is the -dump-theme answer: there are no rasi
// themes.
const launcherDumpTheme = `# lys-shell does not use rasi themes; the launcher is styled by the
# lys-shell palette/CSS system. See ` + "`lys-settings`" + ` (Launcher page)
# and the styling config section.`

// runLauncher is `lys-shell launcher` (and the whole argv of a `rofi`
// symlink): rofi's flag surface against the shell's launcher socket.
// It returns the process exit code: rofi's 0 accept, 1 cancel, 10-28
// kb-custom-N; a usage error prints "Error: ..." and is 1.
func runLauncher(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		args = []string{"-show", "search"}
	}
	if args[0] == launcherRun {
		return runLauncherRow(args[1:], stdin, stdout, stderr)
	}
	inv, err := parseLauncherArgs(args, stderr)
	if err == nil && inv.local != localNone {
		err = runLauncherLocal(inv.local, stdout)
		if err == nil {
			return 0
		}
	}
	if err == nil {
		o := inv.options
		if o.Mode == nil && !o.Dmenu && o.ErrorMessage == nil && o.Modes == nil {
			err = errNothingToShow
		}
	}
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	return runLauncherSession(inv, stdin, stdout, stderr)
}

func runLauncherLocal(local launcherLocal, stdout io.Writer) error {
	switch local {
	case localHelp:
		fmt.Fprintln(stdout, launcherHelp)
	case localVersion:
		fmt.Fprintf(stdout, "lys-shell launcher %s\n", buildinfo.Version())
	case localDumpTheme:
		fmt.Fprintln(stdout, launcherDumpTheme)
	case localDumpConfig:
		svc, err := loadUserConfig()
		if err != nil {
			return err
		}
		v, err := svc.GetByPath("launcher")
		if err != nil {
			return fmt.Errorf("failed to read the launcher config: %w", err)
		}
		_, err = fmt.Fprintln(stdout, config.FormatGetValue(v))
		return err
	case localListKeybindings:
		svc, err := loadUserConfig()
		if err != nil {
			return err
		}
		cfg := svc.Config()
		for _, b := range launcher.EffectiveKeybindings(cfg.Launcher.Keybindings) {
			fmt.Fprintf(stdout, "kb-%s: %s\n", b.Action, b.Keys)
		}
		// The mouse bindings share the listing: it is where someone looks
		// to find out what is bound.
		for _, b := range launcher.EffectiveMouseBindings(cfg.Launcher.MouseBindings) {
			fmt.Fprintf(stdout, "%s: %s\n", b.Action, b.Keys)
		}
	case localClearHistory:
		return clearLauncherHistory()
	}
	return nil
}

// clearLauncherHistory forgets every launch in the history the shell's
// launcher ranks by.
func clearLauncherHistory() (err error) {
	h, err := launcher.OpenHistory(time.Now)
	if err != nil {
		return fmt.Errorf("clear the launcher history: %w", err)
	}
	defer func() { err = errors.Join(err, h.Close()) }()
	if err := h.Clear(); err != nil {
		return fmt.Errorf("clear the launcher history: %w", err)
	}
	return nil
}

// runLauncherSession drives one session: stream rows (dmenu), await the
// terminal frame, print it rofi-style, return the code.
func runLauncherSession(inv launcherInvocation, stdin io.Reader, stdout, stderr io.Writer) int {
	prompt := ""
	if inv.options.Prompt != nil {
		prompt = *inv.options.Prompt
	}
	client, err := launcheripc.Open(inv.options, inv.replace)
	if err != nil {
		fmt.Fprintf(stderr, "lys-shell launcher: %v\n", err)
		return 1
	}
	// The write half stays open for the whole session, dmenu included:
	// closing it is the EOF the shell reads as the client dying.
	defer func() { _ = client.Close() }()
	if inv.options.Dmenu {
		go func() {
			rows, err := readRows(inv, stdin)
			if err != nil {
				fmt.Fprintf(stderr, "lys-shell launcher: reading input failed: %v\n", err)
			}
			pumpRows(client, rows)
		}()
	}
	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(interrupt)
	frames := make(chan frameOrErr, 1)
	go func() {
		for {
			f, err := client.NextFrame()
			frames <- frameOrErr{f, err}
			if err != nil || f.Type != launcheripc.FrameOpened {
				return
			}
		}
	}()
	for {
		var fe frameOrErr
		select {
		case <-interrupt:
			return 1
		case fe = <-frames:
		}
		if errors.Is(fe.err, launcheripc.ErrDisconnected) {
			return 1
		}
		if fe.err != nil {
			fmt.Fprintf(stderr, "lys-shell launcher: %v\n", fe.err)
			return 1
		}
		switch f := fe.frame; f.Type {
		case launcheripc.FrameOpened:
		case launcheripc.FrameBusy:
			fmt.Fprintln(stderr, "lys-shell launcher: another session is active (use -replace)")
			return 1
		case launcheripc.FrameResult:
			printLauncherResult(stdout, inv.format, f, prompt)
			return f.Code
		case launcheripc.FrameCancelled:
			return f.Code
		case launcheripc.FrameNoRow:
			why, ok := noRowMessages[f.Reason]
			if !ok || inv.options.Run == nil {
				fmt.Fprintf(stderr, "lys-shell launcher: launcher socket protocol error: no-row %q to a session that ran none or for no known reason\n", f.Reason)
				return 1
			}
			fmt.Fprintf(stderr, "lys-shell launcher: row %s: %s\n", *inv.options.Run, why)
			return f.Code
		case launcheripc.FrameDump:
			for _, item := range f.Items {
				fmt.Fprintln(stdout, item)
			}
			return 0
		default:
			fmt.Fprintf(stderr, "lys-shell launcher: launcher socket protocol error: unknown frame %q\n", f.Type)
			return 1
		}
	}
}

// launcherRun is `lys-shell launcher run <row>`.
const launcherRun = "run"

// runLauncherRow runs the one row args name, as an ID or a link, the
// way a hotkey does: a row that asks for more opens the panel on it.
func runLauncherRow(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	id, err := parseRunTarget(args)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	row := string(id)
	return runLauncherSession(launcherInvocation{options: launcheripc.SessionOptions{Run: &row}, format: "s"}, stdin, stdout, stderr)
}

// parseRunTarget is the row args name: one `<source>/<row>`, or a
// lys-launcher://run/ link.
func parseRunTarget(args []string) (rowid.ID, error) {
	if len(args) != 1 {
		return "", errors.New("run takes one row: <source>/<row> or " + rowid.Scheme + "://run/<source>/<row>")
	}
	if strings.HasPrefix(args[0], rowid.Scheme+":") {
		return rowid.ParseURL(args[0])
	}
	return rowid.Parse(args[0])
}

// noRowMessages say why a row did not run, by the shell's reason.
var noRowMessages = map[launcheripc.NoRowReason]string{
	launcheripc.NoRowMalformed:    "the shell read no row",
	launcheripc.NoRowSourceOff:    "its source is not in launcher.search.providers",
	launcheripc.NoRowGone:         "its source no longer lists it",
	launcheripc.NoRowNothingToRun: "it has nothing to run",
}

type frameOrErr struct {
	frame launcheripc.ServerFrame
	err   error
}

// readRows reads the dmenu rows, from -input or stdin, split on the
// separator.
func readRows(inv launcherInvocation, stdin io.Reader) ([]string, error) {
	var raw []byte
	var err error
	if inv.inputFile != nil {
		raw, err = os.ReadFile(*inv.inputFile)
	} else {
		raw, err = io.ReadAll(stdin)
	}
	if err != nil {
		return nil, err
	}
	separator := "\n"
	if inv.rowSeparator != nil {
		separator = *inv.rowSeparator
	}
	return splitRows(string(raw), separator), nil
}

// pumpRows streams rows in chunks, then rows-done. The writer is
// deliberately left open afterwards.
func pumpRows(client *launcheripc.Client, rows []string) {
	for start := 0; start < len(rows); start += launcheripc.RowChunk {
		end := min(start+launcheripc.RowChunk, len(rows))
		if client.SendRows(rows[start:end]) != nil {
			return
		}
	}
	_ = client.FinishRows()
}

// splitRows splits the input on -sep (\n, \0, \t spelled escaped are
// the chars); a trailing separator's empty phantom row is dropped.
func splitRows(raw, separator string) []string {
	switch separator {
	case `\n`:
		separator = "\n"
	case `\0`:
		separator = "\x00"
	case `\t`:
		separator = "\t"
	}
	rows := strings.Split(raw, separator)
	if rows[len(rows)-1] == "" {
		rows = rows[:len(rows)-1]
	}
	return rows
}

// printLauncherResult is rofi -format: s text, i 0-based index, d
// 1-based, q quoted text, p prompt, f filter, F quoted filter. The
// filter and prompt formats still print once when nothing was selected.
func printLauncherResult(w io.Writer, format string, result launcheripc.ServerFrame, prompt string) {
	field, ok := rofiFields[format]
	if !ok {
		field = rofiFields["s"]
	}
	for _, row := range result.Selected {
		fmt.Fprintln(w, field.of(row, result.Filter, prompt))
	}
	if len(result.Selected) == 0 && field.rowless {
		fmt.Fprintln(w, field.of(launcheripc.Selected{}, result.Filter, prompt))
	}
}

// rofiField is what a -format prints of a selected row, the session's
// filter and its prompt; a rowless one prints once with no row too.
type rofiField struct {
	of      func(row launcheripc.Selected, filter, prompt string) string
	rowless bool
}

// rofiFields are the -format letters; any other prints the text.
var rofiFields = map[string]rofiField{
	"s": {of: func(row launcheripc.Selected, _, _ string) string { return row.Text }},
	"i": {of: func(row launcheripc.Selected, _, _ string) string { return strconv.FormatInt(row.Index, 10) }},
	"d": {of: func(row launcheripc.Selected, _, _ string) string { return strconv.FormatInt(row.Index+1, 10) }},
	"q": {of: func(row launcheripc.Selected, _, _ string) string { return shlex.MustQuote(row.Text) }},
	"p": {of: func(_ launcheripc.Selected, _, prompt string) string { return prompt }, rowless: true},
	"f": {of: func(_ launcheripc.Selected, filter, _ string) string { return filter }, rowless: true},
	"F": {of: func(_ launcheripc.Selected, filter, _ string) string { return shlex.MustQuote(filter) }, rowless: true},
}

// launcherCommand passes every argument, flags
// included, passes through raw to the rofi-compatible parser, and the
// session's rofi exit code is the process's.
func launcherCommand() *cli.Command {
	return &cli.Command{
		Name:            "launcher",
		About:           "Application launcher / dmenu with rofi-compatible flags",
		DisableHelpFlag: true,
		Args: []*cli.Arg{
			{ID: "args", Multiple: true, TrailingVarArg: true, Help: "Raw rofi-style args (single-dash long flags, e.g. `-show drun`)"},
		},
		Run: func(m *cli.Matches) error {
			args := cli.Values[string](m, "args")
			if code := runLauncher(args, os.Stdin, m.Stdout(), m.Stderr()); code != 0 {
				return cli.ExitError{Code: code}
			}
			return nil
		},
	}
}
