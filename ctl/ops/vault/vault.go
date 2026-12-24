// Package vault is the operations on the Bitwarden vault that the
// desktop signs in to.
package vault

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/named"
	"github.com/stubbedev/lys/secrets/vault"
)

func Noun(c *dial.Connections) op.Noun { return noun(onVault1(c)) }

func noun(on op.Service[bitwarden]) op.Noun {
	return op.Noun{
		Name:    "vault",
		Area:    op.System,
		Summary: locale.Key("vault-summary"),
		Declare: func() []op.Operation {
			return []op.Operation{status(on), list(on), get(on), lock(on), sync(on)}
		},
	}
}

type Status struct {
	State    string    `json:"state"`
	Email    string    `json:"email,omitempty"`
	Items    int       `json:"items"`
	Syncing  bool      `json:"syncing"`
	LastSync time.Time `json:"last_sync,omitzero"`
	Error    string    `json:"error,omitempty"`
}

func (s Status) state() op.Value {
	switch text := op.Text(s.State); s.State {
	case vault.StateUnlocked.String():
		return text.In(op.Good)
	case vault.StateLocked.String():
		return text.In(op.Warn)
	default:
		return text
	}
}

var statusFields = op.Fields[Status]{
	{Label: "ctl-label-state", Value: Status.state},
	{Label: "ctl-label-account", Value: func(s Status) op.Value { return op.Text(s.Email) }},
	{Label: "vault-label-items", Value: func(s Status) op.Value {
		return op.If(s.State == vault.StateUnlocked.String(), op.Count(s.Items))
	}},
	{Label: "vault-label-synced", Value: func(s Status) op.Value { return op.If(!s.LastSync.IsZero(), op.Time(s.LastSync.Local())) }},
	{Label: "vault-label-syncing", Value: func(s Status) op.Value { return op.If(s.Syncing, op.Message(locale.Key("vault-now"))) }},
	{Label: "vault-label-error", Value: func(s Status) op.Value { return op.Text(s.Error).In(op.Bad) }},
}

func status(on op.Service[bitwarden]) op.Operation {
	return op.New(on, op.Spec[bitwarden, op.None, Status]{
		Verb: "status", Effect: op.Read,
		Summary: locale.Key("vault-status"),
		Run:     func(ctx context.Context, b bitwarden, _ op.None) (Status, error) { return b.Status(ctx) },
		View:    statusFields.Record,
	})
}

type Item struct {
	ID            string   `json:"id"`
	Type          string   `json:"type"`
	Name          string   `json:"name"`
	Folder        string   `json:"folder,omitempty"`
	Organization  string   `json:"organization,omitempty"`
	Favorite      bool     `json:"favorite"`
	Reprompt      bool     `json:"reprompt"`
	Undecryptable bool     `json:"undecryptable"`
	Username      string   `json:"username,omitempty"`
	URIs          []string `json:"uris"`
	CardBrand     string   `json:"card_brand,omitempty"`
	Fields        []string `json:"fields"`
}

var itemFields = op.Fields[Item]{
	{Label: "ctl-label-name", Value: func(i Item) op.Value { return op.Text(i.Name) }},
	{Label: "ctl-label-type", Value: func(i Item) op.Value { return op.Text(i.Type) }},
	{Label: "vault-label-username", Value: func(i Item) op.Value { return op.Text(i.Username) }},
	{Label: "ctl-label-folder", Value: func(i Item) op.Value { return op.Text(i.Folder) }},
	{Label: "vault-label-fields", Value: func(i Item) op.Value { return op.Text(strings.Join(i.Fields, " ")) }},
	{Label: "ctl-label-id", Value: func(i Item) op.Value { return op.Text(i.ID).In(op.Muted) }},
}

type listParams struct{ Query string }

func list(on op.Service[bitwarden]) op.Operation {
	return op.New(on, op.Spec[bitwarden, listParams, []Item]{
		Verb: "list", Effect: op.Read,
		Summary: locale.Key("vault-list"),
		Params: func(p *listParams) []op.Param {
			return []op.Param{op.OptionalArg("query", &p.Query, locale.Key("vault-list-query"))}
		},
		Run:  func(ctx context.Context, b bitwarden, p listParams) ([]Item, error) { return b.Items(ctx, p.Query) },
		View: itemFields.Table(locale.Key("vault-list-empty"), nil),
	})
}

