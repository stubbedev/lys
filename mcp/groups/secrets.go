package groups

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/secrets/client"
	"github.com/stubbedev/lys/secrets/vault"
)

type SecretCollection struct {
	Path   string `json:"path"`
	Label  string `json:"label"`
	Locked bool   `json:"locked"`
	Items  int    `json:"items"`
}

type SecretItem struct {
	Path       string            `json:"path"`
	Collection string            `json:"collection,omitempty"`
	Label      string            `json:"label"`
	Attributes map[string]string `json:"attributes,omitempty"`
	Locked     bool              `json:"locked"`
	Created    uint64            `json:"created,omitempty"`
	Modified   uint64            `json:"modified,omitempty"`
}

type VaultStatus struct {
	State    string    `json:"state"`
	Email    string    `json:"email,omitempty"`
	Syncing  bool      `json:"syncing"`
	LastSync time.Time `json:"last_sync,omitzero"`
	Items    int       `json:"items"`
	Error    string    `json:"error,omitempty"`
}

type VaultItem struct {
	ID            string   `json:"id"`
	Type          string   `json:"type"`
	Name          string   `json:"name"`
	Folder        string   `json:"folder,omitempty"`
	Organization  string   `json:"organization,omitempty"`
	Favorite      bool     `json:"favorite,omitempty"`
	Reprompt      bool     `json:"reprompt,omitempty"`
	Undecryptable bool     `json:"undecryptable,omitempty"`
	Username      string   `json:"username,omitempty"`
	URIs          []string `json:"uris,omitempty"`
	CardBrand     string   `json:"card_brand,omitempty"`
	Fields        []string `json:"fields,omitempty"`
}

type SecretsService interface {
	Collections(context.Context) ([]SecretCollection, error)
	Items(context.Context) ([]SecretItem, error)
	Read(context.Context, string) (string, error)
	Store(context.Context, string, map[string]string, string) error
	Delete(context.Context, string) error
}

type VaultService interface {
	Status(context.Context) (vault.Status, error)
	VaultItems(context.Context) ([]vault.Item, error)
	Field(context.Context, string, vault.Field, string) (vault.Value, error)
	Lock(context.Context) error
	Sync(context.Context) error
}

type SecretsGroup struct {
	svc   SecretsService
	vault VaultService
}

func NewSecretsGroup(svc SecretsService, vault VaultService) *SecretsGroup {
	return &SecretsGroup{svc: svc, vault: vault}
}

func (g *SecretsGroup) Name() string              { return "secrets" }
func (g *SecretsGroup) Resources() []mcp.Resource { return nil }

func parseVaultField(raw string) (vault.Field, error) {
	name := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(raw)), "_", "-")
	switch name {
	case "user":
		return vault.FieldUsername, nil
	case "passwd":
		return vault.FieldPassword, nil
	case "code", "verification-code":
		return vault.FieldTOTP, nil
	case "note":
		return vault.FieldNotes, nil
	}
	return vault.ParseField(name)
}

func vaultItemRow(it vault.Item) VaultItem {
	row := VaultItem{
		ID: it.ID, Type: it.Type.String(), Name: it.Name, Folder: it.Folder,
		Organization: it.Organization, Favorite: it.Favorite, Reprompt: it.Reprompt,
		Undecryptable: it.Undecryptable, Username: it.Username, URIs: it.URIs, CardBrand: it.CardBrand,
	}
	for _, f := range it.Fields {
		row.Fields = append(row.Fields, f.String())
	}
	return row
}

