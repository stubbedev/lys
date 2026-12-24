// Package notification is the operations on the notifications of the
// desktop: those that arrived, and ones to send.
package notification

import (
	"context"
	"errors"
	"iter"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/distinct"
	"github.com/stubbedev/lys/ctl/ops/internal/named"
	"github.com/stubbedev/lys/ctl/ops/internal/switched"
	"github.com/stubbedev/lys/desktop/service/notifications/notifymodel"
	"github.com/stubbedev/lys/desktop/service/notifications/notifypolicy"
	"github.com/stubbedev/lys/shell/service/notificationsipc"
)

// Noun is `lysctl notification`.
func Noun(c *dial.Connections) op.Noun { return noun(onNotifications1(c)) }

func noun(on op.Service[notifications]) op.Noun {
	return op.Noun{
		Name:    "notification",
		Area:    op.Media,
		Summary: locale.Key("notification-summary"),
		Declare: func() []op.Operation {
			return []op.Operation{
				list(on), show(on), status(on), create(on), ask(on),
				invoke(on), dismiss(on), clearAll(on), dnd(on), watch(on), incoming(on),
			}
		},
	}
}

// Action is a button of a notification, or a click on its body.
type Action struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// Notification is a notification of the history.
type Notification struct {
	ID      uint32    `json:"id"`
	Arrived time.Time `json:"arrived"`
	App     string    `json:"app"`
	Summary string    `json:"summary"`
	Body    string    `json:"body"`
	Actions []Action  `json:"actions"`
}

func notificationOf(e notificationsipc.Entry) Notification {
	actions := make([]Action, len(e.Actions))
	for i, a := range e.Actions {
		actions[i] = Action(a)
	}
	return Notification{ID: e.ID, Arrived: e.Arrived, App: e.App, Summary: e.Summary, Body: e.Body, Actions: actions}
}

func (n Notification) candidate() op.Candidate {
	return op.Candidate{Value: strconv.FormatUint(uint64(n.ID), 10), Help: locale.Verbatim(n.App + ": " + n.Summary)}
}

func (n Notification) buttons() string {
	buttons := make([]string, len(n.Actions))
	for i, a := range n.Actions {
		buttons[i] = a.Key + " (" + a.Label + ")"
	}
	return strings.Join(buttons, ", ")
}

func notificationFields() op.Fields[Notification] {
	return op.Fields[Notification]{
		{Label: "ctl-label-id", Value: func(n Notification) op.Value { return op.Count(n.ID) }},
		{Label: "notification-label-arrived", Value: func(n Notification) op.Value { return op.Time(n.Arrived.Local()) }},
		{Label: "ctl-label-app", Value: func(n Notification) op.Value { return op.Text(n.App).In(op.Muted) }},
		{Label: "notification-label-summary", Value: func(n Notification) op.Value { return op.Text(n.Summary) }},
	}
}

func (n Notification) details() op.Document {
	return append(notificationFields(),
		op.Field[Notification]{Label: "notification-label-body", Value: func(n Notification) op.Value { return op.Text(n.Body) }},
		op.Field[Notification]{Label: "notification-label-actions", Value: func(n Notification) op.Value { return op.Text(n.buttons()) }},
	).Record(n)
}

func (n Notification) line() op.Document {
	return op.Answer(op.Count(n.ID), op.Text(n.App).In(op.Muted), op.Text(n.Summary), op.Text(n.Body))
}

type listParams struct {
	Limit uint32
	Match string
}

const defaultLimit = 20

func list(on op.Service[notifications]) op.Operation {
	return op.New(on, op.Spec[notifications, listParams, []Notification]{
		Verb: "list", Effect: op.Read,
		Summary:  locale.Key("notification-list"),
		Help:     locale.Key("notification-list-help"),
		Examples: []op.Example{{Args: "--match invoice -n 5", Does: locale.Key("notification-list-example-1")}},
		Params: func(p *listParams) []op.Param {
			p.Limit = defaultLimit
			return []op.Param{
				op.Flag("limit", &p.Limit, locale.Key("notification-list-limit")).Short('n'),
				op.Flag("match", &p.Match, locale.Key("notification-list-match")).Short('m'),
			}
		},
		Run: func(ctx context.Context, n notifications, p listParams) ([]Notification, error) {
			return newest(ctx, n, p)
		},
		View: notificationFields().Table(locale.Key("notification-list-empty"), nil),
	})
}

