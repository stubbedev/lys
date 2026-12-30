// Package agentsapp says how the Agents window is started and reached.
package agentsapp

import (
	"context"
	"fmt"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/lib/dbusx"
)

const (
	// AppID is the window's, as its desktop file is named.
	AppID        = "dev.stubbe.lys.agents"
	AppInterface = "dev.stubbe.lys.AgentsClient1"
)

// Address is where the window is asked, which starts it.
var Address = dbusx.Address{Name: AppInterface, Path: "/dev/stubbe/lys/AgentsClient", Interface: AppInterface, Activatable: true}

// Open has the window show a session, by its id or the beginning of it. A
// token is an activation token, "" for none, which has the window come to the
// front.
func Open(ctx context.Context, window dbusx.Remote, id agentsapi.SessionID, token string) error {
	if err := window.Call(ctx, "Open", nil, string(id), token); err != nil {
		return fmt.Errorf("show the session %s: %w", id, err)
	}
	return nil
}