type Field string

func (Field) Values() []string { return vault.FieldNames() }

type getParams struct {
	Item     string
	Field    Field
	Password op.Secret
}

type Value struct {
	Item    string    `json:"item"`
	Field   Field     `json:"field"`
	Value   string    `json:"value"`
	Expires time.Time `json:"expires,omitzero"`
}

func get(on op.Service[bitwarden]) op.Operation {
	return op.New(on, op.Spec[bitwarden, getParams, Value]{
		Verb: "get", Effect: op.Read,
		Summary: locale.Key("vault-get"),
		Help:    locale.Key("vault-get-help"),
		Examples: []op.Example{
			{Args: "GitHub totp", Does: locale.Key("vault-get-example-1")},
			{Args: "Bank --password -", Does: locale.Key("vault-get-example-2")},
		},
		Params: func(p *getParams) []op.Param {
			return []op.Param{
				op.Arg("item", &p.Item, locale.Key("vault-get-item")).Completing(op.CompletingFrom(on, candidates)),
				op.OptionalArg("field", &p.Field, locale.Key("vault-get-field")),
				op.Flag("password", &p.Password, locale.Key("vault-get-password")),
			}
		},
		Run: func(ctx context.Context, b bitwarden, p getParams) (Value, error) {
			item, err := itemNamed(ctx, b, p.Item)
			if err != nil {
				return Value{}, err
			}
			if p.Field == "" {
				if len(item.Fields) == 0 {
					return Value{}, locale.Fail("vault-error-no-field", named.Quoted(item.Name))
				}
				p.Field = Field(item.Fields[0])
			}
			return b.Value(ctx, item.ID, p.Field, string(p.Password))
		},
		View: func(v Value) op.Document { return op.Document{op.Raw(v.Value)} },
	})
}

func itemNamed(ctx context.Context, b bitwarden, name string) (Item, error) {
	items, err := b.Items(ctx, "")
	if err != nil {
		return Item{}, err
	}
	if i := slices.IndexFunc(items, func(i Item) bool { return i.ID == name }); i >= 0 {
		return items[i], nil
	}
	items = slices.DeleteFunc(items, func(i Item) bool { return !strings.EqualFold(i.Name, name) })
	switch len(items) {
	case 0:
		return Item{}, locale.Fail("vault-error-no-item", named.Quoted(name))
	case 1:
		return items[0], nil
	default:
		return Item{}, locale.Fail("vault-error-several-items", named.Quoted(name), locale.Int("count", len(items)))
	}
}

func candidates(ctx context.Context, b bitwarden) ([]op.Candidate, error) {
	items, err := b.Items(ctx, "")
	if err != nil {
		return nil, err
	}
	candidates := make([]op.Candidate, len(items))
	for i, item := range items {
		candidates[i] = op.Candidate{Value: item.ID, Help: locale.Verbatim(strings.TrimSpace(item.Name + " " + item.Username))}
	}
	return candidates, nil
}

type Locked struct {
	State string `json:"state"`
}

func lock(on op.Service[bitwarden]) op.Operation {
	return op.New(on, op.Spec[bitwarden, op.None, Locked]{
		Verb: "lock", Effect: op.Write,
		Summary: locale.Key("vault-lock"),
		Run: func(ctx context.Context, b bitwarden, _ op.None) (Locked, error) {
			return Locked{State: vault.StateLocked.String()}, b.Lock(ctx)
		},
		View: func(Locked) op.Document {
			return op.Answer(op.Message(locale.Key("vault-the-vault")), op.Message(locale.Key("vault-locked")))
		},
	})
}

func sync(on op.Service[bitwarden]) op.Operation {
	return op.New(on, op.Spec[bitwarden, op.None, Status]{
		Verb: "sync", Effect: op.Write,
		Summary: locale.Key("vault-sync"),
		Run: func(ctx context.Context, b bitwarden, _ op.None) (Status, error) {
			if err := b.Sync(ctx); err != nil {
				return Status{}, err
			}
			return b.Status(ctx)
		},
		View: statusFields.Record,
	})
}