// newest is the notifications that p asks for. How many have to be read for
// those with a text is not known, so whole pages are.
func newest(ctx context.Context, n notifications, p listParams) ([]Notification, error) {
	if p.Limit == 0 {
		return nil, nil
	}
	page := uint32(notificationsipc.MaxPage)
	if p.Match == "" {
		page = min(p.Limit, page)
	}
	text := strings.ToLower(p.Match)
	var listed []Notification
	for e, err := range n.History(ctx, int(page)) {
		if err != nil {
			return nil, err
		}
		if !strings.Contains(strings.ToLower(e.App+"\n"+e.Summary+"\n"+e.Body), text) {
			continue
		}
		listed = append(listed, notificationOf(e))
		if len(listed) == int(p.Limit) {
			break
		}
	}
	return listed, nil
}

func find(ctx context.Context, n notifications, id uint32) (Notification, error) {
	for e, err := range n.History(ctx, notificationsipc.MaxPage) {
		if err != nil {
			return Notification{}, err
		}
		if e.ID == id {
			return notificationOf(e), nil
		}
	}
	return Notification{}, locale.Fail("notification-error-no-notification", locale.Str("id", strconv.FormatUint(uint64(id), 10)))
}

const idHelp locale.Key = "notification-param-id"

func completing(on op.Service[notifications]) func(context.Context) ([]op.Candidate, error) {
	return named.Completing(on, func(ctx context.Context, n notifications) ([]Notification, error) {
		return newest(ctx, n, listParams{Limit: defaultLimit})
	}, Notification.candidate)
}

func show(on op.Service[notifications]) op.Operation {
	return op.New(on, op.Spec[notifications, uint32, Notification]{
		Verb: "show", Effect: op.Read,
		Summary: locale.Key("notification-show"),
		Params: func(id *uint32) []op.Param {
			return []op.Param{op.Arg("id", id, idHelp).Completing(completing(on))}
		},
		Run:  find,
		View: Notification.details,
	})
}

type invokeParams struct {
	ID     uint32
	Action string
}

func invoke(on op.Service[notifications]) op.Operation {
	return op.New(on, op.Spec[notifications, invokeParams, op.None]{
		Verb: "invoke", Effect: op.Write,
		Summary:  locale.Key("notification-invoke"),
		Help:     locale.Say("notification-invoke-help", locale.Str("default", notifymodel.DefaultActionID)),
		Examples: []op.Example{{Args: "12 " + notifymodel.DefaultActionID, Does: locale.Key("notification-invoke-example-1")}},
		Params: func(p *invokeParams) []op.Param {
			return []op.Param{
				op.Arg("id", &p.ID, idHelp).Completing(completing(on)),
				op.Arg("action", &p.Action, locale.Key("notification-invoke-action")).Completing(
					named.Completing(on, func(ctx context.Context, n notifications) ([]Action, error) {
						found, err := find(ctx, n, p.ID)
						return found.Actions, err
					}, func(a Action) op.Candidate { return op.Candidate{Value: a.Key, Help: locale.Verbatim(a.Label)} })),
			}
		},
		Run: func(ctx context.Context, n notifications, p invokeParams) (op.None, error) {
			return op.None{}, n.Invoke(ctx, p.ID, p.Action)
		},
		View: op.Done,
	})
}

type dismissParams struct{ IDs []uint32 }

func dismiss(on op.Service[notifications]) op.Operation {
	return op.New(on, op.Spec[notifications, dismissParams, op.None]{
		Verb: "dismiss", Effect: op.Write,
		Summary: locale.Key("notification-dismiss"),
		Params: func(p *dismissParams) []op.Param {
			return []op.Param{op.Arg("id", &p.IDs, idHelp).Completing(completing(on))}
		},
		Run: func(ctx context.Context, n notifications, p dismissParams) (op.None, error) {
			var failures []error
			for _, id := range p.IDs {
				if err := n.Dismiss(ctx, id); err != nil {
					failures = append(failures, err)
				}
			}
			return op.None{}, errors.Join(failures...)
		},
		View: op.Done,
	})
}

func clearAll(on op.Service[notifications]) op.Operation {
	return op.New(on, op.Spec[notifications, op.None, op.None]{
		Verb: "clear", Effect: op.Destructive,
		Summary: locale.Key("notification-clear"),
		Confirm: func(op.None) locale.Text { return locale.Key("notification-clear-confirm") },
		Run: func(ctx context.Context, n notifications, _ op.None) (op.None, error) {
			return op.None{}, n.Clear(ctx)
		},
		View: op.Done,
	})
}

// Status is how much there is to see, and do-not-disturb.
type Status struct {
	Count  uint32 `json:"count"`
	Popups uint32 `json:"popups"`
	DoNotDisturb

	Reason string `json:"reason"`
}

// DoNotDisturb is do-not-disturb and when it ends by itself, nil for not
// at a time known now.
type DoNotDisturb struct {
	On    bool       `json:"dnd"`
	Until *time.Time `json:"until"`
}

