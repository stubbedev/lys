package clientbus

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"

	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailto"
)

const lookupTimeout = 30 * time.Second

type Incoming struct {
	Name string
	Type string
	Data *os.File
}

type Composition struct {
	To    []mailapi.Address
	Body  string
	Files []Incoming
}

type Host interface {
	Envelope(ctx context.Context, id int64) (mailapi.Envelope, error)
	Show(env mailapi.Envelope, token string)
	Gone(token string)
	Compose(c Composition, token string) error
	Answer(how mailapi.Answer, env mailapi.Envelope, token string)
}

type methods struct{ host Host }

func Serve(conn *dbus.Conn, host Host) (func(), error) {
	release, err := dbusx.Serve(conn, dbusx.Service{Name: mailapi.AppBusName, Path: mailapi.AppPath, Interface: mailapi.AppInterface, Methods: methods{host: host}})
	if err != nil {
		return nil, fmt.Errorf("serve %s: %w", mailapi.AppBusName, err)
	}
	return release, nil
}

func addresses(to []string) ([]mailapi.Address, *dbus.Error) {
	if len(to) > mailto.MaxAddrs {
		return nil, dbusx.InvalidArgs(fmt.Sprintf("%d addresses: want at most %d", len(to), mailto.MaxAddrs))
	}
	list := make([]mailapi.Address, 0, len(to))
	for _, s := range to {
		addrs, err := mailto.Addresses(s)
		if err != nil || len(addrs) != 1 {
			return nil, dbusx.InvalidArgs(fmt.Sprintf("compose to %q: want one address", s))
		}
		list = append(list, addrs[0])
	}
	return list, nil
}

func (m methods) Compose(to []string, files []mailapi.File, token string) *dbus.Error {
	return m.compose(to, "", files, token)
}

func (m methods) ComposeWithBody(to []string, body string, files []mailapi.File, token string) *dbus.Error {
	return m.compose(to, body, files, token)
}

func (m methods) compose(to []string, body string, files []mailapi.File, token string) *dbus.Error {
	received, err := mailapi.Receive(files)
	if err != nil {
		return dbusx.InvalidArgs(err.Error())
	}
	defer received.Close()
	list, derr := addresses(to)
	if derr != nil {
		return derr
	}
	if len(files) > mailapi.MaxFiles {
		return dbusx.InvalidArgs(fmt.Sprintf("%d files: want at most %d", len(files), mailapi.MaxFiles))
	}
	incoming := make([]Incoming, len(files))
	for i, f := range files {
		incoming[i] = Incoming{Name: f.Name, Type: f.Type, Data: received[i]}
	}
	if err := m.host.Compose(Composition{To: list, Body: body, Files: incoming}, token); err != nil {
		return dbusx.Failed(fmt.Sprintf("compose to %q with %d files: %v", to, len(files), err))
	}
	return nil
}

func (m methods) envelope(id int64, token string) (mailapi.Envelope, *dbus.Error) {
	ctx, cancel := context.WithTimeout(context.Background(), lookupTimeout)
	defer cancel()
	env, err := m.host.Envelope(ctx, id)
	if mailapi.NoSuchMessage(err) {
		m.host.Gone(token)
		return mailapi.Envelope{}, dbus.NewError(mailapi.ErrNoSuchMessage, []any{fmt.Sprintf("message %d is no longer there", id)})
	}
	if err != nil {
		return mailapi.Envelope{}, dbusx.Failed(fmt.Sprintf("look up message %d: %v", id, err))
	}
	return env, nil
}

func (m methods) Open(id int64, token string) *dbus.Error {
	env, derr := m.envelope(id, token)
	if derr != nil {
		return derr
	}
	m.host.Show(env, token)
	return nil
}

func (m methods) answer(how mailapi.Answer, id int64, token string) *dbus.Error {
	env, derr := m.envelope(id, token)
	if derr != nil {
		return derr
	}
	m.host.Answer(how, env, token)
	return nil
}

func (m methods) Reply(id int64, token string) *dbus.Error {
	return m.answer(mailapi.AnswerReply, id, token)
}

func (m methods) ReplyAll(id int64, token string) *dbus.Error {
	return m.answer(mailapi.AnswerReplyAll, id, token)
}

func (m methods) Forward(id int64, token string) *dbus.Error {
	return m.answer(mailapi.AnswerForward, id, token)
}
