package mailbus

import (
	"github.com/stubbedev/lys/mail/body"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/store"
)

var flagNames = []struct {
	flag store.Flags
	name string
}{
	{store.FlagSeen, "seen"},
	{store.FlagAnswered, "answered"},
	{store.FlagFlagged, "flagged"},
	{store.FlagDraft, "draft"},
	{store.FlagDeleted, "deleted"},
}

func flags(f store.Flags) []string {
	out := make([]string, 0, len(flagNames))
	for _, n := range flagNames {
		if f&n.flag != 0 {
			out = append(out, n.name)
		}
	}
	return out
}

func summary(m store.Summary) mailapi.Summary {
	return mailapi.Summary{
		ID: int64(m.ID), Thread: int64(m.Thread), Date: m.Date.Unix(),
		FromName: m.From.Name, FromAddr: m.From.Addr, Subject: m.Subject, Snippet: m.Snippet, Flags: flags(m.Flags),
	}
}

func summaries(list []store.Summary) []mailapi.Summary {
	out := make([]mailapi.Summary, len(list))
	for i, m := range list {
		out[i] = summary(m)
	}
	return out
}

func addresses(list []store.Address) []mailapi.Address {
	out := make([]mailapi.Address, len(list))
	for i, a := range list {
		out[i] = mailapi.Address(a)
	}
	return out
}

func attachments(list []body.Attachment) []mailapi.Attachment {
	out := make([]mailapi.Attachment, len(list))
	for i, a := range list {
		out[i] = mailapi.Attachment(a)
	}
	return out
}

func wireBody(b body.Body) mailapi.Body {
	return mailapi.Body{Text: b.Text, HTML: b.HTML, Attachments: attachments(b.Attachments)}
}
