// Package vault is the operations on the Bitwarden vault that the
// desktop signs in to.
package vault

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/secrets/vault"
)

func Noun(c *dial.Connections) op.Noun { return noun(onVault1(c)) }

func noun(on op.Service[bitwarden]) op.Noun {
	return op.Noun{
		Name:    "vault",
		Area:    op.System,
		Summary: "The Bitwarden vault",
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
	{Label: "State", Value: Status.state},
	{Label: "Account", Value: func(s Status) op.Value { return op.Text(s.Email) }},
	{Label: "Items", Value: func(s Status) op.Value {
		return op.If(s.State == vault.StateUnlocked.String(), op.Count(s.Items))
	}},
	{Label: "Synced", Value: func(s Status) op.Value { return op.If(!s.LastSync.IsZero(), op.Time(s.LastSync.Local())) }},
	{Label: "Syncing", Value: func(s Status) op.Value { return op.If(s.Syncing, op.Text("now")) }},
	{Label: "Error", Value: func(s Status) op.Value { return op.Text(s.Error).In(op.Bad) }},
}

func status(on op.Service[bitwarden]) op.Operation {
	return op.New(on, op.Spec[bitwarden, op.None, Status]{
		Verb: "status", Effect: op.Read,
		Summary: "Show whether the vault is open, and for which account",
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
	{Label: "Name", Value: func(i Item) op.Value { return op.Text(i.Name) }},
	{Label: "Type", Value: func(i Item) op.Value { return op.Text(i.Type) }},
	{Label: "Username", Value: func(i Item) op.Value { return op.Text(i.Username) }},
	{Label: "Folder", Value: func(i Item) op.Value { return op.Text(i.Folder) }},
	{Label: "Fields", Value: func(i Item) op.Value { return op.Text(strings.Join(i.Fields, " ")) }},
	{Label: "ID", Value: func(i Item) op.Value { return op.Text(i.ID).In(op.Muted) }},
}

type listParams struct{ Query string }

func list(on op.Service[bitwarden]) op.Operation {
	return op.New(on, op.Spec[bitwarden, listParams, []Item]{
		Verb: "list", Effect: op.Read,
		Summary: "List the vault's items, without what they hold",
		Params: func(p *listParams) []op.Param {
			return []op.Param{op.OptionalArg("query", &p.Query, "Only those with these words in the name, username, folder or addresses")}
		},
		Run:  func(ctx context.Context, b bitwarden, p listParams) ([]Item, error) { return b.Items(ctx, p.Query) },
		View: itemFields.Table("No items were found.", nil),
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
		Summary: "Print one field of an item",
		Help:    "Without FIELD it is the item's first, which is the password of a login.",
		Examples: []op.Example{
			{Args: "GitHub totp", Does: "print the code of this moment"},
			{Args: "Bank --password -", Does: "ask for the master password, which a guarded item needs"},
		},
		Params: func(p *getParams) []op.Param {
			return []op.Param{
				op.Arg("item", &p.Item, "The name or the ID of an item, as list shows them").Completing(op.CompletingFrom(on, candidates)),
				op.OptionalArg("field", &p.Field, "What to print of it"),
				op.Flag("password", &p.Password, "The master password, for an item that asks for it"),
			}
		},
		Run: func(ctx context.Context, b bitwarden, p getParams) (Value, error) {
			item, err := itemNamed(ctx, b, p.Item)
			if err != nil {
				return Value{}, err
			}
			if p.Field == "" {
				if len(item.Fields) == 0 {
					return Value{}, fmt.Errorf("%q has no field to print", item.Name)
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
		return Item{}, fmt.Errorf("no item is called %q", name)
	case 1:
		return items[0], nil
	default:
		return Item{}, fmt.Errorf("%d items are called %q; name one of them by its ID", len(items), name)
	}
}

func candidates(ctx context.Context, b bitwarden) ([]op.Candidate, error) {
	items, err := b.Items(ctx, "")
	if err != nil {
		return nil, err
	}
	candidates := make([]op.Candidate, len(items))
	for i, item := range items {
		candidates[i] = op.Candidate{Value: item.ID, Help: strings.TrimSpace(item.Name + " " + item.Username)}
	}
	return candidates, nil
}

type Locked struct {
	State string `json:"state"`
}

func lock(on op.Service[bitwarden]) op.Operation {
	return op.New(on, op.Spec[bitwarden, op.None, Locked]{
		Verb: "lock", Effect: op.Write,
		Summary: "Lock the vault",
		Run: func(ctx context.Context, b bitwarden, _ op.None) (Locked, error) {
			return Locked{State: vault.StateLocked.String()}, b.Lock(ctx)
		},
		View: func(Locked) op.Document { return op.Answer(op.Text("The vault"), op.Text("locked")) },
	})
}

func sync(on op.Service[bitwarden]) op.Operation {
	return op.New(on, op.Spec[bitwarden, op.None, Status]{
		Verb: "sync", Effect: op.Write,
		Summary: "Fetch the open vault from its server again",
		Run: func(ctx context.Context, b bitwarden, _ op.None) (Status, error) {
			if err := b.Sync(ctx); err != nil {
				return Status{}, err
			}
			return b.Status(ctx)
		},
		View: statusFields.Record,
	})
}
