// Package clipboard is the operations on the clipboard and what the shell
// remembers of it. Only get and list tell what an entry holds.
package clipboard

import (
	"context"
	"iter"
	"strconv"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/distinct"
	"github.com/stubbedev/lys/ctl/ops/internal/named"
	"github.com/stubbedev/lys/shell/service/clipboardipc"
)

// Noun is `lysctl clipboard`.
func Noun(c *dial.Connections) op.Noun { return noun(onClipboard1(c)) }

func noun(on op.Service[clipboard]) op.Noun {
	return op.Noun{
		Name:    "clipboard",
		Area:    op.Media,
		Summary: locale.Key("clipboard-summary"),
		Declare: func() []op.Operation {
			return []op.Operation{
				list(on), status(on), get(on), copyText(on),
				change(on, "restore", locale.Key("clipboard-restore"), locale.Key("clipboard-restore-help"), clipboard.CopyEntry),
				change(on, "pin", locale.Key("clipboard-pin"), nil, clipboard.Pin),
				change(on, "unpin", locale.Key("clipboard-unpin"), nil, clipboard.Unpin),
				remove(on), clearUnpinned(on), watch(on),
			}
		},
	}
}

var entryFields = op.Fields[clipboardipc.Entry]{
	{Label: "ctl-label-id", Value: func(e clipboardipc.Entry) op.Value { return op.Text(e.ID) }},
	{Label: "ctl-label-kind", Value: func(e clipboardipc.Entry) op.Value { return op.Text(e.Kind) }},
	{Label: "ctl-label-size", Value: func(e clipboardipc.Entry) op.Value { return op.Bytes(e.Size) }},
	{Label: "clipboard-label-pinned", Value: func(e clipboardipc.Entry) op.Value { return op.YesNo(e.Pinned) }},
	{Label: "ctl-label-type", Value: func(e clipboardipc.Entry) op.Value { return op.Text(e.Mime).In(op.Muted) }},
	{Label: "clipboard-label-preview", Value: func(e clipboardipc.Entry) op.Value { return op.Text(e.Preview) }},
}

type listParams struct {
	Kind  clipboardipc.Kind
	Limit uint32
}

const defaultLimit = 20

func list(on op.Service[clipboard]) op.Operation {
	return op.New(on, op.Spec[clipboard, listParams, []clipboardipc.Entry]{
		Verb: "list", Effect: op.Read,
		Summary: locale.Key("clipboard-list"),
		Help:    locale.Key("clipboard-list-help"),
		Examples: []op.Example{
			{Args: "--kind image -n 1", Does: locale.Key("clipboard-list-example-1")},
		},
		Params: func(p *listParams) []op.Param {
			p.Limit = defaultLimit
			return []op.Param{
				op.Flag("kind", &p.Kind, locale.Key("clipboard-list-kind")).Short('k'),
				op.Flag("limit", &p.Limit, locale.Key("clipboard-list-limit")).Short('n'),
			}
		},
		Run: func(ctx context.Context, c clipboard, p listParams) ([]clipboardipc.Entry, error) {
			return clipboardipc.Newest(ctx, c.List, p.Kind, p.Limit)
		},
		View: entryFields.Table(locale.Key("clipboard-list-empty"), nil),
	})
}

type entryParams struct{ ID string }

func (p *entryParams) param(on op.Service[clipboard]) op.Param {
	return op.Arg("id", &p.ID, locale.Key("clipboard-param-id")).Completing(named.Completing(on,
		func(ctx context.Context, c clipboard) ([]clipboardipc.Entry, error) {
			return c.List(ctx, clipboardipc.All)
		},
		func(e clipboardipc.Entry) op.Candidate {
			return op.Candidate{Value: e.ID, Help: locale.Verbatim(e.Mime + ", " + op.Bytes(e.Size).Text)}
		}))
}

// Held is what an entry holds.
type Held struct {
	ID string `json:"id"`
	op.Content
}

// Picture is an image that was copied.
func (h Held) Picture() (image []byte, beside any, err error) {
	return h.Data, Held{ID: h.ID}, nil
}

