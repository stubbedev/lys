// Command lys-wmctl queries and controls a running lys-wm over its IPC socket.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
	"github.com/stubbedev/lys/wm/internal/backend"
	"github.com/stubbedev/lys/wm/internal/wm"
)

const usage = `usage: lys-wmctl [--socket <path>] <command>

  dispatch <action> [args...]  run an action, as a keybind would (see https://stubbedev.github.io/lys/wm/actions)
  batch <action>...            run each argument as an action, in order and at once,
                               stopping at the first that fails
  reload                       read the config file again; prints what it did not apply
  upgrade [--notice] <path>
                               move this session to the lys-wm at path, keeping its clients;
                               refused and unchanged if any client cannot be kept, and
                               nothing to do if the session runs that file already; with
                               --notice a refusal or failure also shows on every output
                               until dismissed
  config_problems              print what the last load of the config did not apply as JSON
  outputs                      print the outputs as JSON
  workspaces                   print the open workspaces as JSON
  windows                      print the mapped windows as JSON
  active_window                print the focused window as JSON; fails when none is
  scratchpads                  print the scratchpads as JSON
  overview                     print whether the overview is open as JSON
  cast_target                  print what dynamic screencasts show as JSON
  submap                       print the bind submap as JSON, "" for the default binds
  layout                       print the keyboard layout group as JSON
  keyboard_layouts             print the keyboard's layouts and the active one's index as JSON
  locks                        print the Caps, Num and Scroll Lock state as JSON
  reduced_motion               print whether animations.reduced_motion is on as JSON
  version                      print the IPC protocol version
  binary                       print the path of the lys-wm binary the session runs as JSON
  layers                       print the mapped layer surfaces (bars, wallpapers) as JSON
  devices                      print the input devices as JSON
  binds                        print the binds with their chords, actions, flags and
                               descriptions as JSON
  flips                        print how many frames each output has flipped as JSON
  pick_window                  wait for a click on a window and print its ID; Escape
                               cancels
  watch [--snapshot]           print events as JSON lines until lys-wm exits; with
                               --snapshot, the current state first, as events
  icon <window> <size>         print a window's icon buffer closest to size pixels
                               as JSON, the PNG base64-encoded
  output create [--name <name>] [--scale <s>] <width>x<height>[@<hz>]
                               add a virtual output, at 60 Hz without @<hz>, and
                               print its name as JSON
  output remove <name>         remove a virtual output; its workspaces move as
                               when a monitor is unplugged
  workspace_layouts            print each workspace's tiled tree and floating windows
                               as JSON
  set_workspace_layout <json>  build one workspace's layout as workspace_layouts prints
                               it: its windows move there, its tree is rebuilt and its
                               floating windows take their rects

The socket is --socket, else $LYS_WM_SOCKET, else the only socket in
$XDG_RUNTIME_DIR/lys-wm. The exit status is 3 when no lys-wm answers there,
4 when an upgrade is refused and the session stays as it was, 5 when the lys-wm
there speaks another version of the protocol, and 1 for any other failure.
`

const (
	exitFailed         = 1
	exitNotRunning     = 3
	exitUpgradeRefused = 4
	exitOtherVersion   = 5
)

var errUpgradeRefused = errors.New("lys-wm")

func exitCode(err error) int {
	if _, other := errors.AsType[*wmclient.VersionError](err); other {
		return exitOtherVersion
	}
	switch {
	case errors.Is(err, wmclient.ErrNotRunning):
		return exitNotRunning
	case errors.Is(err, errUpgradeRefused):
		return exitUpgradeRefused
	}
	return exitFailed
}

func main() {
	if err := run(context.Background(), os.Args[1:], os.Getenv, output{results: os.Stdout, warnings: os.Stderr}); err != nil {
		fmt.Fprintln(os.Stderr, "lys-wmctl:", err)
		os.Exit(exitCode(err))
	}
}

var errUsage = errors.New("bad usage")

type output struct {
	results  io.Writer
	warnings io.Writer
}

func (o output) print(result any) error {
	line, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return fmt.Errorf("format the result: %w", err)
	}
	_, err = o.results.Write(append(line, '\n'))
	return err
}

type command func(ctx context.Context, c *wmclient.Client, out output) error

func printing[T any](ask func(*wmclient.Client, context.Context) (T, error)) command {
	return func(ctx context.Context, c *wmclient.Client, out output) error {
		result, err := ask(c, ctx)
		if err != nil {
			return err
		}
		return out.print(result)
	}
}

