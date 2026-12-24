package window

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/action"
	"github.com/stubbedev/lys/ctl/ops/internal/named"
	"github.com/stubbedev/lys/lib/wmipc"
)

// target is what to focus: a window by its ID, or one of focusWords.
type target struct {
	action string
	window *wmipc.WindowID
}

var focusWords = [...]struct{ word, action, help string }{
	{string(action.Left), "focus left", "the window to the left"},
	{string(action.Right), "focus right", "the window to the right"},
	{string(action.Up), "focus up", "the window above"},
	{string(action.Down), "focus down", "the window below"},
	{"last", "focuslast", "the window focused before"},
	{"urgent", "focusurgent", "the window that asks for attention"},
	{"floating", "focusfloating on", "the floating windows"},
	{"tiled", "focusfloating off", "the tiled windows"},
	{"parent", "focusparent", "the group around the focused window"},
	{"child", "focuschild", "back down from a group"},
}

// UnmarshalText reads a window ID or a word.
func (t *target) UnmarshalText(text []byte) error {
	s := string(text)
	if id, err := strconv.ParseUint(s, 10, 64); err == nil {
		window := wmipc.WindowID(id)
		*t = target{action: action.With("focuswindow", action.Window(&window)), window: &window}
		return nil
	}
	for i := range focusWords {
		if focusWords[i].word == s {
			*t = target{action: focusWords[i].action}
			return nil
		}
	}
	return fmt.Errorf("%q is neither the ID of a window nor a place to go", s)
}

type focusParams struct{ Window target }

// to runs an action on the window it names, or on the focused one.
func to(ctx context.Context, s windows, p windowParams, act func(windowParams) string) error {
	return s.DispatchTo(ctx, p.Window, func(window *wmipc.WindowID) string { return act(windowParams{window}) })
}

// anywhere runs an action on a window that lys-wm picks.
func anywhere[P any](ctx context.Context, s windows, p P, act func(P) string) error {
	return s.DispatchAnywhere(ctx, act(p))
}

func focus(on op.Service[windows]) op.Operation {
	declared := action.SpecOf(action.Spec[focusParams]{
		Verb: "focus", Public: true,
		Summary: "Focus a window",
		Help:    "A window on another workspace is shown there, and a minimized one comes back. Besides an ID, WINDOW is left, right, up or down, last for the window focused before, urgent for one that asks for attention, floating or tiled for the windows of that kind on the workspace, or parent and child for the group around the focused window and back.",
		Examples: []op.Example{
			{Args: "7", Does: "focus window 7"},
			{Args: "left", Does: "focus the window to the left"},
			{Args: "last", Does: "go back to the window focused before"},
		},
		Params: func(p *focusParams) []op.Param {
			ids := action.Windows(on)
			return []op.Param{op.Arg("window", &p.Window, "The ID of the window, or where it is").Completing(
				func(ctx context.Context) ([]op.Candidate, error) {
					candidates, err := ids(ctx)
					if err != nil {
						return nil, err
					}
					for i := range focusWords {
						candidates = append(candidates, op.Candidate{Value: focusWords[i].word, Help: focusWords[i].help})
					}
					return candidates, nil
				})}
		},
		Action: func(p focusParams) string { return p.Window.action },
	}, func(ctx context.Context, s windows, p focusParams, act func(focusParams) string) error {
		if p.Window.window == nil {
			return anywhere(ctx, s, p, act)
		}
		return s.DispatchTo(ctx, p.Window.window, func(*wmipc.WindowID) string { return act(p) })
	})
	declared.Subject = func(ctx context.Context, s windows, p *focusParams) (string, error) {
		return subjectGiven(ctx, s, p.Window.window)
	}
	return op.New(on, declared)
}

func closeWindow(on op.Service[windows]) op.Operation {
	return aimed(on, action.Spec[windowParams]{
		Verb: "close", Public: true,
		Summary: "Ask a window to close",
		Params:  func(p *windowParams) []op.Param { return []op.Param{windowArg(on, &p.Window)} },
		Action: func(p windowParams) string {
			if p.Window == nil {
				return "kill"
			}
			return action.With("closewindow", action.Window(p.Window))
		},
	}, to)
}

