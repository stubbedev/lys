// Package wm is the operations on lys-wm itself: its config, its state
// beyond the windows and outputs, and every action by its name.
package wm

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/action"
	"github.com/stubbedev/lys/ctl/ops/internal/switched"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
)

// Noun is `lysctl wm`.
func Noun() op.Noun { return noun(onSocket()) }

func noun(on op.Service[compositor]) op.Noun {
	on = op.Within(on, func(c compositor, limits op.Limits) compositor { return limited{compositor: c, limits: limits} })
	return op.Noun{
		Name:    "wm",
		Area:    op.Compositor,
		Summary: "The compositor lys-wm: its config, its binds and its actions",
		Declare: func() []op.Operation {
			return []op.Operation{
				status(on), binary(on),
				reload(on), problems(on), dismissNotice(on),
				dispatch(on), watch(on), binds(on), submap(on), layers(on),
				overview(on), showDesktop(on), cast(on), stopCast(on),
				upgrade(on), exit(on),
			}
		},
	}
}

// Status is the state of lys-wm. Protocol is the version of its IPC
// protocol, and Problems how many the last load of the config found.
type Status struct {
	Binary        string           `json:"binary"`
	Protocol      int              `json:"protocol"`
	Problems      int              `json:"problems"`
	Submap        string           `json:"submap"`
	Overview      bool             `json:"overview"`
	ReducedMotion bool             `json:"reduced_motion"`
	Cast          wmipc.CastTarget `json:"cast"`
}

var statusFields = op.Fields[Status]{
	{Label: "Binary", Value: func(s Status) op.Value { return op.Text(s.Binary) }},
	{Label: "Protocol", Value: func(s Status) op.Value { return op.Count(s.Protocol) }},
	{Label: "Config problems", Value: func(s Status) op.Value {
		if s.Problems > 0 {
			return op.Count(s.Problems).In(op.Warn)
		}
		return op.Text("none").In(op.Muted)
	}},
	{Label: "Submap", Value: func(s Status) op.Value { return op.Text(s.Submap) }},
	{Label: "Overview", Value: func(s Status) op.Value { return switched.Value(s.Overview) }},
	{Label: "Reduced motion", Value: func(s Status) op.Value { return switched.Value(s.ReducedMotion) }},
	{Label: "Dynamic screencast", Value: func(s Status) op.Value { return castValue(s.Cast) }},
}

func status(on op.Service[compositor]) op.Operation {
	return op.New(on, op.Spec[compositor, op.None, Status]{
		Verb: "status", Effect: op.Read,
		Summary: "Show the state of the compositor",
		Run:     func(ctx context.Context, s compositor, _ op.None) (Status, error) { return readStatus(ctx, s) },
		View:    statusFields.Record,
	})
}

func readStatus(ctx context.Context, s compositor) (Status, error) {
	var (
		now      Status
		problems wmipc.ConfigProblems
	)
	for _, read := range []func() error{
		func() (err error) { now.Protocol, err = s.Version(ctx); return err },
		func() (err error) { now.Binary, err = s.Binary(ctx); return err },
		func() (err error) { problems, err = s.ConfigProblems(ctx); return err },
		func() (err error) { now.Submap, err = s.Submap(ctx); return err },
		func() (err error) { now.Overview, err = s.Overview(ctx); return err },
		func() (err error) { now.ReducedMotion, err = s.ReducedMotion(ctx); return err },
		func() (err error) { now.Cast, err = s.CastTarget(ctx); return err },
	} {
		if err := read(); err != nil {
			return Status{}, err
		}
	}
	now.Problems = len(problems.Messages)
	return now, nil
}

func binary(on op.Service[compositor]) op.Operation {
	return op.New(on, op.Spec[compositor, op.None, string]{
		Verb: "binary", Effect: op.Read,
		Summary: "Print the path of the lys-wm the session runs",
		Run:     func(ctx context.Context, s compositor, _ op.None) (string, error) { return s.Binary(ctx) },
		View:    func(path string) op.Document { return op.Answer(op.Text(path)) },
	})
}

var problemFields = op.Fields[string]{
	{Label: "Problem", Value: func(message string) op.Value { return op.Text(message) }},
}

