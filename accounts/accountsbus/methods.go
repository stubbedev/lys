package accountsbus

import (
	"context"
	"strings"
	"time"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/provider"
	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// findTimeout is how long an answer that waits for others may take.
const findTimeout = dbusx.AnswerTimeout - 5*time.Second

type methods struct{ s *Service }

func parsed[T any](parse func(string) (T, error), raw string) (T, *dbus.Error) {
	v, err := parse(raw)
	if err != nil {
		return v, dbusx.InvalidArgs(err.Error())
	}
	return v, nil
}

func (m methods) Accounts() ([]accountsapi.Account, *dbus.Error) {
	all, err := m.s.list()
	if err != nil {
		return nil, dbusx.Refuse(err)
	}
	return all, nil
}

func (m methods) Status() ([]accountsapi.Status, *dbus.Error) { return m.s.states(), nil }

func (m methods) Discover(address string) (accountsapi.Found, *dbus.Error) {
	ctx, cancel := context.WithTimeout(m.s.life, findTimeout)
	defer cancel()
	found, err := m.s.Finder.Find(ctx, address)
	return found, dbusx.Refuse(err)
}

func (m methods) Save(a accountsapi.Account, password []byte, from dbus.Sender) *dbus.Error {
	defer clear(password)
	if err := m.s.Gate.Manages(string(from)); err != nil {
		return dbusx.Refuse(err)
	}
	return dbusx.Refuse(m.s.save(a, password))
}

func (m methods) Remove(id string, from dbus.Sender) *dbus.Error {
	if err := m.s.Gate.Manages(string(from)); err != nil {
		return dbusx.Refuse(err)
	}
	return dbusx.Refuse(m.s.remove(accountsapi.ID(id)))
}

func (m methods) SetPassword(id, own string, password []byte, from dbus.Sender) *dbus.Error {
	defer clear(password)
	if err := m.s.Gate.Manages(string(from)); err != nil {
		return dbusx.Refuse(err)
	}
	var service accountsapi.Service
	if own != "" {
		var derr *dbus.Error
		if service, derr = parsed(accountsapi.ParseService, own); derr != nil {
			return derr
		}
	}
	if len(password) == 0 {
		return dbusx.InvalidArgs("the password is empty")
	}
	a, err := m.s.find(accountsapi.ID(id))
	if err != nil {
		return dbusx.Refuse(err)
	}
	return dbusx.Refuse(m.s.setPassword(a.ID, service, password))
}

func (m methods) Password(id, protocol string, from dbus.Sender) ([]byte, *dbus.Error) {
	p, derr := parsed(accountsapi.ParseProtocol, protocol)
	if derr != nil {
		return nil, derr
	}
	if err := m.s.Gate.Runs(string(from), p.Service()); err != nil {
		return nil, dbusx.Refuse(err)
	}
	value, err := m.s.password(accountsapi.ID(id), p)
	return value, dbusx.Refuse(err)
}

func (m methods) SignIn(id string, from dbus.Sender) (string, *dbus.Error) {
	if err := m.s.Gate.Manages(string(from)); err != nil {
		return "", dbusx.Refuse(err)
	}
	page, err := m.s.beginSignIn(accountsapi.ID(id))
	return page, dbusx.Refuse(err)
}

func (m methods) Sync(id string, from dbus.Sender) *dbus.Error {
	if err := m.s.Gate.Manages(string(from)); err != nil {
		return dbusx.Refuse(err)
	}
	ctx, cancel := context.WithTimeout(m.s.life, findTimeout)
	defer cancel()
	return dbusx.Refuse(m.s.sync(ctx, accountsapi.ID(id)))
}

func (m methods) Token(id, service string, from dbus.Sender) (accountsapi.Token, *dbus.Error) {
	return m.RefreshToken(id, service, "", from)
}

func (m methods) RefreshToken(id, service, refused string, from dbus.Sender) (accountsapi.Token, *dbus.Error) {
	of, derr := parsed(accountsapi.ParseService, service)
	if derr != nil {
		return accountsapi.Token{}, derr
	}
	if err := m.s.Gate.Runs(string(from), of); err != nil {
		return accountsapi.Token{}, dbusx.Refuse(err)
	}
	token, err := m.s.token(accountsapi.ID(id), of, refused)
	return token, dbusx.Refuse(err)
}

func (m methods) OAuthClients() ([]accountsapi.OAuthClient, *dbus.Error) { return m.s.clients(), nil }

func (m methods) SetOAuthClient(name, id, secret string, from dbus.Sender) *dbus.Error {
	if err := m.s.Gate.Manages(string(from)); err != nil {
		return dbusx.Refuse(err)
	}
	signingIn := m.s.Store.Table.SigningIn()
	if _, ok := signingIn.Lookup(name); !ok {
		return dbusx.InvalidArgs("provider " + name + ": want " + signingIn.NameList())
	}
	id, secret = strings.TrimSpace(id), strings.TrimSpace(secret)
	if id == "" {
		return dbusx.InvalidArgs("the client id is empty")
	}
	return dbusx.Refuse(m.s.setClient(name, provider.Client{ID: id, Secret: secret}))
}

func (m methods) Report(st accountsapi.Status, from dbus.Sender) *dbus.Error {
	if _, derr := parsed(accountsapi.ParseState, string(st.State)); derr != nil {
		return derr
	}
	if _, derr := parsed(accountsapi.ParseService, string(st.Service)); derr != nil {
		return derr
	}
	if err := m.s.Gate.Runs(string(from), st.Service); err != nil {
		return dbusx.Refuse(err)
	}
	return dbusx.Refuse(m.s.report(string(from), st))
}
