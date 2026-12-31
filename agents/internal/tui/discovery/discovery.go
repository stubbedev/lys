// Package discovery walks directories for definition files, such as skills
// and subagents, and reduces what it finds by name. The packages that own
// each file format supply the matching and the parsing; this package owns
// the walk, the per-file outcome record, and the precedence rules, so
// every kind of definition resolves name collisions the same way.
package discovery

// Outcome is the result of discovering a single definition file.
type (
	Outcome int
)

const (
	// StateNormal indicates the file was parsed and validated successfully.
	StateNormal Outcome = iota
	// StateError indicates discovery hit a scan, parse or validate error.
	StateError
)

// State records the latest discovery outcome of one definition file.
type (
	State struct {
		Name  string
		Path  string
		State Outcome
		Err   error
	}
)
