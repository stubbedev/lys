package mailapi

import (
	"context"
	"fmt"

	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

const (
	AppID        = "dev.stubbe.lys.mail"
	AppBusName   = "dev.stubbe.lys.MailClient1"
	AppPath      = dbus.ObjectPath("/dev/stubbe/lys/MailClient1")
	AppInterface = "dev.stubbe.lys.MailClient1"
)

type Answer uint8

const (
	AnswerReply Answer = iota
	AnswerReplyAll
	AnswerForward
)

var Answers = [...]Answer{AnswerReply, AnswerReplyAll, AnswerForward}

var answerMethods = [len(Answers)]string{AnswerReply: "Reply", AnswerReplyAll: "ReplyAll", AnswerForward: "Forward"}

func (a Answer) Method() string { return answerMethods[a] }

type App struct{ obj dbus.BusObject }

func NewApp(conn *dbus.Conn) App {
	return App{obj: conn.Object(AppBusName, AppPath)}
}

func (a App) Compose(ctx context.Context, to []string, files []File, token string) error {
	if files == nil {
		files = []File{}
	}
	if err := a.obj.CallWithContext(ctx, AppInterface+".Compose", 0, to, files, token).Err; err != nil {
		return fmt.Errorf("%s: compose to %q with %d files: %w", AppBusName, to, len(files), err)
	}
	return nil
}

func (a App) ComposeWithBody(ctx context.Context, to []string, body string, files []File, token string) error {
	if files == nil {
		files = []File{}
	}
	if err := a.obj.CallWithContext(ctx, AppInterface+".ComposeWithBody", 0, to, body, files, token).Err; err != nil {
		return fmt.Errorf("%s: compose to %q with %d files: %w", AppBusName, to, len(files), err)
	}
	return nil
}

func (a App) Open(ctx context.Context, id int64, token string) error {
	if err := a.obj.CallWithContext(ctx, AppInterface+".Open", 0, id, token).Err; err != nil {
		return fmt.Errorf("%s: open message %d: %w", AppBusName, id, err)
	}
	return nil
}

func (a App) Answer(ctx context.Context, how Answer, id int64, token string) error {
	if err := a.obj.CallWithContext(ctx, AppInterface+"."+how.Method(), 0, id, token).Err; err != nil {
		return fmt.Errorf("%s: %s message %d: %w", AppBusName, how.Method(), id, err)
	}
	return nil
}
