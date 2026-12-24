package mailbus

import (
	"github.com/stubbedev/lys/mail/body"
	"github.com/stubbedev/lys/mail/envelope"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/store"
)

var flagNames = []struct {
	flag store.Flags
	name mailapi.Flag
}{
	{store.FlagSeen, mailapi.FlagSeen},
	{store.FlagAnswered, mailapi.FlagAnswered},
	{store.FlagFlagged, mailapi.FlagFlagged},
	{store.FlagDraft, mailapi.FlagDraft},
	{store.FlagDeleted, mailapi.FlagDeleted},
}

func flags(f store.Flags) []mailapi.Flag {
	out := make([]mailapi.Flag, 0, len(flagNames))
	for _, n := range flagNames {
		if f&n.flag != 0 {
			out = append(out, n.name)
		}
	}
	return out
}

func summary(m store.Summary) mailapi.Summary {
	return mailapi.Summary{
		ID: int64(m.ID), Thread: int64(m.Thread), Date: m.Date.Unix(), Account: m.AccountName, Folder: m.FolderName,
		FromName: m.From.Name, FromAddr: m.From.Addr, Subject: m.Subject, Snippet: m.Snippet, Flags: flags(m.Flags),
		Attachments: m.Attachments,
	}
}

func summaries(list []store.Summary) []mailapi.Summary {
	out := make([]mailapi.Summary, len(list))
	for i, m := range list {
		out[i] = summary(m)
	}
	return out
}

func addresses(list []envelope.Address) []mailapi.Address {
	out := make([]mailapi.Address, len(list))
	for i, a := range list {
		out[i] = mailapi.Address(a)
	}
	return out
}

func attachments(list []body.Attachment) []mailapi.Attachment {
	out := make([]mailapi.Attachment, len(list))
	for i, a := range list {
		out[i] = mailapi.Attachment{Part: a.Part, Type: a.Type, Name: a.Name, Size: a.Size, ContentID: a.ContentID}
	}
	return out
}

func wireBody(b body.Body) mailapi.Body {
	return mailapi.Body{Text: b.Text, HTML: b.HTML, Attachments: attachments(b.Attachments)}
}
