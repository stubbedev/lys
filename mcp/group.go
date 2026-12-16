package mcp

import (
	"context"
	"encoding/json"
)

type Result struct {
	Text      string
	Data      any
	Blob      []byte
	MimeType  string
	Image     []byte
	ImageMime string
}

// Page is one page of a listing; NextCursor, passed back as the tool's
// cursor argument, fetches the next page and is empty on the last.
type Page[T any] struct {
	Items      []T    `json:"items"`
	NextCursor string `json:"nextCursor,omitempty"`
}

type Tool struct {
	Name        string
	Description string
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
