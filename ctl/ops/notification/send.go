package notification

import (
	"bytes"
	"cmp"
	"context"
	"strings"
	"time"

	"github.com/stubbedev/lys/ctl/identity"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/service/notifications/notifymodel"
	"github.com/stubbedev/lys/lib/desktopnotify"
	"github.com/stubbedev/lys/lib/fdnotify"
)

// Urgency is how much a notification matters.
type Urgency string

// The urgencies.
const (
	Low      Urgency = "low"
	Normal   Urgency = "normal"
	Critical Urgency = "critical"
)

// Values is every urgency.
func (Urgency) Values() []string { return []string{string(Low), string(Normal), string(Critical)} }

func (u Urgency) sent() fdnotify.Urgency {
	switch u {
	case Low:
		return fdnotify.UrgencyLow
	case Critical:
		return fdnotify.UrgencyCritical
	default:
		return fdnotify.UrgencyNormal
	}
}

// Icon is the name of a themed icon, or the absolute path of an image.
type Icon string

// UnmarshalText reads a name, or a path when there is a slash in it.
func (i *Icon) UnmarshalText(text []byte) error {
	if !bytes.ContainsRune(text, '/') {
		*i = Icon(text)
		return nil
	}
	var file op.File
	if err := file.UnmarshalText(text); err != nil {
		return err
	}
	*i = Icon(file)
	return nil
}

// UnmarshalText reads a button as KEY=LABEL, or as a label that is its own
// key.
func (a *Action) UnmarshalText(text []byte) error {
	key, label, both := strings.Cut(string(text), "=")
	if !both {
		label = key
	}
	if key == "" || label == "" {
		return locale.Fail("notification-error-action")
	}
	*a = Action{Key: key, Label: label}
	return nil
}

// notice is what a notification to send says.
type notice struct {
	Summary string
	Body    string
	App     string
	Icon    Icon
	Urgency Urgency
	Timeout *time.Duration
}

func (p *notice) params(timeoutHelp locale.Text) []op.Param {
	p.Urgency = Normal
	return []op.Param{
		op.Arg("summary", &p.Summary, locale.Key("notification-param-summary")),
		op.OptionalArg("body", &p.Body, locale.Key("notification-param-body")),
		op.Flag("app", &p.App, locale.Key("notification-param-app")).Short('a'),
		op.Flag("icon", &p.Icon, locale.Key("notification-param-icon")).Short('i'),
		op.Flag("urgency", &p.Urgency, locale.Key("notification-param-urgency")).Short('u'),
		op.Flag("timeout", &p.Timeout, timeoutHelp).Short('t'),
	}
}

// question is p as a notification to post. Without a timeout it stays up
// as long as whenUnset says.
func (p notice) question(ctx context.Context, whenUnset time.Duration) (desktopnotify.Question, error) {
	timeout := whenUnset
	if p.Timeout != nil {
		if timeout = *p.Timeout; timeout <= 0 {
			return desktopnotify.Question{}, op.Fail(op.Misused, "notification-error-timeout", locale.Str("timeout", timeout.String()))
		}
	}
	client, _ := op.ClientOf(ctx)
	return desktopnotify.Question{
		AppName: cmp.Or(p.App, client, identity.Name), Summary: p.Summary, Body: p.Body, Icon: string(p.Icon), Urgency: p.Urgency.sent(),
		Timeout: timeout,
	}, nil
}

// Created is a notification that was sent.
type Created struct {
	ID uint32 `json:"id"`
}

func (c Created) view() op.Document { return op.Answer(op.Count(c.ID)) }

const byTheDaemon time.Duration = 0

func create(on op.Service[notifications]) op.Operation {
	return op.New(on, op.Spec[notifications, notice, Created]{
		Verb: "create", Effect: op.Write,
		Summary: locale.Key("notification-create"),
		Help:    locale.Key("notification-create-help"),
		Examples: []op.Example{
			{Args: `"Backup done" "42 files"`, Does: locale.Key("notification-create-example-1")},
			{Args: `"Disk full" --urgency critical --icon ld-hard-drive-symbolic`, Does: locale.Key("notification-create-example-2")},
		},
		Params: func(p *notice) []op.Param {
			return p.params(locale.Key("notification-create-timeout"))
		},
		Run: func(ctx context.Context, n notifications, p notice) (Created, error) {
			q, err := p.question(ctx, byTheDaemon)
			if err != nil {
				return Created{}, err
			}
			id, err := n.Offer(ctx, q)
			return Created{ID: id}, err
		},
		View: Created.view,
	})
}

// Answer is the button that was pressed.
type Answer struct {
	ID     uint32 `json:"id"`
	Action string `json:"action"`
}

func (a Answer) view() op.Document { return op.Answer(op.Text(a.Action)) }

type askParams struct {
	notice

	Actions []Action
}

const untilAnswered time.Duration = -1

func ask(on op.Service[notifications]) op.Operation {
	return op.New(on, op.Spec[notifications, askParams, Answer]{
		Verb: "ask", Effect: op.Write, WaitsForUser: true,
		Summary: locale.Key("notification-ask"),
		Help:    locale.Say("notification-ask-help", locale.Int("status", int(op.Refused)), locale.Str("default", notifymodel.DefaultActionID)),
		Examples: []op.Example{
			{Args: `"Restart now?" --action yes=Restart --action no=Later`, Does: locale.Key("notification-ask-example-1")},
			{Args: `"Tea is ready" --action Thanks --timeout 1m`, Does: locale.Key("notification-ask-example-2")},
		},
		Params: func(p *askParams) []op.Param {
			return append(p.params(locale.Key("notification-ask-timeout")),
				op.Flag("action", &p.Actions, locale.Key("notification-ask-action")))
		},
		Run:  askUser,
		View: Answer.view,
	})
}

func askUser(ctx context.Context, n notifications, p askParams) (Answer, error) {
	if len(p.Actions) == 0 {
		return Answer{}, op.Fail(op.Misused, "notification-error-no-action")
	}
	q, err := p.question(ctx, untilAnswered)
	if err != nil {
		return Answer{}, err
	}
	for _, a := range p.Actions {
		q.Actions = append(q.Actions, desktopnotify.Action(a))
	}
	waiting := ctx
	if q.Timeout > 0 {
		var cancel context.CancelFunc
		waiting, cancel = context.WithTimeout(ctx, q.Timeout)
		defer cancel()
	}
	answer, err := n.AskWhile(waiting, q)
	if err = cmp.Or(err, ctx.Err()); err != nil {
		return Answer{}, err
	}
	if !answer.Pressed {
		return Answer{}, op.Fail(op.Refused, "notification-error-unanswered")
	}
	return Answer{ID: answer.ID, Action: answer.Key}, nil
}