func (g *SecretsGroup) Tools() []mcp.Tool {
	return []mcp.Tool{
		{
			Name: "secrets.collections", Description: "List Secret Service keyring collections.",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{}),
			Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
				collections, err := g.svc.Collections(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: collections}, nil
			},
		},
		{
			Name: "secrets.list", Description: "List keyring items without their secret values.",
			Effect: mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{
				"query":      mcp.Str("Text to match in labels, attributes or collections"),
				"collection": mcp.Str("Collection path"),
				"limit":      mcp.Int("Count"), "cursor": cursorArg,
			}),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Query      string `json:"query"`
					Collection string `json:"collection"`
					Limit      uint32 `json:"limit"`
					Cursor     string `json:"cursor"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				items, err := g.svc.Items(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				filtered := make([]SecretItem, 0, len(items))
				for _, it := range items {
					if a.Collection != "" && it.Collection != a.Collection {
						continue
					}
					if !(client.Item{Path: dbus.ObjectPath(it.Path), Label: it.Label, Attributes: it.Attributes}).Match(a.Query) {
						continue
					}
					filtered = append(filtered, it)
				}
				page, err := pageSlice(filtered, capped(a.Limit, 50, 200), a.Cursor)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: page}, nil
			},
		},
		{
			Name: "secrets.read", Description: "Read a keyring item's secret by item path.",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{"item": mcp.Str("Secret Service item path")}, "item"),
			Summary: func(raw json.RawMessage) string {
				var a struct {
					Item string `json:"item"`
				}
				_ = json.Unmarshal(raw, &a)
				return "read secret " + a.Item
			},
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Item string `json:"item"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if a.Item == "" {
					return mcp.Result{}, errors.New("item is required")
				}
				value, err := g.svc.Read(ctx, a.Item)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"item": a.Item, "value": value}}, nil
			},
		},
		{
			Name: "secrets.store", Description: "Store a secret in the Secret Service keyring.",
			Effect: mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{
				"label":      mcp.Str("Item label"),
				"attributes": map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}},
				"value":      mcp.Str("Secret value"),
			}, "label", "value"),
			Summary: func(raw json.RawMessage) string {
				var a struct {
					Label string `json:"label"`
				}
				_ = json.Unmarshal(raw, &a)
				return "store secret " + a.Label
			},
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Label      string            `json:"label"`
					Attributes map[string]string `json:"attributes"`
					Value      string            `json:"value"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if a.Label == "" {
					return mcp.Result{}, errors.New("label is required")
				}
				if err := g.svc.Store(ctx, a.Label, a.Attributes, a.Value); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"stored": a.Label}}, nil
			},
		},
		{
			Name: "secrets.delete", Description: "Delete a keyring item by item path.",
			Effect:      mcp.EffectDestructive,
			InputSchema: mcp.Schema(map[string]any{"item": mcp.Str("Secret Service item path")}, "item"),
			Summary: func(raw json.RawMessage) string {
				var a struct {
					Item string `json:"item"`
				}
				_ = json.Unmarshal(raw, &a)
				return "delete secret " + a.Item
			},
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Item string `json:"item"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if a.Item == "" {
					return mcp.Result{}, errors.New("item is required")
				}
				if err := g.svc.Delete(ctx, a.Item); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"deleted": a.Item}}, nil
			},
		},
		{
			Name: "secrets.vault_status", Description: "Read the Bitwarden vault status.",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{}),
			Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
				st, err := g.vault.Status(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				row := VaultStatus{State: st.State.String(), Email: st.Email, Syncing: st.Syncing, LastSync: st.LastSync, Items: st.Items}
				if st.Err != nil {
					row.Error = st.Err.Error()
				}
				return mcp.Result{Data: row}, nil
			},
		},
		{
			Name: "secrets.vault_items", Description: "List Bitwarden vault items without secret field values.",
			Effect: mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{
				"query": mcp.Str("Text to match in item names, usernames, folders and URIs"),
				"limit": mcp.Int("Count"), "cursor": cursorArg,
			}),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Query  string `json:"query"`
					Limit  uint32 `json:"limit"`
					Cursor string `json:"cursor"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				items, err := g.vault.VaultItems(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				rows := make([]VaultItem, 0, len(items))
				for _, it := range items {
					if a.Query != "" && !it.Match(a.Query) {
						continue
					}
					rows = append(rows, vaultItemRow(it))
				}
				page, err := pageSlice(rows, capped(a.Limit, 50, 200), a.Cursor)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: page}, nil
			},
		},
		{
			Name: "secrets.vault_field", Description: "Read one field of a Bitwarden vault item by id.",
			Effect: mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{
				"id": mcp.Str("Vault item id"), "field": mcp.Str(strings.Join(vault.FieldNames(), ", ")),
				"password": mcp.Str("Master password for an item behind reprompt"),
			}, "id", "field"),
			Summary: func(raw json.RawMessage) string {
				var a struct {
					ID    string `json:"id"`
					Field string `json:"field"`
				}
				_ = json.Unmarshal(raw, &a)
				return "read vault field " + a.Field + " of " + a.ID
			},
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					ID       string `json:"id"`
					Field    string `json:"field"`
					Password string `json:"password"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if a.ID == "" || a.Field == "" {
					return mcp.Result{}, errors.New("id and field are required")
				}
				field, err := parseVaultField(a.Field)
				if err != nil {
					return mcp.Result{}, err
				}
				value, err := g.vault.Field(ctx, a.ID, field, a.Password)
				if err != nil {
					return mcp.Result{}, err
				}
				out := map[string]any{"id": a.ID, "field": field.String(), "value": value.Text}
				if !value.Expires.IsZero() {
					out["expires"] = value.Expires
				}
				return mcp.Result{Data: out}, nil
			},
		},
		{
			Name: "secrets.vault_lock", Description: "Lock the Bitwarden vault.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{}),
			Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
				if err := g.vault.Lock(ctx); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"locked": true}}, nil
			},
		},
		{
			Name: "secrets.vault_sync", Description: "Refetch the open Bitwarden vault.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{}),
			Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
				if err := g.vault.Sync(ctx); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"synced": true}}, nil
			},
		},
	}
}
