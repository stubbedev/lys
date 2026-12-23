package mail

import (
	"context"
	"fmt"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/mail/mailapi"
)

func count(messages int) string {
	if messages == 1 {
		return "1 message"
	}
	return fmt.Sprintf("%d messages", messages)
}

func messagesParam(on op.Service[mailbox], messages *[]int64) op.Param {
	return messageParam(on, op.Arg("message", messages, "The numbers of the messages, as list and search show them"))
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
		Summary:  "Mark messages read, unread, flagged or unflagged",
		Examples: []op.Example{{Args: "read 4711 4712", Does: "mark two messages read"}},
		Params: func(p *Marked) []op.Param {
			return []op.Param{op.Arg("mark", &p.Mark, "What to mark them"), messagesParam(on, &p.Messages)}
		},
		Run: func(ctx context.Context, m mailbox, p Marked) (Marked, error) {
			return p, p.Mark.put(ctx, m, p.Messages)
		},
		View: func(k Marked) op.Document {
			return op.Answer(op.Text(count(len(k.Messages)) + " marked " + string(k.Mark)))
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
	return op.Answer(op.Text(count(len(f.Messages)) + " moved to " + f.Folder))
}

func moveTo(on op.Service[mailbox], verb, summary string, role mailapi.Role) op.Operation {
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
	return moveTo(on, "archive", "Move messages to the archive", mailapi.RoleArchive)
}

func trash(on op.Service[mailbox]) op.Operation {
	return moveTo(on, "trash", "Move messages to the trash", mailapi.RoleTrash)
}

func junk(on op.Service[mailbox]) op.Operation {
	return moveTo(on, "junk", "Move messages to the junk folder", mailapi.RoleJunk)
}

type moveParams struct {
	Folder   string
	Messages []int64
}

func move(on op.Service[mailbox]) op.Operation {
	return op.New(on, op.Spec[mailbox, moveParams, Filed]{
		Verb: "move", Effect: op.Write,
		Summary:  "Move messages to a folder of their account",
		Examples: []op.Example{{Args: "INBOX 4711", Does: "take a message back to the inbox"}},
		Params: func(p *moveParams) []op.Param {
			return []op.Param{
				folderParam(on, op.Arg("folder", &p.Folder, "The name of the folder, as folders shows it"), new(string)),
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
		Summary: "Delete messages for good, past the trash",
		Params:  func(messages *[]int64) []op.Param { return []op.Param{messagesParam(on, messages)} },
		Confirm: func(messages []int64) string { return fmt.Sprintf("Delete %s for good?", count(len(messages))) },
		Run: func(ctx context.Context, m mailbox, messages []int64) (Deleted, error) {
			return Deleted{Messages: messages}, m.Delete(ctx, messages)
		},
		View: func(d Deleted) op.Document { return op.Answer(op.Text(count(len(d.Messages)) + " deleted")) },
	})
}
