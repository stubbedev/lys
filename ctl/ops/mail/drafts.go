package mail

import (
	"cmp"
	"context"
	"slices"
	"strconv"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/named"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailto"
)

func draftParam(on op.Service[mailbox], param op.Param) op.Param {
	return param.Completing(named.Completing(on, func(ctx context.Context, m mailbox) ([]Message, error) {
		return messagesOf(draftsOf(ctx, m, draftsParams{Limit: defaultLimit}))
	}, func(m Message) op.Candidate {
		return op.Candidate{Value: strconv.FormatInt(m.ID, 10), Help: m.Subject}
	}))
}

type draftsParams struct {
	pageParams

	Account string
}

func drafts(on op.Service[mailbox]) op.Operation {
	return op.New(on, op.Spec[mailbox, draftsParams, []Message]{
		Verb: "drafts", Effect: op.Read,
		Summary: "List the drafts, newest first",
		Params: func(p *draftsParams) []op.Param {
			return append([]op.Param{
				accountParam(on, op.OptionalArg("account", &p.Account, accountHelp+", every account unless given")),
			}, p.span(on)...)
		},
		Run: func(ctx context.Context, m mailbox, p draftsParams) ([]Message, error) {
			return messagesOf(draftsOf(ctx, m, p))
		},
		View: messageFields.Table("There are no drafts.", nil),
	})
}

func draftsOf(ctx context.Context, m mailbox, p draftsParams) ([]mailapi.Summary, error) {
	after, err := p.after(ctx, m)
	if err != nil {
		return nil, err
	}
	held, err := foldersOf(ctx, m, p.Account)
	if err != nil {
		return nil, err
	}
	var all []mailapi.Summary
	for _, f := range held {
		if f.Role != mailapi.RoleDrafts {
			continue
		}
		page, err := m.Page(ctx, f.Account, f.Name, p.filter(), after, p.Limit)
		if err != nil {
			return nil, err
		}
		all = append(all, page...)
	}
	slices.SortFunc(all, func(a, b mailapi.Summary) int {
		return cmp.Or(cmp.Compare(b.Date, a.Date), cmp.Compare(b.ID, a.ID))
	})
	return all[:min(len(all), int(p.Limit))], nil
}

type Draft struct {
	ID          int64                `json:"id"`
	Account     string               `json:"account"`
	From        string               `json:"from"`
	To          []mailapi.Address    `json:"to"`
	Cc          []mailapi.Address    `json:"cc"`
	Bcc         []mailapi.Address    `json:"bcc"`
	Subject     string               `json:"subject"`
	Text        string               `json:"text"`
	HTML        string               `json:"html,omitempty"`
	Attachments []mailapi.Attachment `json:"attachments"`
}

var draftFields = op.Fields[Draft]{
	{Label: "From", Value: func(d Draft) op.Value { return op.Text(d.From) }},
	{Label: "To", Value: func(d Draft) op.Value { return op.Text(mailto.Format(d.To)) }},
	{Label: "Cc", Value: func(d Draft) op.Value { return op.Text(mailto.Format(d.Cc)) }},
	{Label: "Bcc", Value: func(d Draft) op.Value { return op.Text(mailto.Format(d.Bcc)) }},
	{Label: "Subject", Value: func(d Draft) op.Value { return op.Text(d.Subject) }},
}

func (d Draft) view() op.Document {
	return append(append(draftFields.Record(d), op.Prose(d.Text)), attached(d.Attachments)...)
}

func draft(on op.Service[mailbox]) op.Operation {
	return op.New(on, op.Spec[mailbox, int64, Draft]{
		Verb: "draft", Effect: op.Read,
		Summary: "Print a draft",
		Help:    "open opens it in the mail client, to go on with it.",
		Params: func(message *int64) []op.Param {
			return []op.Param{draftParam(on, op.Arg("message", message, "The number of a draft, as drafts shows it"))}
		},
		Run: func(ctx context.Context, m mailbox, message int64) (Draft, error) {
			held, err := m.Draft(ctx, message)
			return Draft{
				ID: message, Account: held.Draft.Account, From: held.Draft.From,
				To: held.Draft.To, Cc: held.Draft.Cc, Bcc: held.Draft.Bcc, Subject: held.Draft.Subject,
				Text: held.Draft.Text, HTML: held.Draft.HTML, Attachments: held.Attachments,
			}, err
		},
		View: Draft.view,
	})
}

// Kept is a draft that was saved, with the number 0 when its server does not
// tell which message it became.
type Kept struct {
	ID       int64    `json:"id"`
	Problems []string `json:"problems"`
}

func (k Kept) view() op.Document {
	said := []op.Value{op.Text("saved").In(op.Good)}
	if k.ID != 0 {
		said = append(said, op.Count(k.ID))
	}
	return withProblems(op.Answer(said...), k.Problems)
}

func saveDraft(on op.Service[mailbox]) op.Operation {
	return op.New(on, op.Spec[mailbox, letterParams, Kept]{
		Verb: "save-draft", Effect: op.Write,
		Summary: "Keep a message as a draft, without sending it",
		Examples: []op.Example{
			{Args: `ann@example.org --subject "The report" --text "Nearly done."`, Does: "begin a message to go on with later"},
			{Args: `ann@example.org --text "Done." --replaces 4711`, Does: "write a draft anew"},
		},
		Params: func(p *letterParams) []op.Param { return p.params(on, op.OptionalArg("to", &p.To, addressHelp)) },
		Run: func(ctx context.Context, m mailbox, p letterParams) (Kept, error) {
			from, err := identityOf(ctx, m, p.From)
			if err != nil {
				return Kept{}, err
			}
			return sealed(p.writing, p.message(from), func(message mailapi.Draft) (Kept, error) {
				saved, err := m.SaveDraft(ctx, message)
				return Kept{ID: saved.ID, Problems: saved.Problems}, err
			})
		},
		View: Kept.view,
	})
}
