// Package formercommand is what became of the commands that lys's programs
// had before lysctl.
package formercommand

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/boundcommand"
	"github.com/stubbedev/lys/desktop/settingspage"
)

// Command is a command that is gone and the one that does its work.
type Command struct {
	// Former is the program and the words that named the command.
	Former string
	// Current is the command that took over. It need not take the arguments
	// of Former.
	Current string
	// Rewritten is the arguments, "" for none, with which lys itself wrote the
	// command into a config, or with which it can only mean Current with the
	// same arguments. Any other line is a person's, to report and leave alone.
	Rewritten []string
}

var alone = []string{""}

// Commands is every command that is gone and has a replacement.
var Commands = []Command{
	{Former: "lys-shell audio output-volume", Current: "lysctl audio volume", Rewritten: []string{"+5", "-5"}},
	{Former: "lys-shell audio output-mute", Current: boundcommand.SpeakerMute, Rewritten: alone},
	{Former: "lys-shell audio input-volume", Current: "lysctl audio volume --input", Rewritten: []string{"+5", "-5"}},
	{Former: "lys-shell audio input-mute", Current: boundcommand.MicMute, Rewritten: alone},
	{Former: "lys-shell audio sinks", Current: "lysctl audio list"},
	{Former: "lys-shell audio sources", Current: "lysctl audio list --input"},
	{Former: "lys-shell audio status", Current: "lysctl audio status"},

	{Former: "lys-shell media list", Current: "lysctl media list"},
	{Former: "lys-shell media play-pause", Current: boundcommand.MediaToggle, Rewritten: alone},
	{Former: "lys-shell media stop", Current: "lysctl media stop"},
	{Former: "lys-shell media next", Current: boundcommand.MediaNext, Rewritten: alone},
	{Former: "lys-shell media previous", Current: boundcommand.MediaPrevious, Rewritten: alone},
	{Former: "lys-shell media shuffle", Current: "lysctl media shuffle"},
	{Former: "lys-shell media loop", Current: "lysctl media loop"},
	{Former: "lys-shell media active", Current: "lysctl media use"},
	{Former: "lys-shell media info", Current: "lysctl media status"},

	{Former: "lys-shell idle on", Current: "lysctl idle on"},
	{Former: "lys-shell idle off", Current: "lysctl idle off"},
	{Former: "lys-shell idle toggle", Current: boundcommand.IdleToggle, Rewritten: alone},
	{Former: "lys-shell idle toggle --indefinite", Current: boundcommand.IdleToggleForever, Rewritten: alone},
	{Former: "lys-shell idle toggle -i", Current: boundcommand.IdleToggleForever},
	{Former: "lys-shell idle duration", Current: "lysctl idle duration"},
	{Former: "lys-shell idle remaining", Current: "lysctl idle status"},
	{Former: "lys-shell idle status", Current: "lysctl idle status"},

	{Former: "lys-shell focus end", Current: boundcommand.FocusStop, Rewritten: alone},
	{Former: "lys-shell focus status", Current: "lysctl focus status"},

	{Former: "lys-shell power status", Current: "lysctl power profile"},
	{Former: "lys-shell power list", Current: "lysctl power profile"},
	{Former: "lys-shell power set", Current: "lysctl power profile"},
	{Former: "lys-shell power cycle", Current: "lysctl power profile next"},

	{Former: "lys-shell notify list", Current: "lysctl notification list"},
	{Former: "lys-shell notify status", Current: "lysctl notification status"},
	{Former: "lys-shell notify dismiss", Current: "lysctl notification dismiss"},
	{Former: "lys-shell notify dismiss-all", Current: "lysctl notification clear"},
	{Former: "lys-shell notify dnd", Current: boundcommand.DNDToggle, Rewritten: alone},
	{Former: "lys-shell notify dnd --until", Current: "lysctl notification dnd --until"},
	{Former: "lys-shell notify dnd -u", Current: "lysctl notification dnd --until"},

	{Former: "lys-shell systray list", Current: "lysctl tray list"},
	{Former: "lys-shell systray status", Current: "lysctl tray list"},
	{Former: "lys-shell systray activate", Current: "lysctl tray activate"},

	{Former: "lys-shell wallpaper set", Current: "lysctl wallpaper set"},
	{Former: "lys-shell wallpaper cycle", Current: "lysctl wallpaper cycle"},
	{Former: "lys-shell wallpaper next", Current: "lysctl wallpaper next"},
	{Former: "lys-shell wallpaper previous", Current: "lysctl wallpaper previous"},
	{Former: "lys-shell wallpaper stop", Current: "lysctl wallpaper stop"},
	{Former: "lys-shell wallpaper info", Current: "lysctl wallpaper status"},
	{Former: "lys-shell wallpaper theming-monitor", Current: "lysctl wallpaper theming"},

	{Former: "lys-shell recorder start", Current: boundcommand.CaptureStart, Rewritten: alone},
	{Former: "lys-shell recorder stop", Current: boundcommand.CaptureStop, Rewritten: alone},
	{Former: "lys-shell recorder toggle", Current: boundcommand.CaptureToggle, Rewritten: alone},
	{Former: "lys-shell recorder pause", Current: boundcommand.CapturePause, Rewritten: alone},
	{Former: "lys-shell recorder resume", Current: boundcommand.CaptureResume, Rewritten: alone},
	{Former: "lys-shell recorder status", Current: "lysctl capture status"},
	{Former: "lys-shell recorder replay start", Current: "lysctl capture replay on"},
	{Former: "lys-shell recorder replay stop", Current: "lysctl capture replay off"},
	{Former: "lys-shell recorder replay save", Current: "lysctl capture save-replay"},

	{Former: "lys-shell screenshot", Current: "lysctl capture region", Rewritten: alone},
	{Former: "lys-shell screenshot region", Current: "lysctl capture region", Rewritten: alone},
	{Former: "lys-shell screenshot output", Current: "lysctl capture output", Rewritten: alone},
	{Former: "lys-shell screenshot screen", Current: "lysctl capture screen", Rewritten: alone},
	{Former: "lys-shell screenshot window", Current: "lysctl capture window", Rewritten: alone},
	{Former: "lys-shell screenshot text", Current: "lysctl capture text", Rewritten: alone},
	{Former: "lys-shell screenshot qr", Current: "lysctl capture qr", Rewritten: alone},
	{Former: "lys-shell colorpicker", Current: "lysctl capture color --copy", Rewritten: alone},
	{Former: "lys-shell colorpicker --no-copy", Current: "lysctl capture color"},

	{Former: "lys-shell config get", Current: "lysctl config get"},
	{Former: "lys-shell config set", Current: "lysctl config set"},
	{Former: "lys-shell config reset", Current: "lysctl config reset"},
	{Former: "lys-shell config schema", Current: "lysctl config schema"},
	{Former: "lys-shell config default", Current: "lysctl config default"},

	{Former: "lys-shell icons setup", Current: "lysctl icon setup"},
	{Former: "lys-shell icons install", Current: "lysctl icon install"},
	{Former: "lys-shell icons import", Current: "lysctl icon import"},
	{Former: "lys-shell icons remove", Current: "lysctl icon remove"},
	{Former: "lys-shell icons sources", Current: "lysctl icon sets"},
	{Former: "lys-shell icons list", Current: "lysctl icon list"},
	{Former: "lys-shell icons open", Current: "lysctl icon open"},
	{Former: "lys-shell icons export", Current: "lysctl icon export"},
	{Former: "lys-shell icons sync", Current: "lysctl icon sync"},
	{Former: "lys-shell icons sync --dry-run", Current: "lysctl icon missing"},

	{Former: "lys-shell lock", Current: "lysctl session lock"},
	{Former: "lys-shell logout", Current: "lysctl session logout --yes", Rewritten: alone},

	{Former: "lys-shell launcher", Current: "lysctl launcher -show search"},
	{Former: "lys-shell launcher -show", Current: "lysctl launcher -show"},
	{Former: "lys-shell launcher -dmenu", Current: "lysctl launcher -dmenu"},
	{Former: "lys-shell launcher -clear-history", Current: "lysctl launcher clear"},
	{Former: "lys-shell launcher run", Current: "lysctl launcher run"},

	{Former: "lys-shell panel start", Current: "lysctl shell start"},
	{Former: "lys-shell panel stop", Current: "lysctl shell stop"},
	{Former: "lys-shell panel restart", Current: "lysctl shell restart"},
	{Former: "lys-shell panel status", Current: "lysctl shell status"},
	{Former: "lys-shell panel inspect", Current: "lysctl shell inspect"},
	{Former: "lys-shell panel settings", Current: settingspage.Program},
	{Former: "lys-shell panel hide", Current: "lysctl bar hide"},
	{Former: "lys-shell panel show", Current: "lysctl bar show"},
	{Former: "lys-shell panel toggle", Current: "lysctl bar toggle"},
	{Former: "lys-shell panel reveal", Current: "lysctl bar reveal"},
	{Former: "lys-shell panel dashboard", Current: "lysctl bar dashboard"},
	{Former: "lys-shell panel focus", Current: "lysctl bar focus"},

	{Former: "lys-shell widget update", Current: "lysctl widget update"},
	{Former: "lys-shell toast", Current: "lysctl widget toast"},

	{Former: "lys-shell vpn sso-callback", Current: "lysctl vpn complete-sign-in"},

	{Former: "lys-power status", Current: "lysctl power status"},
	{Former: "lys-power predict", Current: "lysctl power status"},
	{Former: "lys-power full", Current: "lysctl power full"},
	{Former: "lys-power energy", Current: "lysctl power energy"},

	{Former: "lys-agent sessions", Current: "lysctl agent list", Rewritten: alone},
	{Former: "lys-agent run", Current: "lysctl agent run"},

	{Former: "lys-polkit revoke", Current: "lysctl auth revoke"},

	{Former: "lys-wmctl dispatch submap reset", Current: boundcommand.LeaveSubmap, Rewritten: alone},
	{Former: "lys-wmctl dispatch", Current: "lysctl compositor dispatch"},
	{Former: "lys-wmctl batch", Current: "lysctl compositor dispatch"},
	{Former: "lys-wmctl reload", Current: "lysctl compositor reload"},
	{Former: "lys-wmctl upgrade", Current: "lysctl compositor upgrade"},
	{Former: "lys-wmctl outputs", Current: "lysctl output list"},
	{Former: "lys-wmctl output create", Current: "lysctl output create"},
	{Former: "lys-wmctl output remove", Current: "lysctl output remove"},
	{Former: "lys-wmctl workspaces", Current: "lysctl workspace list"},
	{Former: "lys-wmctl layout", Current: "lysctl workspace layouts"},
	{Former: "lys-wmctl workspace_layouts", Current: "lysctl workspace layouts"},
	{Former: "lys-wmctl set_workspace_layout", Current: "lysctl workspace set-layout"},
	{Former: "lys-wmctl scratchpads", Current: "lysctl workspace scratchpads"},
	{Former: "lys-wmctl windows", Current: "lysctl window list"},
	{Former: "lys-wmctl active_window", Current: "lysctl window show"},
	{Former: "lys-wmctl pick_window", Current: "lysctl window pick"},
	{Former: "lys-wmctl icon", Current: "lysctl window icon"},
	{Former: "lys-wmctl submap", Current: "lysctl compositor submap"},
	{Former: "lys-wmctl keyboard_layouts", Current: "lysctl input layouts"},
	{Former: "lys-wmctl locks", Current: "lysctl input locks"},
	{Former: "lys-wmctl devices", Current: "lysctl input list"},
	{Former: "lys-wmctl reduced_motion", Current: "lysctl compositor status"},
	{Former: "lys-wmctl version", Current: "lysctl compositor status"},
	{Former: "lys-wmctl overview", Current: "lysctl compositor overview"},
	{Former: "lys-wmctl config_problems", Current: "lysctl compositor problems"},
	{Former: "lys-wmctl layers", Current: "lysctl compositor layers"},
	{Former: "lys-wmctl binds", Current: "lysctl compositor binds"},
	{Former: "lys-wmctl cast_target", Current: "lysctl compositor cast"},
	{Former: "lys-wmctl flips", Current: "lysctl output frames"},
	{Former: "lys-wmctl binary", Current: "lysctl compositor binary"},
	{Former: "lys-wmctl watch", Current: "lysctl compositor watch"},
}