func minimize(on op.Service[windows]) op.Operation {
	return aimed(on, action.Spec[windowParams]{
		Verb: "minimize", Public: true,
		Summary: "Hide a window with its dialogs",
		Params:  func(p *windowParams) []op.Param { return []op.Param{windowArg(on, &p.Window)} },
		Action:  func(p windowParams) string { return action.With("minimize", action.Window(p.Window)) },
	}, to)
}

func restore(on op.Service[windows]) op.Operation {
	declared := action.SpecOf(action.Spec[windowParams]{
		Verb: "restore", Public: true,
		Summary: "Bring a minimized window back and focus it",
		Params: func(p *windowParams) []op.Param {
			return []op.Param{op.OptionalArg("window", &p.Window, "The ID of the window, the one minimized last when left out").Completing(minimized(on))}
		},
		Action: func(p windowParams) string { return action.With("restore", action.Window(p.Window)) },
	}, func(ctx context.Context, s windows, p windowParams, act func(windowParams) string) error {
		if p.Window == nil {
			return anywhere(ctx, s, p, act)
		}
		return to(ctx, s, p, act)
	})
	declared.Subject = func(ctx context.Context, s windows, p *windowParams) (string, error) {
		return subjectGiven(ctx, s, p.Window)
	}
	return op.New(on, declared)
}

func minimized(on op.Service[windows]) func(context.Context) ([]op.Candidate, error) {
	return named.Completing(on, func(ctx context.Context, s windows) ([]wmipc.Window, error) {
		all, err := s.Windows(ctx)
		return slices.DeleteFunc(all, func(w wmipc.Window) bool { return !w.Minimized }), err
	}, action.WindowCandidate)
}

type summonParams struct{ App, Command string }

func summon(on op.Service[windows]) op.Operation {
	return action.Through(on, action.Spec[summonParams]{
		Verb: "summon", Effect: op.Destructive,
		Summary:  "Bring an app's window here and focus it, or start the app",
		Examples: []op.Example{{Args: `'^foot$' foot`, Does: "bring a terminal to this workspace, or open one"}},
		Params: func(p *summonParams) []op.Param {
			return []op.Param{
				op.Arg("app", &p.App, "A regular expression without spaces that the app ID matches"),
				op.Arg("command", &p.Command, "The shell command to run when there is no such window"),
			}
		},
		Action: func(p summonParams) string { return action.With("summon", p.App, p.Command) },
	}, anywhere)
}

type workspaceParams struct {
	windowParams

	Workspace string
	Follow    bool
}

func moveToWorkspace(on op.Service[windows]) op.Operation {
	return at(on, action.Spec[workspaceParams]{
		Verb: "move-to-workspace", Public: true,
		Summary: "Move a window to a workspace",
		Help:    action.WorkspaceHelp,
		Examples: []op.Example{
			{Args: "3", Does: "send the window to workspace 3"},
			{Args: "empty --follow", Does: "take it to a new workspace"},
		},
		Params: func(p *workspaceParams) []op.Param {
			return []op.Param{
				op.Arg("workspace", &p.Workspace, "The workspace").Completing(action.Workspaces(on)),
				op.Flag("follow", &p.Follow, "Show that workspace, with the window focused").Short('f'),
			}
		},
		Action: func(p workspaceParams) string {
			return action.With("movetoworkspace", p.Workspace, action.If(p.Follow, "follow"))
		},
	})
}

type outputParams struct {
	windowParams

	Output string
}

func moveToOutput(on op.Service[windows]) op.Operation {
	return at(on, action.Spec[outputParams]{
		Verb: "move-to-output", Public: true,
		Summary: "Move a window to an output and focus it there",
		Params: func(p *outputParams) []op.Param {
			return []op.Param{action.TowardOutput(on, "output", &p.Output, "The output")}
		},
		Action: func(p outputParams) string { return action.With("movetooutput", p.Output) },
	})
}

type scratchpadParams struct {
	windowParams

	Scratchpad string
}

func moveToScratchpad(on op.Service[windows]) op.Operation {
	return at(on, action.Spec[scratchpadParams]{
		Verb: "move-to-scratchpad", Public: true,
		Summary: "Move a window into a scratchpad",
		Params: func(p *scratchpadParams) []op.Param {
			return []op.Param{op.Arg("scratchpad", &p.Scratchpad, "The name of the scratchpad").Completing(action.Scratchpads(on))}
		},
		Action: func(p scratchpadParams) string { return action.With("movetoscratchpad", p.Scratchpad) },
	})
}
