package rofi

import (
	"fmt"
	"io"
	"os"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/buildinfo"
	"github.com/stubbedev/lys/shell/service/launcher/bindings"
)

const options = `WHAT TO SHOW:
    -show search      the search panel: apps, windows, files, sums, commands and more
    -show <mode>      a mode (drun, run, window, ssh, ...)
    -show selection   what can be done with the primary selection: text, a link,
                      an address, a path or files
    -dmenu            dmenu mode: rows from stdin, selection to stdout
    -e <message>      message dialog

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

Local commands: -help, -version, -dump-config, -dump-theme, -list-keybindings.
"lysctl launcher" searches, runs a row by its name and forgets the history.`

// dumpTheme is the -dump-theme answer: there are no rasi
// themes.
const dumpTheme = `# lys does not use rasi themes; the launcher is styled by the
# lys-shell palette/CSS system. See ` + "`lys-settings`" + ` (Launcher page)
# and the styling config section.`

func (c Command) local(asked local, stdout io.Writer) error {
	var err error
	switch asked {
	case localHelp:
		_, err = fmt.Fprintf(stdout, "%s — rofi-compatible application launcher / dmenu\n\nUSAGE:\n    %s OPTION...\n\n%s\n", c.Name, c.Name, options)
	case localVersion:
		_, err = fmt.Fprintf(stdout, "%s %s\n", c.Name, buildinfo.Version())
	case localDumpTheme:
		_, err = fmt.Fprintln(stdout, dumpTheme)
	case localDumpConfig:
		return dumpConfig(stdout)
	case localListKeybindings:
		return listKeybindings(stdout)
	}
	return err
}

func dumpConfig(stdout io.Writer) error {
	svc, err := config.LoadUser(os.Getenv, config.StderrDiagnostics)
	if err != nil {
		return err
	}
	v, err := svc.GetByPath("launcher")
	if err != nil {
		return fmt.Errorf("failed to read the launcher config: %w", err)
	}
	_, err = fmt.Fprintln(stdout, config.FormatGetValue(v))
	return err
}

// listKeybindings lists the mouse bindings with the keys: it is where
// someone looks to find out what is bound.
func listKeybindings(stdout io.Writer) error {
	svc, err := config.LoadUser(os.Getenv, config.StderrDiagnostics)
	if err != nil {
		return err
	}
	l := svc.Config().Launcher
	for _, b := range bindings.Keys(l.Keybindings) {
		if _, err := fmt.Fprintf(stdout, "kb-%s: %s\n", b.Action, b.Keys); err != nil {
			return err
		}
	}
	for _, b := range bindings.Mouse(l.MouseBindings) {
		if _, err := fmt.Fprintf(stdout, "%s: %s\n", b.Action, b.Keys); err != nil {
			return err
		}
	}
	return nil
}