func reload(on op.Service[compositor]) op.Operation {
	return op.New(on, op.Spec[compositor, op.None, wmipc.ConfigProblems]{
		Verb: "reload", Effect: op.Write,
		Summary: "Read the config again and list what of it was not applied",
		Help:    "A config that cannot be read is refused, and the running one stays.",
		Run: func(ctx context.Context, s compositor, _ op.None) (wmipc.ConfigProblems, error) {
			return s.Reload(ctx)
		},
		View: func(p wmipc.ConfigProblems) op.Document { return problemFields.Table("", nil)(p.Messages) },
	})
}

func problems(on op.Service[compositor]) op.Operation {
	return op.New(on, op.Spec[compositor, op.None, wmipc.ConfigProblems]{
		Verb: "problems", Effect: op.Read,
		Summary: "List what the last load of the config did not apply",
		Run: func(ctx context.Context, s compositor, _ op.None) (wmipc.ConfigProblems, error) {
			return s.ConfigProblems(ctx)
		},
		View: func(p wmipc.ConfigProblems) op.Document {
			list := problemFields.Table("The config is applied in full.", nil)(p.Messages)
			if p.Rejected {
				return append(op.Answer(op.Text("The config was refused, and the one before it stays.").In(op.Bad)), list...)
			}
			return list
		},
	})
}

func dismissNotice(on op.Service[compositor]) op.Operation {
	return action.New(on, action.Spec[op.None]{
		Verb: "dismiss-notice", Public: true,
		Summary: "Hide the notice on screen about the config or a failed upgrade",
		Action:  func(op.None) string { return "dismissconfignotice" },
	})
}

type dispatchParams struct{ Actions []string }

func dispatch(on op.Service[compositor]) op.Operation {
	return op.New(on, op.Spec[compositor, dispatchParams, op.None]{
		Verb: "dispatch", Effect: op.Destructive,
		Summary: "Run actions by their names, as a keybind does",
		Help:    "Each ACTION is one action with its arguments, quoted. They run in order and at once, and stop at the first that fails. https://stubbedev.github.io/lys/wm/actions lists them; most have a command of their own under window, workspace, output and input.",
		Examples: []op.Example{
			{Args: `"exec foot"`, Does: "start a terminal from the compositor"},
			{Args: `"workspace 3" "exec foot"`, Does: "start one on workspace 3"},
			{Args: `"debug damage on"`, Does: "show what each frame draws anew"},
		},
		Params: func(p *dispatchParams) []op.Param {
			return []op.Param{op.Arg("action", &p.Actions, "The name of an action, then its arguments")}
		},
		Run: func(ctx context.Context, s compositor, p dispatchParams) (op.None, error) {
			return op.None{}, s.Perform(ctx, p.Actions)
		},
		View: op.Done,
	})
}

var bindFields = op.Fields[wmipc.BindDetails]{
	{Label: "Chord", Value: func(b wmipc.BindDetails) op.Value { return op.Text(b.Chord) }},
	{Label: "Submap", Value: func(b wmipc.BindDetails) op.Value { return op.Text(b.Submap) }},
	{Label: "Action", Value: func(b wmipc.BindDetails) op.Value { return op.Text(b.Action) }},
	{Label: "Flags", Value: func(b wmipc.BindDetails) op.Value {
		return op.Text(strings.Join(b.Flags, ", ")).In(op.Muted)
	}},
	{Label: "Description", Value: func(b wmipc.BindDetails) op.Value { return op.Text(b.Description).In(op.Muted) }},
}

func binds(on op.Service[compositor]) op.Operation {
	return op.New(on, op.Spec[compositor, op.None, []wmipc.BindDetails]{
		Verb: "binds", Effect: op.Read,
		Summary: "List the keybinds",
		Run: func(ctx context.Context, s compositor, _ op.None) ([]wmipc.BindDetails, error) {
			return s.BindDetails(ctx)
		},
		View: bindFields.Table("The config binds no key.", nil),
	})
}

// Submap is the binds in force: those of the submap, or the default ones
// for none.
type Submap struct {
	Submap string `json:"submap"`
}

func (m Submap) view() op.Document {
	if m.Submap == "" {
		return op.Document{op.Table{Empty: "The default binds are in force."}}
	}
	return op.Answer(op.Text(m.Submap))
}

type submapParams struct{ Submap *string }

