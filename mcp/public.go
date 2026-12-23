package mcp

import (
	"encoding/json"
	"slices"

	"github.com/stubbedev/lys/ctl/op"
)

const redacted = "[redacted]"

// Public is what a log or a saved chat may repeat of the calls of a tool. The
// rest is masked, so the zero Public repeats nothing.
type Public struct {
	// Arguments is the names of the arguments.
	Arguments []string `json:"arguments,omitempty"`
	// Result is whether the result may be, and the text of an error.
	Result bool `json:"result"`
}

// Masked is the arguments of a call as a log or a saved chat repeats them.
type Masked string

const maxMasked = 512

func masked(text []byte) Masked {
	if len(text) > maxMasked {
		return Masked(text[:maxMasked]) + "...[truncated]"
	}
	return Masked(text)
}

func (p Public) hide(args json.RawMessage) []byte {
	var values map[string]json.RawMessage
	if err := json.Unmarshal(args, &values); err != nil {
		return []byte("[unreadable]")
	}
	shown := make(map[string]any, len(values))
	for name, value := range values {
		shown[name] = value
		if !slices.Contains(p.Arguments, name) {
			shown[name] = redacted
		}
	}
	text, err := op.JSON(shown)
	if err != nil {
		return []byte("[unreadable]")
	}
	return text
}

// Mask is args as a log or a saved chat repeats them for a call of tool. A
// tool that declares nothing, with a nil Public, is masked by RedactArgs.
func (p *Public) Mask(tool string, args json.RawMessage) Masked {
	if p == nil {
		return RedactArgs(tool, args)
	}
	return masked(p.hide(args))
}

// HidesResult reports whether the result of a call of tool stays out of a log
// and a saved chat.
func (p *Public) HidesResult(tool string) bool {
	if p == nil {
		return IsSecretTool(tool)
	}
	return !p.Result
}

// reason is err as a log repeats it.
func (p *Public) reason(err error) string {
	if p == nil || p.Result {
		return err.Error()
	}
	return op.KindOf(err).String()
}
