// Package attempt names which try at a password a prompt is, so the
// dialog can say the previous one was wrong.
package attempt

// Attempt is which try at a password a prompt is.
type Attempt uint8

const (
	// First is the first try.
	First Attempt = iota
	// Retry follows a password that was wrong.
	Retry
)