func submap(on op.Service[compositor]) op.Operation {
	return op.New(on, op.Spec[compositor, submapParams, Submap]{
		Verb: "submap", Effect: op.Write, Public: true,
		Summary: "Print or choose the submap whose binds are in force",
		Examples: []op.Example{
			{Args: "resize", Does: "switch to the binds of the submap resize"},
			{Args: wmipc.SubmapReset, Does: "go back to the default binds"},
		},
		Params: func(p *submapParams) []op.Param {
			return []op.Param{op.OptionalArg("submap", &p.Submap, "The name of the submap, or "+wmipc.SubmapReset+" for the default binds")}
		},
		Run: func(ctx context.Context, s compositor, p submapParams) (Submap, error) {
			if p.Submap != nil {
				if err := s.Dispatch(ctx, action.With(wmipc.ActionSubmap, *p.Submap)); err != nil {
					return Submap{}, err
				}
			}
			name, err := s.Submap(ctx)
			return Submap{Submap: name}, err
		},
		View: Submap.view,
	})
}

var layerFields = op.Fields[wmipc.Layer]{
	{Label: "Surface", Value: func(l wmipc.Layer) op.Value { return op.Text(l.Namespace) }},
	{Label: "Layer", Value: func(l wmipc.Layer) op.Value { return op.Text(l.Layer) }},
	{Label: "Output", Value: func(l wmipc.Layer) op.Value { return op.Text(l.Output) }},
	{Label: "Keyboard", Value: func(l wmipc.Layer) op.Value {
		return op.Text(strings.ReplaceAll(string(l.Keyboard), "_", " ")).In(op.Muted)
	}},
}

func layers(on op.Service[compositor]) op.Operation {
	return op.New(on, op.Spec[compositor, op.None, []wmipc.Layer]{
		Verb: "layers", Effect: op.Read, Public: true,
		Summary: "List the bars, panels and wallpapers",
		Run:     func(ctx context.Context, s compositor, _ op.None) ([]wmipc.Layer, error) { return s.Layers(ctx) },
		View:    layerFields.Table("There are no layer surfaces.", nil),
	})
}

// scope is which windows the overview shows.
type scope string

func (scope) Values() []string { return []string{"workspace", "output", "app"} }

type overviewParams struct {
	State *op.Switch
	Of    scope
}

// Overview is whether the overview is open.
type Overview struct {
	Open bool `json:"open"`
}

func overview(on op.Service[compositor]) op.Operation {
	return op.New(on, op.Spec[compositor, overviewParams, Overview]{
		Verb: "overview", Effect: op.Write, Public: true,
		Summary: "Print whether the overview is open, or open and close it",
		Examples: []op.Example{
			{Args: "toggle", Does: "open the overview, or close it"},
			{Args: "on --of app", Does: "show every window of the focused app"},
		},
		Params: func(p *overviewParams) []op.Param {
			p.Of = "workspace"
			return []op.Param{
				switched.Param(&p.State, "Open it, close it, or switch between the two"),
				op.Flag("of", &p.Of, "The windows to show: those of the workspace, the output or the focused app"),
			}
		},
		Run: func(ctx context.Context, s compositor, p overviewParams) (Overview, error) {
			open, err := switched.Change(ctx, p.State, s.Overview, func(ctx context.Context, open bool) error {
				if open {
					return s.Dispatch(ctx, action.With("overview show", string(p.Of)))
				}
				return s.Dispatch(ctx, "overview hide")
			})
			return Overview{Open: open}, err
		},
		View: func(o Overview) op.Document { return op.Answer(switched.Value(o.Open)) },
	})
}

type showDesktopParams struct {
	State op.Switch
	All   bool
}

func showDesktop(on op.Service[compositor]) op.Operation {
	return action.New(on, action.Spec[showDesktopParams]{
		Verb: "show-desktop", Public: true,
		Summary: "Slide the windows aside to reach the desktop, or back",
		Params: func(p *showDesktopParams) []op.Param {
			return []op.Param{
				op.Arg("state", &p.State, "Slide them aside, back, or to the other of the two"),
				op.Flag("all", &p.All, "On every output instead of the one under the pointer").Short('a'),
			}
		},
		Action: func(p showDesktopParams) string {
			return action.With("showdesktop", string(p.State), action.If(p.All, "all"))
		},
	})
}

