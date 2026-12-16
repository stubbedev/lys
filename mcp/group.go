package mcp

import (
	"context"
	"encoding/json"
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

// Effect says what calling a tool does to the desktop, so clients can tell
// a harmless lookup from a call they should confirm.
type Effect int

const (
	// EffectRead only reads state.
	EffectRead Effect = iota + 1
	// EffectWrite changes state in a way that can be undone or redone.
	EffectWrite
	// EffectDestructive loses data, reaches the outside world for good or
	// ends the session: deleting, sending, running commands, powering off.
	EffectDestructive
)

// Annotations are the MCP tool annotations for the effect, nil for an
// effect that is not one of the constants.
func (e Effect) Annotations() map[string]any {
	switch e {
	case EffectRead:
		return map[string]any{"readOnlyHint": true}
	case EffectWrite:
		return map[string]any{"readOnlyHint": false, "destructiveHint": false}
	case EffectDestructive:
		return map[string]any{"readOnlyHint": false, "destructiveHint": true}
	}
	return nil
}

type Tool struct {
	Name        string
	Description string
	Effect      Effect
	InputSchema map[string]any
	ScopeArgs   map[string]string
	Summary     func(json.RawMessage) string
	Call        func(context.Context, json.RawMessage) (Result, error)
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
