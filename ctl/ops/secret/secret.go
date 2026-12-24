// Package secret is the operations on the keyring, which keeps the
// passwords of the desktop's programs.
package secret

import (
	"context"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
)

func Noun(c *dial.Connections) op.Noun { return noun(onKeyring(c)) }

func noun(on op.Service[keyring]) op.Noun {
	return op.Noun{
		Name:    "secret",
		Area:    op.System,
		Summary: locale.Key("secret-summary"),
		Declare: func() []op.Operation {
			return []op.Operation{list(on), get(on), set(on), remove(on), collections(on)}
		},
	}
}

type Item struct {
	Path       string            `json:"path"`
	Collection string            `json:"collection"`
	Label      string            `json:"label"`
	Attributes map[string]string `json:"attributes"`
	Locked     bool              `json:"locked"`
	Created    time.Time         `json:"created,omitzero"`
	Modified   time.Time         `json:"modified,omitzero"`
}

func (i Item) attributes() string {
	pairs := make([]string, 0, len(i.Attributes))
	for _, name := range slices.Sorted(maps.Keys(i.Attributes)) {
		pairs = append(pairs, attribute{name, i.Attributes[name]}.String())
	}
	return strings.Join(pairs, " ")
}

var itemFields = op.Fields[Item]{
	{Label: "secret-label-label", Value: func(i Item) op.Value { return op.Text(i.Label) }},
	{Label: "ctl-label-modified", Value: func(i Item) op.Value { return op.If(!i.Modified.IsZero(), op.Time(i.Modified.Local())) }},
	{Label: "ctl-label-state", Value: func(i Item) op.Value { return lockState(i.Locked) }},
	{Label: "ctl-label-path", Value: func(i Item) op.Value { return op.Text(i.Path).In(op.Muted) }},
	{Label: "secret-label-attributes", Value: func(i Item) op.Value { return op.Text(i.attributes()).In(op.Muted) }},
}

func lockState(locked bool) op.Value {
	if locked {
		return op.Message(locale.Key("secret-locked")).In(op.Warn)
	}
	return op.Message(locale.Key("secret-unlocked"))
}

type listParams struct {
	Query      string
	Collection string
}

func list(on op.Service[keyring]) op.Operation {
	return op.New(on, op.Spec[keyring, listParams, []Item]{
		Verb: "list", Effect: op.Read,
		Summary: locale.Key("secret-list"),
		Help:    locale.Key("secret-list-help"),
		Params: func(p *listParams) []op.Param {
			return []op.Param{
				op.OptionalArg("query", &p.Query, locale.Key("secret-list-query")),
				op.Flag("collection", &p.Collection, locale.Key("secret-list-collection")).Short('c').
					Completing(op.CompletingFrom(on, collectionCandidates)),
			}
		},
		Run: func(ctx context.Context, k keyring, p listParams) ([]Item, error) {
			return itemsOf(ctx, k, p)
		},
		View: itemFields.Table(locale.Key("secret-list-empty"), nil),
	})
}

// quoted is a name a person gave, as a message repeats it.
func quoted(name string) locale.Arg { return locale.Str("name", strconv.Quote(name)) }

func itemsOf(ctx context.Context, k keyring, p listParams) ([]Item, error) {
	items, err := k.Items(ctx, p.Query)
	if err != nil || p.Collection == "" {
		return items, err
	}
	held, err := k.Collections(ctx)
	if err != nil {
		return nil, err
	}
	named := func(c Collection) bool { return c.Path == p.Collection || strings.EqualFold(c.Label, p.Collection) }
	held = slices.DeleteFunc(held, func(c Collection) bool { return !named(c) })
	if len(held) == 0 {
		return nil, locale.Fail("secret-error-no-collection", quoted(p.Collection))
	}
	return slices.DeleteFunc(items, func(i Item) bool {
		return !slices.ContainsFunc(held, func(c Collection) bool { return c.Path == i.Collection })
	}), nil
}

type Value struct {
	Item  string `json:"item"`
	Value Held   `json:"value"`
}

// Held is what a secret holds, which need not be text.
type Held string

// MarshalText fails for bytes that JSON cannot hold.
func (h Held) MarshalText() ([]byte, error) {
	if !utf8.ValidString(string(h)) {
		return nil, locale.Fail("secret-error-not-text")
	}
	return []byte(h), nil
}

type itemParams struct{ Item string }

func (p *itemParams) param(on op.Service[keyring]) op.Param {
	return op.Arg("item", &p.Item, locale.Key("secret-param-item")).
		Completing(op.CompletingFrom(on, itemCandidates))
}

func get(on op.Service[keyring]) op.Operation {
	return op.New(on, op.Spec[keyring, itemParams, Value]{
		Verb: "get", Effect: op.Read, WaitsForUser: true,
		Summary: locale.Key("secret-get"),
		Help:    locale.Key("secret-get-help"),
		Params:  func(p *itemParams) []op.Param { return []op.Param{p.param(on)} },
		Run: func(ctx context.Context, k keyring, p itemParams) (Value, error) {
			path, err := pathOf(ctx, k, p.Item)
			if err != nil {
				return Value{}, err
			}
			value, err := k.Read(ctx, path)
			return Value{Item: path, Value: Held(value)}, err
		},
		View: func(v Value) op.Document { return op.Document{op.Raw(string(v.Value))} },
	})
}

type attribute struct{ name, value string }

func (a attribute) String() string { return a.name + "=" + a.value }

func (a *attribute) UnmarshalText(text []byte) error {
	name, value, ok := strings.Cut(string(text), "=")
	if !ok || name == "" {
		return locale.Fail("secret-error-not-attribute", quoted(string(text)))
	}
	*a = attribute{name, value}
	return nil
}

