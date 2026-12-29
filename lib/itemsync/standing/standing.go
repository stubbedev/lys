// Package standing is how a collection that is synced stands, as the services
// that keep some say it to their clients.
package standing

// Kind is where a collection is kept. A service has more of its own.
type Kind string

const (
	// Local is kept by the service alone.
	Local Kind = "local"
	// Online is on the server of an account.
	Online Kind = "server"
)

// State is how a collection stands with where it is kept.
type State string

const (
	// Ready is one that holds what it should.
	Ready State = "up-to-date"
	// Syncing is one that is being read or sent to.
	Syncing State = "syncing"
	// Offline is one that could not be reached and is asked again.
	Offline State = "offline"
	// SignIn is one whose account has to sign in first.
	SignIn State = "sign-in"
)

// ProblemKind is what became of a change that did not go as it was made.
type ProblemKind string

const (
	// Refused is a change the server will not take: it is tried again when
	// everything is synced, and given up once it is settled.
	Refused ProblemKind = "rejected"
	// Copied is an item both sides changed in ways that exclude each other:
	// it is as the server has it, and its copy as it was changed here.
	Copied ProblemKind = "kept-both"
	// Revived is one changed here and deleted elsewhere, which is back.
	Revived ProblemKind = "revived"
	// Restored is one deleted here and changed elsewhere, which is back.
	Restored ProblemKind = "restored"
)

// Token undoes one change, once. The change it undoes by has one of its own,
// which is how it is done again.
type Token string