func castValue(t wmipc.CastTarget) op.Value {
	switch t.Kind {
	case wmipc.CastWindow:
		return op.Text("window " + strconv.FormatUint(uint64(t.Window), 10))
	case wmipc.CastOutput:
		return op.Text("output " + t.Output)
	default:
		return op.Text("nothing").In(op.Muted)
	}
}

func cast(on op.Service[compositor]) op.Operation {
	return op.New(on, op.Spec[compositor, op.None, wmipc.CastTarget]{
		Verb: "cast", Effect: op.Read, Public: true,
		Summary: "Print what the dynamic screencasts show",
		Help:    "The cast commands of window and output point them at one.",
		Run: func(ctx context.Context, s compositor, _ op.None) (wmipc.CastTarget, error) {
			return s.CastTarget(ctx)
		},
		View: func(t wmipc.CastTarget) op.Document { return op.Answer(castValue(t)) },
	})
}

func stopCast(on op.Service[compositor]) op.Operation {
	return action.New(on, action.Spec[op.None]{
		Verb: "stop-cast", Public: true,
		Summary: "Show nothing in the dynamic screencasts",
		Action:  func(op.None) string { return "casttarget clear" },
	})
}

type upgradeParams struct {
	Binary op.File
	Notice bool
}

var upgradeFields = op.Fields[wmipc.UpgradeResult]{
	{Label: "Binary", Value: func(r wmipc.UpgradeResult) op.Value { return op.Text(r.Binary) }},
	{Label: "Upgraded", Value: func(r wmipc.UpgradeResult) op.Value {
		if r.Unchanged {
			return op.Text("no, it runs that file already").In(op.Muted)
		}
		return op.Text("yes").In(op.Good)
	}},
	{Label: "Process", Value: func(r wmipc.UpgradeResult) op.Value { return op.Count(r.PID) }},
	{Label: "Clients", Value: func(r wmipc.UpgradeResult) op.Value { return op.Count(r.Clients) }},
	{Label: "Windows", Value: func(r wmipc.UpgradeResult) op.Value { return op.Count(r.Windows) }},
}

func upgrade(on op.Service[compositor]) op.Operation {
	return op.New(on, op.Spec[compositor, upgradeParams, wmipc.UpgradeResult]{
		Verb: "upgrade", Effect: op.Write, Timeout: 2 * wmclient.UpgradeTimeout,
		Summary:  "Move the session to another lys-wm, keeping its windows",
		Help:     "It is refused, and the session stays as it was, when a client cannot be kept.",
		Examples: []op.Example{{Args: `"$(command -v lys-wm)"`, Does: "move to the installed lys-wm"}},
		Params: func(p *upgradeParams) []op.Param {
			return []op.Param{
				op.Arg("binary", &p.Binary, "The path of the new lys-wm"),
				op.Flag("notice", &p.Notice, "Show a refusal or a failure on every output until it is dismissed"),
			}
		},
		Run: func(ctx context.Context, s compositor, p upgradeParams) (wmipc.UpgradeResult, error) {
			return moveTo(ctx, s, wmipc.UpgradeParams{Binary: string(p.Binary), Notice: p.Notice})
		},
		View: upgradeFields.Record,
	})
}

// moveTo tells an upgrade that was refused, which leaves the session as it
// was, from one that failed, whatever code lys-wm gave the failure.
func moveTo(ctx context.Context, s compositor, to wmipc.UpgradeParams) (wmipc.UpgradeResult, error) {
	result, err := s.Upgrade(ctx, to)
	switch {
	case errors.Is(err, wmipc.ErrRefused):
		return result, op.Errorf(op.Failed, "%w", err)
	case err == nil && result.Refused != "":
		return result, op.Errorf(op.Refused, "%s", result.Refused)
	}
	return result, err
}

func exit(on op.Service[compositor]) op.Operation {
	return op.New(on, op.Spec[compositor, op.None, op.None]{
		Verb: "exit", Effect: op.Destructive,
		Summary: "End the session",
		Confirm: func(op.None) string { return "End the session and close every window?" },
		Run: func(ctx context.Context, s compositor, _ op.None) (op.None, error) {
			return op.None{}, s.Dispatch(ctx, "exit")
		},
		View: op.Done,
	})
}
