package groups

import (
	"context"
	"encoding/json"

	"github.com/stubbedev/lys/mcp"
)

type ClipboardEntry struct {
	ID     string   `json:"id"`
	Mime   string   `json:"mime"`
	Pinned bool     `json:"pinned"`
	Kind   string   `json:"kind"`
	Size   int      `json:"size"`
	Text   string   `json:"text,omitempty"`
	Paths  []string `json:"paths,omitempty"`
}

type ClipboardService interface {
	History(context.Context) ([]ClipboardEntry, error)
	CopyText(context.Context, string) error
	CopyEntry(context.Context, string) error
}

type ClipboardGroup struct {
	svc ClipboardService
}

func NewClipboardGroup(svc ClipboardService) *ClipboardGroup {
	return &ClipboardGroup{svc: svc}
}

func (g *ClipboardGroup) Name() string              { return "clipboard" }
func (g *ClipboardGroup) Resources() []mcp.Resource { return nil }

func (g *ClipboardGroup) Tools() []mcp.Tool {
	return []mcp.Tool{
		{
			Name: "clipboard.history", Description: "List remembered clipboard entries, pinned first, text, images and files.",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{"limit": mcp.Int("Count"), "kind": mcp.Str("text, image, files or other")}),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Limit uint32 `json:"limit"`
					Kind  string `json:"kind"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				limit := capped(a.Limit, 50, 200)
				entries, err := g.svc.History(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				var out []ClipboardEntry
				for _, e := range entries {
					if a.Kind != "" && e.Kind != a.Kind {
						continue
					}
					out = append(out, e)
					if len(out) >= int(limit) {
						break
					}
				}
				return mcp.Result{Data: out}, nil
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
				if err := g.svc.CopyText(ctx, a.Text); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"copied_bytes": len(a.Text)}}, nil
			},
		},
		{
			Name: "clipboard.copy_entry", Description: "Put a remembered text entry back on the clipboard.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{"id": mcp.Str("Entry id")}, "id"),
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
