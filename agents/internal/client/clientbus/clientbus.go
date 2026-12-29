// Package clientbus serves dev.stubbe.lys.AgentsClient1, by which others have
// the Agents window show a session or a project.
package clientbus

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/agentsapp"
	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

const lookupTimeout = 30 * time.Second

// Host is the window. A token is an activation token, "" for none.
type Host interface {
	// FindSession looks up a session that is to be shown.
	FindSession(ctx context.Context, req agentsapi.FindSession) (agentsapi.Session, error)
	Open(id agentsapi.SessionID, token string)
	// OpenProject shows the project in a folder, and Begin a new session in
	// the one that was worked in last.
	OpenProject(root, token string)
	Begin(token string)
}

type methods struct{ host Host }

// Serve has host asked on conn until release.
func Serve(conn *dbus.Conn, host Host) (release func(), err error) {
	release, err = dbusx.Serve(conn, dbusx.Service{
		Name: agentsapp.Address.Name, Path: agentsapp.Address.Path, Interface: agentsapp.AppInterface, Methods: methods{host: host},
	})
	if err != nil {
		return nil, fmt.Errorf("serve %s: %w", agentsapp.Address.Name, err)
	}
	return release, nil
}

// Open shows a session, by its id or the beginning of it.
func (m methods) Open(id, token string) *dbus.Error {
	ctx, cancel := context.WithTimeout(context.Background(), lookupTimeout)
	defer cancel()
	found, err := m.host.FindSession(ctx, agentsapi.FindSession{Prefix: id})
	switch {
	case errors.Is(err, agentsapi.ErrNotFound):
		return dbusx.Refuse(err)
	case err != nil:
		return dbusx.Failed(fmt.Sprintf("look up the session %q: %v", id, err))
	}
	m.host.Open(found.ID, token)
	return nil
}

// OpenProject shows the project in the folder root.
func (m methods) OpenProject(root, token string) *dbus.Error {
	if !filepath.IsAbs(root) {
		return dbusx.InvalidArgs(fmt.Sprintf("%q is no absolute path", root))
	}
	m.host.OpenProject(root, token)
	return nil
}

// Begin begins a session.
func (m methods) Begin(token string) *dbus.Error {
	m.host.Begin(token)
	return nil
}
