package mcp

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
)

// Result is what a tool or a resource returns. Blob is binary content of
// type MimeType: a tool may return an image or audio blob, which reaches
// the client as an image or audio block beside the text.
type Result struct {
	Text     string
	Data     any
	Blob     []byte
	MimeType string
	// Note tells how the result is less than what there is, empty for all of it.
	Note string
}

// Page is one page of a listing; next_cursor, passed back as the tool's
// cursor argument, fetches the next page and is empty on the last.
type Page[T any] struct {
	Items      []T    `json:"items"`
	NextCursor string `json:"next_cursor,omitempty"`
}

// annotations are the MCP tool annotations for the effect, nil for one that
// is not declared.
func annotations(effect op.Effect) map[string]any {
	switch effect {
	case op.Read:
		return map[string]any{"readOnlyHint": true}
	case op.Write:
		return map[string]any{"readOnlyHint": false, "destructiveHint": false}
	case op.Destructive:
		return map[string]any{"readOnlyHint": false, "destructiveHint": true}
	}
	return nil
}

// Tool is an operation as a client calls it.
type Tool struct {
	Name        string
	Description string
	Effect      op.Effect
	InputSchema map[string]any
	// Public is what may be repeated of its calls.
	Public    Public
	ScopeArgs map[string]op.Scope

	// integers are the arguments that are numbers, where a resource's URI
	// has text.
	integers []string
	// begin reads the arguments of a call.
	begin func(json.RawMessage) (call, error)
}

// call is a call of a tool that has read its arguments.
type call struct {
	// question is what the operation asks before it runs, empty for nothing.
	question string
	// action tells the user what the call does.
	action string
	// details is the whole call without its secrets, for one that asks each
	// time.
	details string
	// extent tells how far a permission for the call goes. A call of which it
	// cannot be told is not made.
	extent func(context.Context) (extent, error)
	// subject names what the call acts on, for the user asked about it, and
	// fixes the call to that; nil for a call that names nothing.
	subject func(context.Context) (string, error)
	// route is the call of another tool that it amounts to, nil for none. The
	// registry admits it under that tool's rules after this tool's own, whose
	// effect then is the other's.
	route *Route
	run   func(context.Context) (Result, error)
	// say puts what the question says in the words of whoever answers it.
	say func(locale.Text) string
}

// scopeOf is the scope of the argument called name, empty for none. A tool
// decodes an argument by its name in any case.
func (t Tool) scopeOf(name string) op.Scope {
	for arg, scope := range t.ScopeArgs {
		if strings.EqualFold(arg, name) {
			return scope
		}
	}
	return ""
}

// Route is a call of the tool called Tool that another tool's call amounts
// to.
type Route struct {
	Tool string
	Args json.RawMessage
	// Replaces makes the call of Tool in place of the other's own. Without
	// it Tool only lends its rules.
	Replaces bool
}

// Group is the tools of a noun.
type Group struct {
	Name string
	// Summary is what the noun is about.
	Summary string
	Tools   []Tool
}