func get(on op.Service[clipboard]) op.Operation {
	return op.New(on, op.Spec[clipboard, entryParams, Held]{
		Verb: "get", Effect: op.Read,
		Summary:  locale.Key("clipboard-get"),
		Help:     locale.Key("ctl-content-help"),
		Examples: []op.Example{{Args: "12 > picture.png", Does: locale.Key("clipboard-get-example-1")}},
		Params:   func(p *entryParams) []op.Param { return []op.Param{p.param(on)} },
		Run: func(ctx context.Context, c clipboard, p entryParams) (Held, error) {
			data, err := c.Read(ctx, p.ID)
			return Held{ID: p.ID, Content: op.ContentOf(data)}, err
		},
		View: func(h Held) op.Document { return h.Raw() },
	})
}

type copyParams struct{ Text string }

func copyText(on op.Service[clipboard]) op.Operation {
	return op.New(on, op.Spec[clipboard, copyParams, op.None]{
		Verb: "copy", Effect: op.Write,
		Summary: locale.Key("clipboard-copy"),
		Help:    locale.Key("clipboard-copy-help"),
		Examples: []op.Example{
			{Args: `"See you at 8"`, Does: locale.Key("clipboard-copy-example-1")},
			{Args: "- < notes.txt", Does: locale.Key("clipboard-copy-example-2")},
		},
		Params: func(p *copyParams) []op.Param {
			return []op.Param{op.Arg("text", &p.Text, locale.Key("clipboard-copy-text")).OrStdin()}
		},
		Run: func(ctx context.Context, c clipboard, p copyParams) (op.None, error) {
			return op.None{}, c.Copy(ctx, p.Text)
		},
		View: op.Done,
	})
}

func change(on op.Service[clipboard], verb string, summary, help locale.Text, do func(clipboard, context.Context, string) error) op.Operation {
	return op.New(on, op.Spec[clipboard, entryParams, op.None]{
		Verb: verb, Effect: op.Write,
		Summary: summary, Help: help,
		Params: func(p *entryParams) []op.Param { return []op.Param{p.param(on)} },
		Run: func(ctx context.Context, c clipboard, p entryParams) (op.None, error) {
			return op.None{}, do(c, ctx, p.ID)
		},
		View: op.Done,
	})
}

func remove(on op.Service[clipboard]) op.Operation {
	return op.New(on, op.Spec[clipboard, entryParams, op.None]{
		Verb: "remove", Effect: op.Destructive,
		Summary: locale.Key("clipboard-remove"),
		Params:  func(p *entryParams) []op.Param { return []op.Param{p.param(on)} },
		Confirm: func(p entryParams) locale.Text {
			return locale.Say("clipboard-remove-confirm", locale.Str("id", strconv.Quote(p.ID)))
		},
		Run: func(ctx context.Context, c clipboard, p entryParams) (op.None, error) {
			return op.None{}, c.Remove(ctx, p.ID)
		},
		View: op.Done,
	})
}

func clearUnpinned(on op.Service[clipboard]) op.Operation {
	return op.New(on, op.Spec[clipboard, op.None, op.None]{
		Verb: "clear", Effect: op.Destructive,
		Summary: locale.Key("clipboard-clear"),
		Confirm: func(op.None) locale.Text { return locale.Key("clipboard-clear-confirm") },
		Run:     func(ctx context.Context, c clipboard, _ op.None) (op.None, error) { return op.None{}, c.Clear(ctx) },
		View:    op.Done,
	})
}

// Status is how much the clipboard remembers.
type Status struct {
	Entries uint32 `json:"entries"`
}

func (s Status) view() op.Document { return op.Answer(op.Count(s.Entries)) }

func status(on op.Service[clipboard]) op.Operation {
	return op.New(on, op.Spec[clipboard, op.None, Status]{
		Verb: "status", Effect: op.Read,
		Summary: locale.Key("clipboard-status"),
		Run: func(ctx context.Context, c clipboard, _ op.None) (Status, error) {
			n, err := c.Count(ctx)
			return Status{Entries: n}, err
		},
		View: Status.view,
	})
}

func watch(on op.Service[clipboard]) op.Operation {
	return op.Watch(on, op.WatchSpec[clipboard, op.None, Status]{
		Verb:    "watch",
		Summary: locale.Key("clipboard-watch"),
		Run: func(ctx context.Context, c clipboard, _ op.None) iter.Seq2[Status, error] {
			return distinct.Of(c.Follow(ctx), func(n uint32) Status { return Status{Entries: n} })
		},
		View: Status.view,
	})
}
