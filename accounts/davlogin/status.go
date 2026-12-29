package davlogin

import (
	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/lib/itemsync/keeper"
	"github.com/stubbedev/lys/lib/itemsync/standing"
)

// Status is how a service of an account does whose collections stand as at does.
func Status(id accountsapi.ID, of accountsapi.Service, at keeper.Standing) accountsapi.Status {
	out := accountsapi.Status{Account: id, Service: of, State: state(at.State), Error: at.Failure}
	if !at.Synced.IsZero() {
		out.Synced = at.Synced.Unix()
	}
	return out
}

func state(s standing.State) accountsapi.State {
	switch s {
	case standing.Ready:
		return accountsapi.StateConnected
	case standing.Syncing:
		return accountsapi.StateSyncing
	case standing.SignIn:
		return accountsapi.StateSignIn
	default:
		return accountsapi.StateOffline
	}
}
