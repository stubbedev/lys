// Package notification is the operations on the notifications of the
// desktop: those that arrived, and ones to send.
package notification

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/ctl/dial"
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
		Summary: "The notifications, and do-not-disturb",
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
	return op.Candidate{Value: strconv.FormatUint(uint64(n.ID), 10), Help: n.App + ": " + n.Summary}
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
		{Label: "ID", Value: func(n Notification) op.Value { return op.Count(n.ID) }},
		{Label: "Arrived", Value: func(n Notification) op.Value { return op.Time(n.Arrived.Local()) }},
		{Label: "App", Value: func(n Notification) op.Value { return op.Text(n.App).In(op.Muted) }},
		{Label: "Summary", Value: func(n Notification) op.Value { return op.Text(n.Summary) }},
	}
}

func (n Notification) details() op.Document {
	return append(notificationFields(),
		op.Field[Notification]{Label: "Body", Value: func(n Notification) op.Value { return op.Text(n.Body) }},
		op.Field[Notification]{Label: "Actions", Value: func(n Notification) op.Value { return op.Text(n.buttons()) }},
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
		Summary:  "List the notifications that arrived, newest first",
		Help:     "One that an app sends as transient shows once, and is not remembered.",
		Examples: []op.Example{{Args: "--match invoice -n 5", Does: "list the last five that mention an invoice"}},
		Params: func(p *listParams) []op.Param {
			p.Limit = defaultLimit
			return []op.Param{
				op.Flag("limit", &p.Limit, "How many notifications to list").Short('n'),
				op.Flag("match", &p.Match, "List only those with this text in their app, summary or body, in any case").Short('m'),
			}
		},
		Run: func(ctx context.Context, n notifications, p listParams) ([]Notification, error) {
			return newest(ctx, n, p)
		},
		View: notificationFields().Table("There are no notifications.", nil),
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
	return Notification{}, fmt.Errorf("there is no notification %d", id)
}

const idHelp = "The ID of a notification, as list shows it"

func completing(on op.Service[notifications]) func(context.Context) ([]op.Candidate, error) {
	return named.Completing(on, func(ctx context.Context, n notifications) ([]Notification, error) {
		return newest(ctx, n, listParams{Limit: defaultLimit})
	}, Notification.candidate)
}

func show(on op.Service[notifications]) op.Operation {
	return op.New(on, op.Spec[notifications, uint32, Notification]{
		Verb: "show", Effect: op.Read,
		Summary: "Show a notification in full, with its actions",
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
		Summary:  "Pick an action of a notification, as a press on its button does",
		Help:     "The app that sent it has to be running still. " + notifymodel.DefaultActionID + " is a click on the notification itself.",
		Examples: []op.Example{{Args: "12 " + notifymodel.DefaultActionID, Does: "open what notification 12 is about"}},
		Params: func(p *invokeParams) []op.Param {
			return []op.Param{
				op.Arg("id", &p.ID, idHelp).Completing(completing(on)),
				op.Arg("action", &p.Action, "The key of the action, as show prints it").Completing(
					named.Completing(on, func(ctx context.Context, n notifications) ([]Action, error) {
						found, err := find(ctx, n, p.ID)
						return found.Actions, err
					}, func(a Action) op.Candidate { return op.Candidate{Value: a.Key, Help: a.Label} })),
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
		Summary: "Close notifications and forget them",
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
		Summary: "Close every notification and forget them",
		Confirm: func(op.None) string { return "Forget every notification for good?" },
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
	return op.Answer(switched.Value(d.On), op.Text("until"), d.until())
}

func statusOf(s notificationsipc.Status) Status {
	return Status{
		Count: s.Count, Popups: s.Popups, Reason: s.Focus.Reason.String(),
		On: s.Focus.On, Until: untilOf(s.Focus.Until),
	}
}

var statusFields = op.Fields[Status]{
	{Label: "Notifications", Value: func(s Status) op.Value { return op.Count(s.Count) }},
	{Label: "On screen", Value: func(s Status) op.Value { return op.Count(s.Popups) }},
	{Label: "Do not disturb", Value: func(s Status) op.Value { return switched.Value(s.On) }},
	{Label: "Because", Value: func(s Status) op.Value { return op.Text(s.Reason).In(op.Muted) }},
	{Label: "Until", Value: func(s Status) op.Value { return s.until() }},
}

func status(on op.Service[notifications]) op.Operation {
	return op.New(on, op.Spec[notifications, op.None, Status]{
		Verb: "status", Effect: op.Read,
		Summary: "Show how many notifications there are, and do-not-disturb",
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
		Summary: "Print, set or toggle do-not-disturb",
		Help:    "While it is on, notifications are remembered without being shown.",
		Examples: []op.Example{
			{Args: "toggle", Does: "turn it on, or off if it is on"},
			{Args: "--until 17:30", Does: "turn it on until half past five"},
			{Args: "--until 45m", Does: "turn it on for 45 minutes"},
		},
		Params: func(p *dndParams) []op.Param {
			return []op.Param{
				switched.Param(&p.State, "Whether to be left alone, instead of printing it"),
				op.Flag("until", &p.Until, "Turn it on until a time of day such as 17:30, or for a while such as 1h").Short('u'),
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
			return DoNotDisturb{}, op.Errorf(op.Misused, "a time to end at turns do-not-disturb on, which goes with no other state than %s", op.On)
		}
		until, err := notifypolicy.ParseUntil(*p.Until, n.Now())
		if err != nil {
			return DoNotDisturb{}, op.Errorf(op.Misused, "%w", err)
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
		Summary: "Print what status shows now, and whenever that changes",
		Run: func(ctx context.Context, n notifications, _ op.None) iter.Seq2[Status, error] {
			return distinct.Of(n.Follow(ctx), statusOf)
		},
		View: statusFields.Record,
	})
}

func incoming(on op.Service[notifications]) op.Operation {
	return op.Watch(on, op.WatchSpec[notifications, op.None, Notification]{
		Verb:    "incoming",
		Summary: "Print each notification that arrives",
		Help:    "One that replaces another is printed as well, under the same ID, but none that an app sends as transient.",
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
