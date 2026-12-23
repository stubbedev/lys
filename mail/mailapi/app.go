package mailapi

import (
	"context"
	"fmt"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

const (
	AppID        = "dev.stubbe.lys.mail"
	AppInterface = "dev.stubbe.lys.MailClient1"
)

var AppAddress = dbusx.Address{Name: AppInterface, Path: "/dev/stubbe/lys/MailClient", Interface: AppInterface, Activatable: true}

type Answer uint8

const (
	AnswerReply Answer = iota
	AnswerReplyAll
	AnswerForward
)

var Answers = [...]Answer{AnswerReply, AnswerReplyAll, AnswerForward}

var answerMethods = [len(Answers)]string{AnswerReply: "Reply", AnswerReplyAll: "ReplyAll", AnswerForward: "Forward"}

func (a Answer) Method() string { return answerMethods[a] }

type App struct{ remote dbusx.Remote }

func NewApp(conn *dbus.Conn) App {
	return App{remote: dbusx.NewRemote(conn, AppAddress)}
}

type NewMessage struct {
	To    []string
	Body  string
	Files []File
}

func (a App) Compose(ctx context.Context, m NewMessage, token string) error {
	if err := a.remote.Call(ctx, "Compose", nil, m.To, m.Body, m.Files, token); err != nil {
		return fmt.Errorf("compose to %q with %d files: %w", m.To, len(m.Files), err)
	}
	return nil
}

func (a App) Open(ctx context.Context, id int64, token string) error {
	if err := a.remote.Call(ctx, "Open", nil, id, token); err != nil {
		return fmt.Errorf("open message %d: %w", id, err)
	}
	return nil
}

func (a App) Answer(ctx context.Context, how Answer, id int64, token string) error {
	if err := a.remote.Call(ctx, how.Method(), nil, id, token); err != nil {
		return fmt.Errorf("%s message %d: %w", how.Method(), id, err)
	}
	return nil
}
