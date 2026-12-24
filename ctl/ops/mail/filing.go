package mail

import (
	"context"

	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/mail/mailapi"
)

func messagesParam(on op.Service[mailbox], messages *[]int64) op.Param {
	return messageParam(on, op.Arg("message", messages, locale.Key("mail-param-messages")))
}

type Mark string

const (
	MarkRead      Mark = "read"
	MarkUnread    Mark = "unread"
	MarkFlagged   Mark = "flagged"
	MarkUnflagged Mark = "unflagged"
)

func (Mark) Values() []string {
	return []string{string(MarkRead), string(MarkUnread), string(MarkFlagged), string(MarkUnflagged)}
}

// done is what a person is told of messages marked k.
func (k Mark) done() locale.Key {
	switch k {
	case MarkRead:
		return "mail-marked-read"
	case MarkUnread:
		return "mail-marked-unread"
	case MarkFlagged:
		return "mail-marked-flagged"
	default:
		return "mail-marked-unflagged"
	}
}

func (k Mark) put(ctx context.Context, m mailbox, messages []int64) error {
	switch k {
	case MarkRead, MarkUnread:
		return m.MarkRead(ctx, messages, k == MarkRead)
	default:
		return m.Flag(ctx, messages, k == MarkFlagged)
	}
}

type Marked struct {
	Messages []int64 `json:"messages"`
	Mark     Mark    `json:"mark"`
}

func mark(on op.Service[mailbox]) op.Operation {
	return op.New(on, op.Spec[mailbox, Marked, Marked]{
		Verb: "mark", Effect: op.Write,
		Summary:  locale.Key("mail-mark"),
		Examples: []op.Example{{Args: "read 4711 4712", Does: locale.Key("mail-mark-example-1")}},
		Params: func(p *Marked) []op.Param {
			return []op.Param{op.Arg("mark", &p.Mark, locale.Key("mail-mark-mark")), messagesParam(on, &p.Messages)}
		},
		Run: func(ctx context.Context, m mailbox, p Marked) (Marked, error) {
			return p, p.Mark.put(ctx, m, p.Messages)
		},
		View: func(k Marked) op.Document {
			return op.Answer(op.Message(locale.Say(k.Mark.done(), locale.Int("count", len(k.Messages)))))
		},
	})
}

type Filed struct {
	Folder   string  `json:"folder"`
	Messages []Moved `json:"messages"`
}

type Moved struct {
	ID   int64  `json:"id"`
	From string `json:"from"`
}

func filed(folder string, moved []mailapi.Moved, err error) (Filed, error) {
	if err != nil {
		return Filed{}, err
	}
	f := Filed{Folder: folder, Messages: make([]Moved, len(moved))}
	for i, m := range moved {
		f.Messages[i] = Moved(m)
	}
	return f, nil
}

func (f Filed) view() op.Document {
	return op.Answer(op.Message(locale.Say("mail-moved", locale.Int("count", len(f.Messages)), locale.Str("folder", f.Folder))))
}

func moveTo(on op.Service[mailbox], verb string, summary locale.Text, role mailapi.Role) op.Operation {
	return op.New(on, op.Spec[mailbox, []int64, Filed]{
		Verb: verb, Effect: op.Write,
		Summary: summary,
		Params:  func(messages *[]int64) []op.Param { return []op.Param{messagesParam(on, messages)} },
		Run: func(ctx context.Context, m mailbox, messages []int64) (Filed, error) {
			moved, err := m.MoveTo(ctx, messages, role)
			return filed(string(role), moved, err)
		},
		View: Filed.view,
	})
}

func archive(on op.Service[mailbox]) op.Operation {
	return moveTo(on, "archive", locale.Key("mail-archive"), mailapi.RoleArchive)
}

func trash(on op.Service[mailbox]) op.Operation {
	return moveTo(on, "trash", locale.Key("mail-trash"), mailapi.RoleTrash)
}

func junk(on op.Service[mailbox]) op.Operation {
	return moveTo(on, "junk", locale.Key("mail-junk"), mailapi.RoleJunk)
}

type moveParams struct {
	Folder   string
	Messages []int64
}

func move(on op.Service[mailbox]) op.Operation {
	return op.New(on, op.Spec[mailbox, moveParams, Filed]{
		Verb: "move", Effect: op.Write,
		Summary:  locale.Key("mail-move"),
		Examples: []op.Example{{Args: "INBOX 4711", Does: locale.Key("mail-move-example-1")}},
		Params: func(p *moveParams) []op.Param {
			return []op.Param{
				folderParam(on, op.Arg("folder", &p.Folder, locale.Key("mail-move-folder")), new(string)),
				messagesParam(on, &p.Messages),
			}
		},
		Run: func(ctx context.Context, m mailbox, p moveParams) (Filed, error) {
			moved, err := m.Move(ctx, p.Messages, p.Folder)
			return filed(p.Folder, moved, err)
		},
		View: Filed.view,
	})
}

type Deleted struct {
	Messages []int64 `json:"messages"`
}

func remove(on op.Service[mailbox]) op.Operation {
	return op.New(on, op.Spec[mailbox, []int64, Deleted]{
		Verb: "delete", Effect: op.Destructive,
		Summary: locale.Key("mail-delete"),
		Params:  func(messages *[]int64) []op.Param { return []op.Param{messagesParam(on, messages)} },
		Confirm: func(messages []int64) locale.Text {
			return locale.Say("mail-delete-confirm", locale.Int("count", len(messages)))
		},
		Run: func(ctx context.Context, m mailbox, messages []int64) (Deleted, error) {
			return Deleted{Messages: messages}, m.Delete(ctx, messages)
		},
		View: func(d Deleted) op.Document {
			return op.Answer(op.Message(locale.Say("mail-deleted", locale.Int("count", len(d.Messages)))))
		},
	})
}
