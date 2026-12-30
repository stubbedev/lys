package agentsapi

import (
	"strings"
	"unicode"
)

// MaxTyped is how many bytes are typed into a program at once. A terminal takes
// no longer line.
const MaxTyped = 4000

// Secret asks the user for what a program reads without showing it, a password
// mostly. What they answer goes to the program alone.
type Secret struct {
	ID AskID `json:"id"`
	// Command is the program as it was started, in Dir.
	Command string `json:"command"`
	Dir     string `json:"dir"`
	// Prompt is the line that the program wrote last, "" for none.
	Prompt string `json:"prompt,omitempty"`
	// By is who started it, nil for the session itself.
	By *Asker `json:"by,omitempty"`
}

// Password is what the user typed for a Secret. Printing it does not tell it.
type Password string

// String implements fmt.Stringer.
func (Password) String() string { return "a password" }

// GoString implements fmt.GoStringer.
func (p Password) GoString() string { return p.String() }

// Check reports what cannot be typed as one line.
func (p Password) Check() error {
	switch {
	case len(p) > MaxTyped:
		return Errorf(CodeInvalid, "a password of %d bytes is longer than %d", len(p), MaxTyped)
	case strings.ContainsFunc(string(p), unicode.IsControl):
		return Errorf(CodeInvalid, "a password holds no control characters")
	}
	return nil
}