// Rename is a command that took a new name: a line that begins with Former
// means the same with Current in its place, whatever follows.
type Rename struct {
	Former, Current string
}

// Renames is every command that took a new name.
var Renames = []Rename{
	{Former: "lysctl wm", Current: "lysctl compositor"},
	{Former: "lysctl calendar new", Current: "lysctl calendar create"},
	{Former: "lysctl contact new", Current: "lysctl contact create"},
	{Former: "lysctl note add", Current: "lysctl note create"},
	{Former: "lysctl note new", Current: "lysctl note compose"},
	{Former: "lysctl todo add", Current: "lysctl todo create"},
	{Former: "lys-agent sessions list", Current: "lysctl agent list"},
	{Former: "lys-agent sessions show", Current: "lysctl agent show"},
	{Former: "lys-agent sessions delete", Current: "lysctl agent delete"},
	{Former: "lys-agent models", Current: "lysctl agent models"},
}

func (r Rename) command() Command { return Command{Former: r.Former, Current: r.Current} }

// rewrite is line with Current in the place of Former, the rest of it as it
// was, false when line does not begin with Former.
func (r Rename) rewrite(line string) (string, bool) {
	rest := line
	for word := range strings.FieldsSeq(r.Former) {
		after, ok := strings.CutPrefix(strings.TrimLeft(rest, " \t"), word)
		if !ok || after != "" && !strings.ContainsRune(" \t", rune(after[0])) {
			return "", false
		}
		rest = after
	}
	return r.Current + rest, true
}

