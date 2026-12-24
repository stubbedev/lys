// Package wm is the operations on lys-wm itself: its config, its state
// beyond the windows and outputs, and every action by its name.
package wm

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/ctl/locale"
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
		Summary: locale.Key("wm-summary"),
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
	{Label: "wm-label-binary", Value: func(s Status) op.Value { return op.Text(s.Binary) }},
	{Label: "wm-label-protocol", Value: func(s Status) op.Value { return op.Count(s.Protocol) }},
	{Label: "wm-label-config-problems", Value: func(s Status) op.Value {
		if s.Problems > 0 {
			return op.Count(s.Problems).In(op.Warn)
		}
		return op.Message(locale.Key("wm-none")).In(op.Muted)
	}},
	{Label: "wm-label-submap", Value: func(s Status) op.Value { return op.Text(s.Submap) }},
	{Label: "wm-label-overview", Value: func(s Status) op.Value { return switched.Value(s.Overview) }},
	{Label: "wm-label-reduced-motion", Value: func(s Status) op.Value { return switched.Value(s.ReducedMotion) }},
	{Label: "wm-label-cast", Value: func(s Status) op.Value { return castValue(s.Cast) }},
}

func status(on op.Service[compositor]) op.Operation {
	return op.New(on, op.Spec[compositor, op.None, Status]{
		Verb: "status", Effect: op.Read,
		Summary: locale.Key("wm-status"),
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
		Summary: locale.Key("wm-binary"),
		Run:     func(ctx context.Context, s compositor, _ op.None) (string, error) { return s.Binary(ctx) },
		View:    func(path string) op.Document { return op.Answer(op.Text(path)) },
	})
}

var problemFields = op.Fields[string]{
	{Label: "wm-label-problem", Value: func(message string) op.Value { return op.Text(message) }},
}

func reload(on op.Service[compositor]) op.Operation {
	return op.New(on, op.Spec[compositor, op.None, wmipc.ConfigProblems]{
		Verb: "reload", Effect: op.Write,
		Summary: locale.Key("wm-reload"),
		Help:    locale.Key("wm-reload-help"),
		Run: func(ctx context.Context, s compositor, _ op.None) (wmipc.ConfigProblems, error) {
			return s.Reload(ctx)
		},
		View: func(p wmipc.ConfigProblems) op.Document { return problemFields.Table(nil, nil)(p.Messages) },
	})
}

func problems(on op.Service[compositor]) op.Operation {
	return op.New(on, op.Spec[compositor, op.None, wmipc.ConfigProblems]{
		Verb: "problems", Effect: op.Read,
		Summary: locale.Key("wm-problems"),
		Run: func(ctx context.Context, s compositor, _ op.None) (wmipc.ConfigProblems, error) {
			return s.ConfigProblems(ctx)
		},
		View: func(p wmipc.ConfigProblems) op.Document {
			list := problemFields.Table(locale.Key("wm-problems-empty"), nil)(p.Messages)
			if p.Rejected {
				return append(op.Answer(op.Message(locale.Key("wm-problems-refused")).In(op.Bad)), list...)
			}
			return list
		},
	})
}

func dismissNotice(on op.Service[compositor]) op.Operation {
	return action.New(on, action.Spec[op.None]{
		Verb: "dismiss-notice", Public: true,
		Summary: locale.Key("wm-dismiss-notice"),
		Action:  func(op.None) string { return "dismissconfignotice" },
	})
}

type dispatchParams struct{ Actions []string }

func dispatch(on op.Service[compositor]) op.Operation {
	return op.New(on, op.Spec[compositor, dispatchParams, op.None]{
		Verb: "dispatch", Effect: op.Destructive,
		Summary: locale.Key("wm-dispatch"),
		Help:    locale.Key("wm-dispatch-help"),
		Examples: []op.Example{
			{Args: `"exec foot"`, Does: locale.Key("wm-dispatch-example-1")},
			{Args: `"workspace 3" "exec foot"`, Does: locale.Key("wm-dispatch-example-2")},
			{Args: `"debug damage on"`, Does: locale.Key("wm-dispatch-example-3")},
		},
		Params: func(p *dispatchParams) []op.Param {
			return []op.Param{op.Arg("action", &p.Actions, locale.Key("wm-dispatch-action"))}
		},
		Run: func(ctx context.Context, s compositor, p dispatchParams) (op.None, error) {
			return op.None{}, s.Perform(ctx, p.Actions)
		},
		View: op.Done,
	})
}

