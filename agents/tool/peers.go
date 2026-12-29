package tool

import (
	"context"

	"github.com/stubbedev/lys/agents/agentsapi"
)

// Peers are the other sessions of the user in the project of one.
type Peers interface {
	// List are those that were changed last.
	List(ctx context.Context) ([]Peer, error)
	// Find is the one with an id.
	Find(ctx context.Context, id agentsapi.SessionID) (Peer, error)
	// Tell has one hear text, in a turn of its own once it has ended the one
	// it is in. It is never taken for what the user says.
	Tell(ctx context.Context, id agentsapi.SessionID, text string) error
}

// PeerState is what another session does.
type PeerState string

// The states of another session.
const (
	PeerIdle  PeerState = "idle"
	PeerWorks PeerState = "at work"
	PeerWaits PeerState = "waiting for the user"
)

// Peer is another session of the user.
type Peer struct {
	ID    agentsapi.SessionID
	Title string
	State PeerState
}
