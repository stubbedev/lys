package mcp

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/stubbedev/lys/ctl/op"
)

// Result is what a tool or resource returns. Blob is binary content of
// type MimeType: a tool may return an image or audio blob, which reaches
// the client as an image or audio block beside the text.
type Result struct {
	Text     string
	Data     any
	Blob     []byte
	MimeType string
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

type Tool struct {
	Name        string
	Description string
	Effect      op.Effect
	InputSchema map[string]any
	// Public is what may be repeated of its calls, nil for a tool that is no
	// operation and is masked by RedactArgs.
	Public    *Public
	ScopeArgs map[string]op.Scope
	Summary   func(json.RawMessage) string
	// Route is the call of another tool that these arguments amount to,
	// nil for none. The registry admits it under that tool's rules after
	// this tool's own, whose effect then is the other's.
	Route func(json.RawMessage) (*Route, error)
	Call  func(context.Context, json.RawMessage) (Result, error)

	// begin reads the arguments of a call of an operation, nil for a tool
	// that is none.
	begin func(json.RawMessage) (call, error)
}

// call is a call of a tool that has read its arguments.
type call struct {
	// question is what the operation asks before it runs, empty for nothing.
	question string
	// action tells the user what the call does.
	action string
	// loosens says that it can change what a client may do, which the user is
	// asked about each time.
	loosens bool
	// route is the call of another tool that it amounts to, nil for none.
	route *Route
	run   func(context.Context) (Result, error)
}

func (t Tool) call(args json.RawMessage) (call, error) {
	if t.begin != nil {
		return t.begin(args)
	}
	c := call{action: buildAction(t, args), run: func(ctx context.Context) (Result, error) { return t.Call(ctx, args) }}
	if t.Route == nil {
		return c, nil
	}
	route, err := t.Route(args)
	c.route = route
	return c, err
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

type Resource struct {
	URI      string
	Name     string
	MimeType string
	Account  string
	Folder   string
	Path     string
	App      string
	Read     func(context.Context) (Result, error)
}

type Group interface {
	Name() string
	Tools() []Tool
	Resources() []Resource
}

type ResourceReader interface {
	ReadResource(context.Context, string) (Result, error)
}

type ResourceLister interface {
	ListResources(context.Context) ([]Resource, error)
}

func Schema(properties map[string]any, required ...string) map[string]any {
	s := map[string]any{"type": "object", "properties": properties}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func Str(desc string) map[string]any {
	return map[string]any{"type": "string", "description": desc}
}

func Int(desc string) map[string]any {
	return map[string]any{"type": "integer", "description": desc}
}

func Bool(desc string) map[string]any {
	return map[string]any{"type": "boolean", "description": desc}
}

func Strings(desc string) map[string]any {
	return map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": desc}
}

func Ints(desc string) map[string]any {
	return map[string]any{"type": "array", "items": map[string]any{"type": "integer"}, "description": desc}
}
