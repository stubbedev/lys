// Package clipboard is the operations on the clipboard and what the shell
// remembers of it. Only get and list tell what an entry holds.
package clipboard

import (
	"context"
	"fmt"
	"iter"
	"strings"
	"unicode/utf8"

	"github.com/stubbedev/lys/ctl/dial"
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
		Summary: "The clipboard, and what it remembers",
		Declare: func() []op.Operation {
			return []op.Operation{
				list(on), status(on), get(on), copyText(on),
				change(on, "restore", "Put an entry back on the clipboard",
					"An entry comes back in the type that list shows, and a text in every type of text. It is on the clipboard once the command is done.",
					clipboard.CopyEntry),
				change(on, "pin", "Keep an entry until it is unpinned or removed", "", clipboard.Pin),
				change(on, "unpin", "Let an entry make way for newer ones again", "", clipboard.Unpin),
				remove(on), clearUnpinned(on), watch(on),
			}
		},
	}
}

var entryFields = op.Fields[clipboardipc.Entry]{
	{Label: "ID", Value: func(e clipboardipc.Entry) op.Value { return op.Text(e.ID) }},
	{Label: "Kind", Value: func(e clipboardipc.Entry) op.Value { return op.Text(e.Kind) }},
	{Label: "Size", Value: func(e clipboardipc.Entry) op.Value { return op.Bytes(e.Size) }},
	{Label: "Pinned", Value: func(e clipboardipc.Entry) op.Value { return op.YesNo(e.Pinned) }},
	{Label: "Type", Value: func(e clipboardipc.Entry) op.Value { return op.Text(e.Mime).In(op.Muted) }},
	{Label: "Preview", Value: func(e clipboardipc.Entry) op.Value { return op.Text(e.Preview) }},
}

type listParams struct {
	Kind  clipboardipc.Kind
	Limit uint32
}

const defaultLimit = 20

func list(on op.Service[clipboard]) op.Operation {
	return op.New(on, op.Spec[clipboard, listParams, []clipboardipc.Entry]{
		Verb: "list", Effect: op.Read,
		Summary: "List what the clipboard remembers, newest first",
		Help:    "The preview is the start of a text on one line, or the paths of files; get prints all that an entry holds. An ID is good until the shell restarts. What a password manager marks as secret is not remembered.",
		Examples: []op.Example{
			{Args: "--kind image -n 1", Does: "show the last image that was copied"},
		},
		Params: func(p *listParams) []op.Param {
			p.Limit = defaultLimit
			return []op.Param{
				op.Flag("kind", &p.Kind, "Only entries of this kind").Short('k'),
				op.Flag("limit", &p.Limit, "How many entries to list").Short('n'),
			}
		},
		Run: func(ctx context.Context, c clipboard, p listParams) ([]clipboardipc.Entry, error) {
			return clipboardipc.Newest(ctx, c.List, p.Kind, p.Limit)
		},
		View: entryFields.Table("The clipboard remembers nothing.", nil),
	})
}

type entryParams struct{ ID string }

func (p *entryParams) param(on op.Service[clipboard]) op.Param {
	return op.Arg("id", &p.ID, "The ID of an entry, as list shows it").Completing(named.Completing(on,
		func(ctx context.Context, c clipboard) ([]clipboardipc.Entry, error) {
			return c.List(ctx, clipboardipc.All)
		},
		func(e clipboardipc.Entry) op.Candidate {
			return op.Candidate{Value: e.ID, Help: e.Mime + ", " + op.Bytes(e.Size).Text}
		}))
}

// Content is what an entry holds: a text, or data that is none.
type Content struct {
	ID   string `json:"id"`
	Text string `json:"text,omitzero"`
	Data []byte `json:"data,omitzero"`
}

func (c Content) view() op.Document {
	if c.Data != nil {
		return op.Document{op.Raw(c.Data)}
	}
	return op.Document{op.Raw(c.Text)}
}

func get(on op.Service[clipboard]) op.Operation {
	return op.New(on, op.Spec[clipboard, entryParams, Content]{
		Verb: "get", Effect: op.Read,
		Summary:  "Print what an entry holds",
		Help:     "It is printed byte for byte, an image too. In JSON it is text, or base64 data when it is no UTF-8 text.",
		Examples: []op.Example{{Args: "12 > picture.png", Does: "save an image that was copied"}},
		Params:   func(p *entryParams) []op.Param { return []op.Param{p.param(on)} },
		Run: func(ctx context.Context, c clipboard, p entryParams) (Content, error) {
			data, err := c.Read(ctx, p.ID)
			if err != nil {
				return Content{}, err
			}
			if utf8.Valid(data) {
				return Content{ID: p.ID, Text: string(data)}, nil
			}
			return Content{ID: p.ID, Data: data}, nil
		},
		View: Content.view,
	})
}

type copyParams struct{ Text string }

func copyText(on op.Service[clipboard]) op.Operation {
	return op.New(on, op.Spec[clipboard, copyParams, op.None]{
		Verb: "copy", Effect: op.Write,
		Summary: "Put a text on the clipboard",
		Help:    "It stays there after the command is done. Standard input is copied as it is, with the end of its last line.",
		Examples: []op.Example{
			{Args: `"See you at 8"`, Does: "copy a text"},
			{Args: "- < notes.txt", Does: "copy what a file holds"},
		},
		Params: func(p *copyParams) []op.Param {
			return []op.Param{op.Arg("text", &p.Text, "The text, or - to read it from standard input").OrStdin()}
		},
		Run: func(ctx context.Context, c clipboard, p copyParams) (op.None, error) {
			if !utf8.ValidString(p.Text) || strings.ContainsRune(p.Text, 0) {
				return op.None{}, op.Errorf(op.Misused, "TEXT: it is not UTF-8 text")
			}
			return op.None{}, c.Copy(ctx, p.Text)
		},
		View: op.Done,
	})
}

func change(on op.Service[clipboard], verb, summary, help string, do func(clipboard, context.Context, string) error) op.Operation {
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
		Summary: "Forget an entry, pinned or not",
		Params:  func(p *entryParams) []op.Param { return []op.Param{p.param(on)} },
		Confirm: func(p entryParams) string { return fmt.Sprintf("Forget the clipboard entry %q for good?", p.ID) },
		Run: func(ctx context.Context, c clipboard, p entryParams) (op.None, error) {
			return op.None{}, c.Remove(ctx, p.ID)
		},
		View: op.Done,
	})
}

func clearUnpinned(on op.Service[clipboard]) op.Operation {
	return op.New(on, op.Spec[clipboard, op.None, op.None]{
		Verb: "clear", Effect: op.Destructive,
		Summary: "Forget every entry that is not pinned",
		Confirm: func(op.None) string { return "Forget every clipboard entry that is not pinned for good?" },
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
		Summary: "Print how many entries the clipboard remembers",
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
		Summary: "Print how many entries the clipboard remembers, and whenever that changes",
		Run: func(ctx context.Context, c clipboard, _ op.None) iter.Seq2[Status, error] {
			return distinct.Of(c.Follow(ctx), func(n uint32) Status { return Status{Entries: n} })
		},
		View: Status.view,
	})
}
