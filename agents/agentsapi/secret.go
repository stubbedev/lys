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
	// Guessed is that only the prompt looks like a secret, so that the user may
	// answer SecretHarmless.
	Guessed bool `json:"guessed,omitempty"`
	// By is who started it, nil for the session itself.
	By *Asker `json:"by,omitempty"`
}

// SecretReply is what the user does with a Secret.
type SecretReply string

// The replies.
const (
	// SecretGiven gives the program a password.
	SecretGiven SecretReply = "given"
	// SecretSkipped gives it nothing.
	SecretSkipped SecretReply = "skipped"
	// SecretHarmless is that the program asks for no password, so that the model
	// may type.
	SecretHarmless SecretReply = "harmless"
)

// SecretAnswer is the answer to a Secret.
type SecretAnswer struct {
	Reply SecretReply `json:"reply"`
	// Password is what SecretGiven gives.
	Password Password `json:"password,omitempty"`
}

// Check reports why a does not answer s.
func (a SecretAnswer) Check(s Secret) error {
	switch a.Reply {
	case SecretGiven:
		return a.Password.Check()
	case SecretSkipped:
		return nil
	case SecretHarmless:
		if !s.Guessed {
			return Errorf(CodeInvalid, "%s hides what is typed, so it asks for a password", s.Command)
		}
		return nil
	}
	return Errorf(CodeInvalid, "there is no reply %q", a.Reply)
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