func untilOf(until time.Time) *time.Time {
	if until.IsZero() {
		return nil
	}
	return &until
}

func (d DoNotDisturb) until() op.Value {
	if d.Until == nil {
		return op.Value{}
	}
	return op.Time(d.Until.Local())
}

func (d DoNotDisturb) view() op.Document {
	if d.Until == nil {
		return op.Answer(switched.Value(d.On))
	}
	return op.Answer(switched.Value(d.On), op.Message(locale.Key("notification-until")), d.until())
}

func statusOf(s notificationsipc.Status) Status {
	return Status{
		Count: s.Count, Popups: s.Popups, Reason: s.Focus.Reason.String(),
		On: s.Focus.On, Until: untilOf(s.Focus.Until),
	}
}

var statusFields = op.Fields[Status]{
	{Label: "notification-label-notifications", Value: func(s Status) op.Value { return op.Count(s.Count) }},
	{Label: "notification-label-on-screen", Value: func(s Status) op.Value { return op.Count(s.Popups) }},
	{Label: "notification-label-dnd", Value: func(s Status) op.Value { return switched.Value(s.On) }},
	{Label: "notification-label-because", Value: func(s Status) op.Value { return op.Text(s.Reason).In(op.Muted) }},
	{Label: "notification-label-until", Value: func(s Status) op.Value { return s.until() }},
}

func status(on op.Service[notifications]) op.Operation {
	return op.New(on, op.Spec[notifications, op.None, Status]{
		Verb: "status", Effect: op.Read,
		Summary: locale.Key("notification-status"),
		Run: func(ctx context.Context, n notifications, _ op.None) (Status, error) {
			now, err := n.Status(ctx)
			return statusOf(now), err
		},
		View: statusFields.Record,
	})
}

type dndParams struct {
	State *op.Switch
	Until *string
}

func dnd(on op.Service[notifications]) op.Operation {
	return op.New(on, op.Spec[notifications, dndParams, DoNotDisturb]{
		Verb: "dnd", Effect: op.Write,
		Summary: locale.Key("notification-dnd"),
		Help:    locale.Key("notification-dnd-help"),
		Examples: []op.Example{
			{Args: "toggle", Does: locale.Key("notification-dnd-example-1")},
			{Args: "--until 17:30", Does: locale.Key("notification-dnd-example-2")},
			{Args: "--until 45m", Does: locale.Key("notification-dnd-example-3")},
		},
		Params: func(p *dndParams) []op.Param {
			return []op.Param{
				switched.Param(&p.State, locale.Key("notification-dnd-state")),
				op.Flag("until", &p.Until, locale.Key("notification-dnd-until")).Short('u'),
			}
		},
		Run:  setDnd,
		View: DoNotDisturb.view,
	})
}

func setDnd(ctx context.Context, n notifications, p dndParams) (DoNotDisturb, error) {
	switch {
	case p.Until != nil:
		if p.State != nil && *p.State != op.On {
			return DoNotDisturb{}, op.Fail(op.Misused, "notification-error-until-state", locale.Str("on", string(op.On)))
		}
		until, err := notifypolicy.ParseUntil(*p.Until, n.Now())
		if err != nil {
			return DoNotDisturb{}, op.Kinded(op.Misused, err)
		}
		return DoNotDisturb{On: true, Until: &until}, n.SetDndUntil(ctx, until)
	case p.State == nil:
		now, err := n.Status(ctx)
		return statusOf(now).DoNotDisturb, err
	case *p.State == op.Toggle:
		on, err := n.ToggleDnd(ctx)
		return DoNotDisturb{On: on}, err
	default:
		on := *p.State == op.On
		return DoNotDisturb{On: on}, n.SetDnd(ctx, on)
	}
}

func watch(on op.Service[notifications]) op.Operation {
	return op.Watch(on, op.WatchSpec[notifications, op.None, Status]{
		Verb:    "watch",
		Summary: locale.Key("notification-watch"),
		Run: func(ctx context.Context, n notifications, _ op.None) iter.Seq2[Status, error] {
			return distinct.Of(n.Follow(ctx), statusOf)
		},
		View: statusFields.Record,
	})
}

func incoming(on op.Service[notifications]) op.Operation {
	return op.Watch(on, op.WatchSpec[notifications, op.None, Notification]{
		Verb:    "incoming",
		Summary: locale.Key("notification-incoming"),
		Help:    locale.Key("notification-incoming-help"),
		Run: func(ctx context.Context, n notifications, _ op.None) iter.Seq2[Notification, error] {
			return func(yield func(Notification, error) bool) {
				for e, err := range n.Incoming(ctx) {
					if !yield(notificationOf(e), err) {
						return
					}
				}
			}
		},
		View: Notification.line,
	})
}