type setParams struct {
	Label      string
	Value      op.Secret
	Attributes []attribute
}

type Stored struct {
	Label      string            `json:"label"`
	Attributes map[string]string `json:"attributes"`
}

func set(on op.Service[keyring]) op.Operation {
	return op.New(on, op.Spec[keyring, setParams, Stored]{
		Verb: "set", Effect: op.Write, WaitsForUser: true,
		Summary: locale.Key("secret-set"),
		Help:    locale.Key("secret-set-help"),
		Examples: []op.Example{
			{Args: `"Router" -`, Does: locale.Key("secret-set-example-1")},
			{Args: `"GitHub token" - --attribute service=github`, Does: locale.Key("secret-set-example-2")},
		},
		Params: func(p *setParams) []op.Param {
			return []op.Param{
				op.Arg("label", &p.Label, locale.Key("secret-set-label")),
				op.Arg("value", &p.Value, locale.Key("secret-set-value")),
				op.Flag("attribute", &p.Attributes, locale.Key("secret-set-attribute")).Short('a'),
			}
		},
		Run: func(ctx context.Context, k keyring, p setParams) (Stored, error) {
			if p.Label == "" {
				return Stored{}, op.Fail(op.Misused, "secret-error-empty-label")
			}
			stored := Stored{Label: p.Label, Attributes: make(map[string]string, len(p.Attributes))}
			for _, a := range p.Attributes {
				stored.Attributes[a.name] = a.value
			}
			return stored, k.Store(ctx, stored, string(p.Value))
		},
		View: func(s Stored) op.Document {
			return op.Answer(op.Text(s.Label), op.Message(locale.Key("secret-kept")).In(op.Good))
		},
	})
}

type Removed struct {
	Item string `json:"item"`
}

func remove(on op.Service[keyring]) op.Operation {
	return op.New(on, op.Spec[keyring, itemParams, Removed]{
		Verb: "remove", Effect: op.Destructive, WaitsForUser: true,
		Summary: locale.Key("secret-remove"),
		Params:  func(p *itemParams) []op.Param { return []op.Param{p.param(on)} },
		Confirm: func(p itemParams) locale.Text { return locale.Say("secret-remove-confirm", quoted(p.Item)) },
		Run: func(ctx context.Context, k keyring, p itemParams) (Removed, error) {
			path, err := pathOf(ctx, k, p.Item)
			if err != nil {
				return Removed{}, err
			}
			return Removed{Item: path}, k.Remove(ctx, path)
		},
		View: func(r Removed) op.Document {
			return op.Answer(op.Text(r.Item), op.Message(locale.Key("secret-deleted")))
		},
	})
}

func pathOf(ctx context.Context, k keyring, item string) (string, error) {
	if strings.HasPrefix(item, "/") {
		return item, nil
	}
	path, err := pathLabelled(ctx, k, item)
	if path != "" || err != nil {
		return path, err
	}
	held, err := k.Collections(ctx)
	if err != nil {
		return "", err
	}
	for _, c := range held {
		if !c.Locked {
			continue
		}
		if err := k.Unlock(ctx, c.Path); err != nil {
			return "", err
		}
		path, err := pathLabelled(ctx, k, item)
		if path != "" || err != nil {
			return path, err
		}
	}
	return "", locale.Fail("secret-error-no-secret", quoted(item))
}

func pathLabelled(ctx context.Context, k keyring, label string) (string, error) {
	items, err := k.Items(ctx, label)
	if err != nil {
		return "", err
	}
	items = slices.DeleteFunc(items, func(i Item) bool { return !strings.EqualFold(i.Label, label) })
	switch len(items) {
	case 0:
		return "", nil
	case 1:
		return items[0].Path, nil
	default:
		return "", locale.Fail("secret-error-several-secrets", quoted(label), locale.Int("count", len(items)))
	}
}

func itemCandidates(ctx context.Context, k keyring) ([]op.Candidate, error) {
	items, err := k.Items(ctx, "")
	if err != nil {
		return nil, err
	}
	candidates := make([]op.Candidate, len(items))
	for i, item := range items {
		candidates[i] = op.Candidate{Value: item.Path, Help: locale.Verbatim(item.Label)}
	}
	return candidates, nil
}

type Collection struct {
	Path   string `json:"path"`
	Label  string `json:"label"`
	Locked bool   `json:"locked"`
	Items  int    `json:"items"`
}

var collectionFields = op.Fields[Collection]{
	{Label: "secret-label-label", Value: func(c Collection) op.Value { return op.Text(c.Label) }},
	{Label: "secret-label-secrets", Value: func(c Collection) op.Value { return op.Count(c.Items) }},
	{Label: "ctl-label-state", Value: func(c Collection) op.Value { return lockState(c.Locked) }},
	{Label: "ctl-label-path", Value: func(c Collection) op.Value { return op.Text(c.Path).In(op.Muted) }},
}

func collections(on op.Service[keyring]) op.Operation {
	return op.New(on, op.Spec[keyring, op.None, []Collection]{
		Verb: "collections", Effect: op.Read,
		Summary: locale.Key("secret-collections"),
		Run:     func(ctx context.Context, k keyring, _ op.None) ([]Collection, error) { return k.Collections(ctx) },
		View:    collectionFields.Table(locale.Key("secret-collections-empty"), nil),
	})
}

func collectionCandidates(ctx context.Context, k keyring) ([]op.Candidate, error) {
	collections, err := k.Collections(ctx)
	if err != nil {
		return nil, err
	}
	candidates := make([]op.Candidate, len(collections))
	for i, c := range collections {
		candidates[i] = op.Candidate{Value: c.Path, Help: locale.Verbatim(c.Label)}
	}
	return candidates, nil
}
