package groups

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/shell/service/clipboardipc"
)

type ClipboardService interface {
	Copy(ctx context.Context, text string) error
	List(ctx context.Context, limit uint32) ([]clipboardipc.Entry, error)
	Read(ctx context.Context, id string) ([]byte, error)
	CopyEntry(ctx context.Context, id string) error
}

type ClipboardGroup struct {
	svc ClipboardService
}

func NewClipboardGroup(svc ClipboardService) *ClipboardGroup {
	return &ClipboardGroup{svc: svc}
}

func (g *ClipboardGroup) Name() string              { return "clipboard" }
func (g *ClipboardGroup) Resources() []mcp.Resource { return nil }

func (g *ClipboardGroup) history(ctx context.Context, kind clipboardipc.Kind, limit uint32) ([]clipboardipc.Entry, error) {
	if kind == "" {
		return g.svc.List(ctx, limit)
	}
	entries, err := g.svc.List(ctx, clipboardipc.All)
	if err != nil {
		return nil, err
	}
	entries = slices.DeleteFunc(entries, func(e clipboardipc.Entry) bool { return e.Kind != kind })
	return entries[:min(len(entries), int(limit))], nil
}

func (g *ClipboardGroup) read(ctx context.Context, id string) (mcp.Result, error) {
	entries, err := g.svc.List(ctx, clipboardipc.All)
	if err != nil {
		return mcp.Result{}, err
	}
	i := slices.IndexFunc(entries, func(e clipboardipc.Entry) bool { return e.ID == id })
	if i < 0 {
		return mcp.Result{}, fmt.Errorf("clipboard entry %q: %w", id, dbusx.ErrNotFound)
	}
	entry := entries[i]
	if entry.Kind == clipboardipc.Other {
		return mcp.Result{}, fmt.Errorf("clipboard entry %s is %s, which is neither text nor an image", id, entry.Mime)
	}
	data, err := g.svc.Read(ctx, id)
	switch {
	case err != nil:
		return mcp.Result{}, err
	case entry.Kind == clipboardipc.Image:
		return mcp.Result{Blob: data, MimeType: entry.Mime}, nil
	case !utf8.Valid(data):
		return mcp.Result{}, fmt.Errorf("clipboard entry %s is %s that is not UTF-8", id, entry.Mime)
	}
	return mcp.Result{Text: string(data), MimeType: entry.Mime}, nil
}

func (g *ClipboardGroup) Tools() []mcp.Tool {
	entryID := mcp.Schema(map[string]any{"id": mcp.Str("Entry id")}, "id")
	return []mcp.Tool{
		{
			Name: "clipboard.history", Description: "List remembered clipboard entries, newest first, each with a one-line preview.",
			Effect: mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{
				"limit": mcp.Int("Count"),
				"kind":  mcp.Str(strings.Join([]string{string(clipboardipc.Text), string(clipboardipc.Image), string(clipboardipc.Files)}, ", ") + " or " + string(clipboardipc.Other)),
			}),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Limit uint32            `json:"limit"`
					Kind  clipboardipc.Kind `json:"kind"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				entries, err := g.history(ctx, a.Kind, capped(a.Limit, 50, 200))
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: entries}, nil
			},
		},
		{
			Name: "clipboard.read", Description: "Read a remembered text, list of files or image whole.",
			Effect:      mcp.EffectRead,
			InputSchema: entryID,
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					ID string `json:"id"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				return g.read(ctx, a.ID)
			},
		},
		{
			Name: "clipboard.copy_text", Description: "Put text on the clipboard.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{"text": mcp.Str("Text to copy")}, "text"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Text string `json:"text"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if err := g.svc.Copy(ctx, a.Text); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"copied_bytes": len(a.Text)}}, nil
			},
		},
		{
			Name: "clipboard.copy_entry", Description: "Put a remembered entry of any kind back on the clipboard.",
			Effect:      mcp.EffectWrite,
			InputSchema: entryID,
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					ID string `json:"id"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if err := g.svc.CopyEntry(ctx, a.ID); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"copied": a.ID}}, nil
			},
		},
	}
}