var plainCommands = map[wmipc.Kind]command{
	"reload":                   reload,
	wmipc.KindOutputs:          printing((*wmclient.Client).Outputs),
	wmipc.KindWorkspaces:       printing((*wmclient.Client).Workspaces),
	wmipc.KindWindows:          printing((*wmclient.Client).WindowDetails),
	wmipc.KindActiveWindow:     printing((*wmclient.Client).ActiveWindowDetails),
	wmipc.KindSubmap:           printing((*wmclient.Client).Submap),
	wmipc.KindLayout:           printing((*wmclient.Client).Layout),
	wmipc.KindKeyboardLayouts:  printing((*wmclient.Client).KeyboardLayouts),
	wmipc.KindLocks:            printing((*wmclient.Client).Locks),
	wmipc.KindReducedMotion:    printing((*wmclient.Client).ReducedMotion),
	wmipc.KindOverview:         printing((*wmclient.Client).Overview),
	wmipc.KindScratchpads:      printing((*wmclient.Client).Scratchpads),
	wmipc.KindConfigProblems:   printing((*wmclient.Client).ConfigProblems),
	wmipc.KindVersion:          printing((*wmclient.Client).Version),
	wmipc.KindLayers:           printing((*wmclient.Client).Layers),
	wmipc.KindDevices:          printing((*wmclient.Client).DeviceDetails),
	wmipc.KindPickWindow:       printing((*wmclient.Client).PickWindow),
	wmipc.KindBinds:            printing((*wmclient.Client).BindDetails),
	wmipc.KindCastTarget:       printing((*wmclient.Client).CastTarget),
	wmipc.KindFlips:            printing((*wmclient.Client).Flips),
	wmipc.KindBinary:           printing((*wmclient.Client).Binary),
	wmipc.KindWorkspaceLayouts: printing((*wmclient.Client).WorkspaceLayouts),
}

func parseArgs(args []string) (command, error) {
	if len(args) == 0 {
		return nil, fmt.Errorf("%w: no command", errUsage)
	}
	cmd, rest := args[0], args[1:]
	switch kind := wmipc.Kind(cmd); {
	case kind == wmipc.KindDispatch:
		if len(rest) == 0 {
			return nil, fmt.Errorf("%w: dispatch needs an action", errUsage)
		}
		return dispatch(strings.Join(rest, " ")), nil
	case cmd == "batch":
		if len(rest) == 0 {
			return nil, fmt.Errorf("%w: batch needs at least one action", errUsage)
		}
		return dispatch(rest...), nil
	case kind == wmipc.KindWatch:
		switch {
		case len(rest) == 0:
			return watch((*wmclient.Client).Watch), nil
		case len(rest) == 1 && rest[0] == "--snapshot":
			return watch((*wmclient.Client).WatchSnapshot), nil
		}
		return nil, fmt.Errorf("%w: watch takes only --snapshot", errUsage)
	case kind == wmipc.KindIcon:
		return parseIcon(rest)
	case kind == wmipc.KindUpgrade:
		return parseUpgrade(rest)
	case cmd == "output":
		return parseOutput(rest)
	case kind == wmipc.KindSetWorkspaceLayout:
		return parseSetWorkspaceLayout(rest)
	}
	run, known := plainCommands[wmipc.Kind(cmd)]
	if !known {
		return nil, fmt.Errorf("%w: unknown command %q", errUsage, cmd)
	}
	if len(rest) != 0 {
		return nil, fmt.Errorf("%w: %s takes no arguments", errUsage, cmd)
	}
	return run, nil
}

func dispatch(actions ...string) command {
	return func(ctx context.Context, c *wmclient.Client, _ output) error { return c.Dispatch(ctx, actions...) }
}

func reload(ctx context.Context, c *wmclient.Client, out output) error {
	if err := c.Dispatch(ctx, wm.ReloadAction{}.String()); err != nil {
		return err
	}
	problems, err := c.ConfigProblems(ctx)
	if err != nil {
		return fmt.Errorf("ask what the reload did not apply: %w", err)
	}
	for _, m := range problems.Messages {
		if _, err := fmt.Fprintln(out.warnings, "lys-wmctl: warning:", m); err != nil {
			return err
		}
	}
	return nil
}

func watch(open func(*wmclient.Client, context.Context, ...wmipc.EventKind) (*wmclient.Stream, error)) command {
	return func(ctx context.Context, c *wmclient.Client, out output) (err error) {
		stream, err := open(c, ctx)
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, stream.Close()) }()
		for {
			line, err := stream.NextLine()
			if err != nil {
				return err
			}
			if _, err := out.results.Write(line); err != nil {
				return err
			}
		}
	}
}

func parseSetWorkspaceLayout(args []string) (command, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("%w: %s takes the layout as one JSON argument", errUsage, wmipc.KindSetWorkspaceLayout)
	}
	var l wmipc.WorkspaceLayout
	dec := json.NewDecoder(strings.NewReader(args[0]))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&l); err != nil {
		return nil, fmt.Errorf("%w: %s: %w", errUsage, wmipc.KindSetWorkspaceLayout, err)
	}
	return func(ctx context.Context, c *wmclient.Client, _ output) error { return c.SetWorkspaceLayout(ctx, l) }, nil
}

