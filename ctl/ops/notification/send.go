package notification

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"strings"
	"time"

	"github.com/stubbedev/lys/ctl/identity"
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
		return errors.New("want KEY=LABEL, or a label")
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

func (p *notice) params(timeoutHelp string) []op.Param {
	p.Urgency = Normal
	return []op.Param{
		op.Arg("summary", &p.Summary, "Its title, on one line"),
		op.OptionalArg("body", &p.Body, "What it says below the title"),
		op.Flag("app", &p.App, "The name of the app it comes from, instead of the program that sends it").Short('a'),
		op.Flag("icon", &p.Icon, "The name of an icon, or the path of an image").Short('i'),
		op.Flag("urgency", &p.Urgency, "How much it matters").Short('u'),
		op.Flag("timeout", &p.Timeout, timeoutHelp).Short('t'),
	}
}

// question is p as a notification to post. Without a timeout it stays up
// as long as whenUnset says.
func (p notice) question(ctx context.Context, whenUnset time.Duration) (desktopnotify.Question, error) {
	timeout := whenUnset
	if p.Timeout != nil {
		if timeout = *p.Timeout; timeout <= 0 {
			return desktopnotify.Question{}, op.Errorf(op.Misused, "the timeout %s is not longer than nothing", timeout)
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
		Summary: "Send a notification, and print its ID",
		Help:    "A critical one stays until it is dismissed, and passes do-not-disturb unless the settings keep it back.",
		Examples: []op.Example{
			{Args: `"Backup done" "42 files"`, Does: "tell that a backup is done"},
			{Args: `"Disk full" --urgency critical --icon ld-hard-drive-symbolic`, Does: "warn of a full disk"},
		},
		Params: func(p *notice) []op.Param {
			return p.params("How long it stays, instead of as long as the settings say")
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
		Summary: "Send a notification with buttons, and print the key of the one that is pressed",
		Help:    "A notification that is closed instead, or not answered in time, ends the command with status 4. " + notifymodel.DefaultActionID + " is the key of a click on the notification itself.",
		Examples: []op.Example{
			{Args: `"Restart now?" --action yes=Restart --action no=Later`, Does: "print yes or no"},
			{Args: `"Tea is ready" --action Thanks --timeout 1m`, Does: "wait a minute for a press"},
		},
		Params: func(p *askParams) []op.Param {
			return append(p.params("How long to wait for an answer, instead of until there is one"),
				op.Flag("action", &p.Actions, "A button, as KEY=LABEL or a label alone"))
		},
		Run:  askUser,
		View: Answer.view,
	})
}

func askUser(ctx context.Context, n notifications, p askParams) (Answer, error) {
	if len(p.Actions) == 0 {
		return Answer{}, op.Errorf(op.Misused, "it needs an action, which is a button to press")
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
		return Answer{}, op.Errorf(op.Refused, "nobody pressed a button of the notification")
	}
	return Answer{ID: answer.ID, Action: answer.Key}, nil
}
