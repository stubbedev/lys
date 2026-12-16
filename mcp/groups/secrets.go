package groups

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/stubbedev/lys/mcp"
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

func vaultStateName(s vault.State) string {
	switch s {
	case vault.StateLocked:
		return "locked"
	case vault.StateUnlocked:
		return "unlocked"
	}
	return "logged_out"
}

func vaultItemTypeName(t vault.ItemType) string {
	switch t {
	case vault.ItemLogin:
		return "login"
	case vault.ItemSecureNote:
		return "secure_note"
	case vault.ItemCard:
		return "card"
	case vault.ItemIdentity:
		return "identity"
	case vault.ItemSSHKey:
		return "ssh_key"
	}
	return fmt.Sprintf("type_%d", t)
}

func vaultFieldName(f vault.Field) string {
	switch f {
	case vault.FieldUsername:
		return "username"
	case vault.FieldPassword:
		return "password"
	case vault.FieldTOTP:
		return "totp"
	case vault.FieldCardNumber:
		return "card_number"
	case vault.FieldCardCode:
		return "card_code"
	case vault.FieldEmail:
		return "email"
	case vault.FieldNotes:
		return "notes"
	}
	return fmt.Sprintf("field_%d", f)
}

func parseVaultField(raw string) (vault.Field, error) {
	switch strings.ReplaceAll(strings.ToLower(strings.TrimSpace(raw)), "-", "_") {
	case "username", "user":
		return vault.FieldUsername, nil
	case "password", "passwd":
		return vault.FieldPassword, nil
	case "totp", "code", "verification_code":
		return vault.FieldTOTP, nil
	case "card_number":
		return vault.FieldCardNumber, nil
	case "card_code":
		return vault.FieldCardCode, nil
	case "email":
		return vault.FieldEmail, nil
	case "notes", "note":
		return vault.FieldNotes, nil
	}
	return 0, fmt.Errorf("unknown vault field %q", raw)
}

func vaultItemRow(it vault.Item) VaultItem {
	row := VaultItem{
		ID: it.ID, Type: vaultItemTypeName(it.Type), Name: it.Name, Folder: it.Folder,
		Organization: it.Organization, Favorite: it.Favorite, Reprompt: it.Reprompt,
		Undecryptable: it.Undecryptable, Username: it.Username, URIs: it.URIs, CardBrand: it.CardBrand,
	}
	for _, f := range it.Fields {
		row.Fields = append(row.Fields, vaultFieldName(f))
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
				"limit":      mcp.Int("Count"), "cursor": mcp.Str("Page cursor"),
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
				needle := strings.ToLower(strings.TrimSpace(a.Query))
				filtered := make([]SecretItem, 0, len(items))
				for _, it := range items {
					if a.Collection != "" && it.Collection != a.Collection {
						continue
					}
					if needle != "" {
						hay := []string{it.Label, it.Collection}
						for k, v := range it.Attributes {
							hay = append(hay, k+"="+v)
						}
						if !strings.Contains(strings.ToLower(strings.Join(hay, "\n")), needle) {
							continue
						}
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
				if a.Attributes == nil {
					a.Attributes = map[string]string{}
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
				row := VaultStatus{State: vaultStateName(st.State), Email: st.Email, Syncing: st.Syncing, LastSync: st.LastSync, Items: st.Items}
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
				"limit": mcp.Int("Count"), "cursor": mcp.Str("Page cursor"),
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
				"id": mcp.Str("Vault item id"), "field": mcp.Str("username, password, totp, card_number, card_code, email or notes"),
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
				out := map[string]any{"id": a.ID, "field": vaultFieldName(field), "value": value.Text}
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