func parseOutput(args []string) (command, error) {
	if len(args) == 0 {
		return nil, fmt.Errorf("%w: output takes create or remove", errUsage)
	}
	switch verb, rest := args[0], args[1:]; verb {
	case "create":
		return parseCreateOutput(rest)
	case "remove":
		if len(rest) != 1 {
			return nil, fmt.Errorf("%w: output remove takes the name of a virtual output", errUsage)
		}
		return func(ctx context.Context, c *wmclient.Client, _ output) error { return c.RemoveOutput(ctx, rest[0]) }, nil
	default:
		return nil, fmt.Errorf("%w: output takes create or remove, not %q", errUsage, verb)
	}
}

func parseCreateOutput(args []string) (command, error) {
	flags := flag.NewFlagSet("output create", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	name := flags.String("name", "", "")
	scale := flags.Float64("scale", 0, "")
	if err := flags.Parse(args); err != nil {
		return nil, fmt.Errorf("%w: output create: %w", errUsage, err)
	}
	if flags.NArg() != 1 {
		return nil, fmt.Errorf("%w: output create takes one <width>x<height>[@<hz>]", errUsage)
	}
	scaled := false
	flags.Visit(func(f *flag.Flag) { scaled = scaled || f.Name == "scale" })
	if scaled && !(*scale > 0) {
		return nil, fmt.Errorf("%w: output create: scale %g is not above 0", errUsage, *scale)
	}
	m, err := wmipc.ParseMode(flags.Arg(0))
	if err != nil {
		return nil, fmt.Errorf("%w: output create: %w", errUsage, err)
	}
	if m.RefreshMHz == 0 {
		m.RefreshMHz = backend.DefaultRefreshMHz
	}
	return func(ctx context.Context, c *wmclient.Client, out output) error {
		created, err := c.CreateOutput(ctx, wmipc.CreateOutputParams{Name: *name, Mode: m, Scale: *scale})
		if err != nil {
			return err
		}
		return out.print(wmipc.CreatedOutput{Name: created})
	}, nil
}

func parseUpgrade(args []string) (command, error) {
	var params wmipc.UpgradeParams
	flags := flag.NewFlagSet("upgrade", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.BoolVar(&params.Notice, "notice", false, "")
	if err := flags.Parse(args); err != nil {
		return nil, fmt.Errorf("%w: upgrade: %w", errUsage, err)
	}
	if flags.NArg() != 1 {
		return nil, fmt.Errorf("%w: upgrade takes the path of the new lys-wm", errUsage)
	}
	path, err := exec.LookPath(flags.Arg(0))
	if err != nil {
		return nil, fmt.Errorf("find the new lys-wm: %w", err)
	}
	if params.Binary, err = filepath.Abs(path); err != nil {
		return nil, fmt.Errorf("find the new lys-wm: %w", err)
	}
	return func(ctx context.Context, c *wmclient.Client, out output) error {
		result, err := c.Upgrade(ctx, params)
		if err != nil {
			return err
		}
		if result.Refused != "" {
			return fmt.Errorf("%w: %s", errUpgradeRefused, result.Refused)
		}
		return out.print(result)
	}, nil
}

func parseIcon(args []string) (command, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("%w: icon takes a window ID and a size", errUsage)
	}
	id, err := strconv.ParseUint(args[0], 10, 64)
	if err != nil || id == 0 {
		return nil, fmt.Errorf("%w: window ID %q is not a positive number", errUsage, args[0])
	}
	size, err := strconv.Atoi(args[1])
	if err != nil || size <= 0 {
		return nil, fmt.Errorf("%w: icon size %q is not a positive number", errUsage, args[1])
	}
	return func(ctx context.Context, c *wmclient.Client, out output) error {
		icon, err := c.Icon(ctx, wmipc.WindowID(id), size)
		if err != nil {
			return err
		}
		return out.print(icon)
	}, nil
}

func run(ctx context.Context, args []string, getenv func(string) string, out output) error {
	flags := flag.NewFlagSet("lys-wmctl", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	socket := flags.String("socket", "", "")
	if err := flags.Parse(args); err != nil {
		return fmt.Errorf("%w\n%s", err, usage)
	}
	run, err := parseArgs(flags.Args())
	if err != nil {
		return fmt.Errorf("%w\n%s", err, usage)
	}
	path := *socket
	if path == "" {
		if path, err = wmclient.Find(getenv); err != nil {
			return err
		}
	}
	return run(ctx, wmclient.New(path), out)
}
