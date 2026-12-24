package window

import (
	"context"
	"slices"
	"strconv"

	"github.com/stubbedev/lys/ctl/locale"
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

var focusWords = [...]struct {
	word, action string
	help         locale.Key
}{
	{string(action.Left), "focus left", "window-focus-left"},
	{string(action.Right), "focus right", "window-focus-right"},
	{string(action.Up), "focus up", "window-focus-up"},
	{string(action.Down), "focus down", "window-focus-down"},
	{"last", "focuslast", "window-focus-last"},
	{"urgent", "focusurgent", "window-focus-urgent"},
	{"floating", "focusfloating on", "window-focus-floating"},
	{"tiled", "focusfloating off", "window-focus-tiled"},
	{"parent", "focusparent", "window-focus-parent"},
	{"child", "focuschild", "window-focus-child"},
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
	return locale.Fail("window-error-not-target", locale.Str("value", strconv.Quote(s)))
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
		Summary: locale.Key("window-focus"),
		Help:    locale.Key("window-focus-help"),
		Examples: []op.Example{
			{Args: "7", Does: locale.Key("window-focus-example-1")},
			{Args: "left", Does: locale.Key("window-focus-example-2")},
			{Args: "last", Does: locale.Key("window-focus-example-3")},
		},
		Params: func(p *focusParams) []op.Param {
			ids := action.Windows(on)
			return []op.Param{op.Arg("window", &p.Window, locale.Key("window-focus-window")).Completing(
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
	declared.Subject = func(ctx context.Context, s windows, p *focusParams) (locale.Text, error) {
		return subjectGiven(ctx, s, p.Window.window)
	}
	return op.New(on, declared)
}

func closeWindow(on op.Service[windows]) op.Operation {
	return aimed(on, action.Spec[windowParams]{
		Verb: "close", Public: true,
		Summary: locale.Key("window-close"),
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
		Summary: locale.Key("window-minimize"),
		Params:  func(p *windowParams) []op.Param { return []op.Param{windowArg(on, &p.Window)} },
		Action:  func(p windowParams) string { return action.With("minimize", action.Window(p.Window)) },
	}, to)
}

func restore(on op.Service[windows]) op.Operation {
	declared := action.SpecOf(action.Spec[windowParams]{
		Verb: "restore", Public: true,
		Summary: locale.Key("window-restore"),
		Params: func(p *windowParams) []op.Param {
			return []op.Param{op.OptionalArg("window", &p.Window, locale.Key("window-restore-window")).Completing(minimized(on))}
		},
		Action: func(p windowParams) string { return action.With("restore", action.Window(p.Window)) },
	}, func(ctx context.Context, s windows, p windowParams, act func(windowParams) string) error {
		if p.Window == nil {
			return anywhere(ctx, s, p, act)
		}
		return to(ctx, s, p, act)
	})
	declared.Subject = func(ctx context.Context, s windows, p *windowParams) (locale.Text, error) {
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
		Summary:  locale.Key("window-summon"),
		Examples: []op.Example{{Args: `'^foot$' foot`, Does: locale.Key("window-summon-example-1")}},
		Params: func(p *summonParams) []op.Param {
			return []op.Param{
				op.Arg("app", &p.App, locale.Key("window-summon-app")),
				op.Arg("command", &p.Command, locale.Key("window-summon-command")),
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
		Summary: locale.Key("window-move-to-workspace"),
		Help:    locale.Key("window-move-to-workspace-help"),
		Examples: []op.Example{
			{Args: "3", Does: locale.Key("window-move-to-workspace-example-1")},
			{Args: "empty --follow", Does: locale.Key("window-move-to-workspace-example-2")},
		},
		Params: func(p *workspaceParams) []op.Param {
			return []op.Param{
				op.Arg("workspace", &p.Workspace, locale.Key("window-param-workspace")).Completing(action.Workspaces(on)),
				op.Flag("follow", &p.Follow, locale.Key("window-move-to-workspace-follow")).Short('f'),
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
		Summary: locale.Key("window-move-to-output"),
		Params: func(p *outputParams) []op.Param {
			return []op.Param{action.TowardOutput(on, "output", &p.Output, locale.Key("window-move-to-output-output"))}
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
		Summary: locale.Key("window-move-to-scratchpad"),
		Params: func(p *scratchpadParams) []op.Param {
			return []op.Param{op.Arg("scratchpad", &p.Scratchpad, locale.Key("window-param-scratchpad")).Completing(action.Scratchpads(on))}
		},
		Action: func(p scratchpadParams) string { return action.With("movetoscratchpad", p.Scratchpad) },
	})
}