// Dropped is a command that is gone, or a use of one, that nothing took over.
type Dropped struct {
	// Former is the program and the words that named the command.
	Former string
	// Instead is what to do now, in Markdown.
	Instead string
}

// WithoutSuccessor is every command that is gone and has no replacement, or
// one that does less.
var WithoutSuccessor = []Dropped{
	{Former: "lys-shell icons list -i", Instead: "The search while typing is gone. `lysctl icon list QUERY` prints the icons that match, best first."},
	{Former: "lys-shell launcher -clear-history", Instead: "It also worked while the shell was not running. `lysctl launcher clear` asks the running shell, and exits with status 3 when there is none."},
	{Former: "lys-shell completions", Instead: "The commands that lys-shell has left need none. `lysctl completion` prints those of `lysctl`, which its packages install."},
	{Former: "lys-shell config docs", Instead: "It wrote pages of this manual, which `just shell::config-reference` does in the repository."},
}

// With is the current command with the arguments of the former one.
func (c Command) With(arguments string) string {
	return strings.TrimSuffix(c.Current+" "+arguments, " ")
}

func (c Command) String() string { return fmt.Sprintf("`%s` is now `%s`", c.Former, c.Current) }

// Rewrite is line with the command that took over, false when line is not
// one of the lines Rewritten holds and begins with no name Renames holds.
func Rewrite(line string) (string, bool) {
	for _, r := range Renames {
		if current, ok := r.rewrite(line); ok {
			return current, true
		}
	}
	words := strings.Fields(line)
	for _, c := range Commands {
		former := strings.Fields(c.Former)
		if len(words) < len(former) || !slices.Equal(words[:len(former)], former) {
			continue
		}
		if arguments := strings.Join(words[len(former):], " "); slices.Contains(c.Rewritten, arguments) {
			return c.With(arguments), true
		}
	}
	return "", false
}

// Find is the first command in a person's shell line that is gone, or that
// goes by a former name.
func Find(line string) (Command, bool) {
	words := strings.FieldsFunc(line, func(r rune) bool { return strings.ContainsRune(" \t\n\"'`;&|()", r) })
	for i := range words {
		var found Command
		for _, c := range Commands {
			found = longer(found, c, words[i:])
		}
		for _, r := range Renames {
			found = longer(found, r.command(), words[i:])
		}
		if found.Former != "" {
			return found, true
		}
	}
	return Command{}, false
}

// longer is c when words start with it and it names more than found does,
// else found.
func longer(found, c Command, words []string) Command {
	if len(c.Former) > len(found.Former) && starts(words, strings.Fields(c.Former)) {
		return c
	}
	return found
}

func starts(words, former []string) bool {
	return len(words) >= len(former) && path.Base(words[0]) == former[0] && slices.Equal(words[1:len(former)], former[1:])
}