var bindFields = op.Fields[wmipc.BindDetails]{
	{Label: "wm-label-chord", Value: func(b wmipc.BindDetails) op.Value { return op.Text(b.Chord) }},
	{Label: "wm-label-submap", Value: func(b wmipc.BindDetails) op.Value { return op.Text(b.Submap) }},
	{Label: "wm-label-action", Value: func(b wmipc.BindDetails) op.Value { return op.Text(b.Action) }},
	{Label: "wm-label-flags", Value: func(b wmipc.BindDetails) op.Value {
		return op.Text(strings.Join(b.Flags, ", ")).In(op.Muted)
	}},
	{Label: "ctl-label-description", Value: func(b wmipc.BindDetails) op.Value { return op.Text(b.Description).In(op.Muted) }},
}

func binds(on op.Service[compositor]) op.Operation {
	return op.New(on, op.Spec[compositor, op.None, []wmipc.BindDetails]{
		Verb: "binds", Effect: op.Read,
		Summary: locale.Key("wm-binds"),
		Run: func(ctx context.Context, s compositor, _ op.None) ([]wmipc.BindDetails, error) {
			return s.BindDetails(ctx)
		},
		View: bindFields.Table(locale.Key("wm-binds-empty"), nil),
	})
}

// Submap is the binds in force: those of the submap, or the default ones
// for none.
type Submap struct {
	Submap string `json:"submap"`
}

func (m Submap) view() op.Document {
	if m.Submap == "" {
		return op.Document{op.Table{Empty: locale.Key("wm-submap-default")}}
	}
	return op.Answer(op.Text(m.Submap))
}

type submapParams struct{ Submap *string }

func submap(on op.Service[compositor]) op.Operation {
	return op.New(on, op.Spec[compositor, submapParams, Submap]{
		Verb: "submap", Effect: op.Write, Public: true,
		Summary: locale.Key("wm-submap"),
		Examples: []op.Example{
			{Args: "resize", Does: locale.Key("wm-submap-example-1")},
			{Args: wmipc.SubmapReset, Does: locale.Key("wm-submap-example-2")},
		},
		Params: func(p *submapParams) []op.Param {
			return []op.Param{op.OptionalArg("submap", &p.Submap, locale.Say("wm-submap-submap", locale.Str("reset", wmipc.SubmapReset)))}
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
	{Label: "wm-label-surface", Value: func(l wmipc.Layer) op.Value { return op.Text(l.Namespace) }},
	{Label: "wm-label-layer", Value: func(l wmipc.Layer) op.Value { return op.Text(l.Layer) }},
	{Label: "ctl-label-output", Value: func(l wmipc.Layer) op.Value { return op.Text(l.Output) }},
	{Label: "wm-label-keyboard", Value: func(l wmipc.Layer) op.Value {
		return op.Text(strings.ReplaceAll(string(l.Keyboard), "_", " ")).In(op.Muted)
	}},
}

func layers(on op.Service[compositor]) op.Operation {
	return op.New(on, op.Spec[compositor, op.None, []wmipc.Layer]{
		Verb: "layers", Effect: op.Read, Public: true,
		Summary: locale.Key("wm-layers"),
		Run:     func(ctx context.Context, s compositor, _ op.None) ([]wmipc.Layer, error) { return s.Layers(ctx) },
		View:    layerFields.Table(locale.Key("wm-layers-empty"), nil),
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
		Summary: locale.Key("wm-overview"),
		Examples: []op.Example{
			{Args: "toggle", Does: locale.Key("wm-overview-example-1")},
			{Args: "on --of app", Does: locale.Key("wm-overview-example-2")},
		},
		Params: func(p *overviewParams) []op.Param {
			p.Of = "workspace"
			return []op.Param{
				switched.Param(&p.State, locale.Key("wm-overview-state")),
				op.Flag("of", &p.Of, locale.Key("wm-overview-of")),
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
		Summary: locale.Key("wm-show-desktop"),
		Params: func(p *showDesktopParams) []op.Param {
			return []op.Param{
				op.Arg("state", &p.State, locale.Key("wm-show-desktop-state")),
				op.Flag("all", &p.All, locale.Key("wm-show-desktop-all")).Short('a'),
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
		return op.Message(locale.Say("wm-cast-window", locale.Str("window", strconv.FormatUint(uint64(t.Window), 10))))
	case wmipc.CastOutput:
		return op.Message(locale.Say("wm-cast-output", locale.Str("output", t.Output)))
	default:
		return op.Message(locale.Key("wm-cast-nothing")).In(op.Muted)
	}
}

func cast(on op.Service[compositor]) op.Operation {
	return op.New(on, op.Spec[compositor, op.None, wmipc.CastTarget]{
		Verb: "cast", Effect: op.Read, Public: true,
		Summary: locale.Key("wm-cast"),
		Help:    locale.Key("wm-cast-help"),
		Run: func(ctx context.Context, s compositor, _ op.None) (wmipc.CastTarget, error) {
			return s.CastTarget(ctx)
		},
		View: func(t wmipc.CastTarget) op.Document { return op.Answer(castValue(t)) },
	})
}

func stopCast(on op.Service[compositor]) op.Operation {
	return action.New(on, action.Spec[op.None]{
		Verb: "stop-cast", Public: true,
		Summary: locale.Key("wm-stop-cast"),
		Action:  func(op.None) string { return "casttarget clear" },
	})
}

type upgradeParams struct {
	Binary op.File
	Notice bool
}

var upgradeFields = op.Fields[wmipc.UpgradeResult]{
	{Label: "wm-label-binary", Value: func(r wmipc.UpgradeResult) op.Value { return op.Text(r.Binary) }},
	{Label: "wm-label-upgraded", Value: func(r wmipc.UpgradeResult) op.Value {
		if r.Unchanged {
			return op.Message(locale.Key("wm-upgrade-unchanged")).In(op.Muted)
		}
		return op.Message(locale.Key("ctl-yes")).In(op.Good)
	}},
	{Label: "wm-label-process", Value: func(r wmipc.UpgradeResult) op.Value { return op.Count(r.PID) }},
	{Label: "wm-label-clients", Value: func(r wmipc.UpgradeResult) op.Value { return op.Count(r.Clients) }},
	{Label: "wm-label-windows", Value: func(r wmipc.UpgradeResult) op.Value { return op.Count(r.Windows) }},
}

func upgrade(on op.Service[compositor]) op.Operation {
	return op.New(on, op.Spec[compositor, upgradeParams, wmipc.UpgradeResult]{
		Verb: "upgrade", Effect: op.Write, Timeout: 2 * wmclient.UpgradeTimeout,
		Summary:  locale.Key("wm-upgrade"),
		Help:     locale.Key("wm-upgrade-help"),
		Examples: []op.Example{{Args: `"$(command -v lys-wm)"`, Does: locale.Key("wm-upgrade-example-1")}},
		Params: func(p *upgradeParams) []op.Param {
			return []op.Param{
				op.Arg("binary", &p.Binary, locale.Key("wm-upgrade-binary")),
				op.Flag("notice", &p.Notice, locale.Key("wm-upgrade-notice")),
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
		return result, op.Kinded(op.Failed, err)
	case err == nil && result.Refused != "":
		return result, op.Kinded(op.Refused, &locale.Error{Text: locale.Verbatim(result.Refused)})
	}
	return result, err
}

func exit(on op.Service[compositor]) op.Operation {
	return op.New(on, op.Spec[compositor, op.None, op.None]{
		Verb: "exit", Effect: op.Destructive,
		Summary: locale.Key("wm-exit"),
		Confirm: func(op.None) locale.Text { return locale.Key("wm-exit-confirm") },
		Run: func(ctx context.Context, s compositor, _ op.None) (op.None, error) {
			return op.None{}, s.Dispatch(ctx, "exit")
		},
		View: op.Done,
	})
}
