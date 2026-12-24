package mail

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/named"
	"github.com/stubbedev/lys/mail/answer"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailto"
	"github.com/stubbedev/lys/mail/shelf"
)

const (
	defaultLimit = 20
	threadLimit  = 100
)

type Message struct {
	ID          int64           `json:"id"`
	Thread      int64           `json:"thread"`
	Account     string          `json:"account"`
	Date        time.Time       `json:"date"`
	From        mailapi.Address `json:"from"`
	Subject     string          `json:"subject"`
	Snippet     string          `json:"snippet"`
	Unread      bool            `json:"unread"`
	Flagged     bool            `json:"flagged"`
	Attachments bool            `json:"attachments"`
}

func messageOf(s mailapi.Summary) Message {
	return Message{
		ID: s.ID, Thread: s.Thread, Account: s.Account, Date: time.Unix(s.Date, 0).UTC(),
		From:    mailapi.Address{Name: s.FromName, Addr: s.FromAddr},
		Subject: s.Subject, Snippet: s.Snippet, Attachments: s.Attachments,
		Unread: !slices.Contains(s.Flags, mailapi.FlagSeen), Flagged: slices.Contains(s.Flags, mailapi.FlagFlagged),
	}
}

func messagesOf(summaries []mailapi.Summary, err error) ([]Message, error) {
	if err != nil {
		return nil, err
	}
	messages := make([]Message, len(summaries))
	for i, s := range summaries {
		messages[i] = messageOf(s)
	}
	return messages, nil
}

func (m Message) state() string {
	var words []string
	for _, w := range []struct {
		is   bool
		word string
	}{{m.Unread, "unread"}, {m.Flagged, "flagged"}, {m.Attachments, "attachments"}} {
		if w.is {
			words = append(words, w.word)
		}
	}
	return strings.Join(words, ", ")
}

var messageFields = op.Fields[Message]{
	{Label: "Message", Value: func(m Message) op.Value { return op.Count(m.ID) }},
	{Label: "Date", Value: func(m Message) op.Value { return op.Time(m.Date.Local()) }},
	{Label: "From", Value: func(m Message) op.Value { return op.Text(answer.DisplayName(m.From)) }},
	{Label: "Subject", Value: func(m Message) op.Value { return op.Text(m.Subject) }},
	{Label: "State", Value: func(m Message) op.Value { return op.Text(m.state()).In(op.Muted) }},
}

const messageHelp = "The number of a message, as list and search show it"

func messageParam(on op.Service[mailbox], param op.Param) op.Param {
	return param.Completing(named.Completing(on, func(ctx context.Context, m mailbox) ([]Message, error) {
		return messagesOf(m.Inboxes(ctx, mailapi.Filter{}, mailapi.Cursor{}, defaultLimit))
	}, func(m Message) op.Candidate {
		return op.Candidate{Value: strconv.FormatInt(m.ID, 10), Help: answer.DisplayName(m.From) + ": " + m.Subject}
	}))
}

type pageParams struct {
	Unread      bool
	Flagged     bool
	Attachments bool
	Before      int64
	Limit       uint32
}

func (p *pageParams) params(on op.Service[mailbox]) []op.Param {
	return append([]op.Param{
		op.Flag("unread", &p.Unread, "Only unread messages").Short('u'),
		op.Flag("flagged", &p.Flagged, "Only flagged messages").Short('f'),
		op.Flag("attachments", &p.Attachments, "Only messages with attachments"),
	}, p.span(on)...)
}

func (p *pageParams) span(on op.Service[mailbox]) []op.Param {
	p.Limit = defaultLimit
	return []op.Param{
		messageParam(on, op.Flag("before", &p.Before, "Only messages older than this one, to go on where a list ended")),
		op.Flag("limit", &p.Limit, "How many messages to list, at most 500").Short('n'),
	}
}

func (p *pageParams) filter() mailapi.Filter {
	only := mailapi.Filter{Flagged: p.Flagged, Attachments: p.Attachments}
	if p.Unread {
		only.Read = mailapi.ReadUnread
	}
	return only
}

func (p *pageParams) after(ctx context.Context, m mailbox) (mailapi.Cursor, error) {
	if p.Before == 0 {
		return mailapi.Cursor{}, nil
	}
	last, err := m.Envelope(ctx, p.Before)
	return mailapi.Cursor{Date: last.Date, ID: last.ID}, err
}

type listParams struct {
	pageParams

	Folder  string
	Account string
}

func list(on op.Service[mailbox]) op.Operation {
	return op.New(on, op.Spec[mailbox, listParams, []Message]{
		Verb: "list", Effect: op.Read,
		Summary: "List the newest messages of the inboxes, or of a folder",
		Examples: []op.Example{
			{Args: "--unread", Does: "list the unread messages of every inbox"},
			{Args: "archive --account work -n 50", Does: "list the newest 50 messages of one account's archive"},
			{Args: "--before 4711", Does: "list the messages after the one that a list ended with"},
		},
		Params: func(p *listParams) []op.Param {
			return append([]op.Param{
				folderParam(on, op.OptionalArg("folder", &p.Folder, "The name of a folder, or its role such as archive or sent"), &p.Account),
				accountParam(on, op.Flag("account", &p.Account, accountHelp).Short('a')),
			}, p.params(on)...)
		},
		Run: func(ctx context.Context, m mailbox, p listParams) ([]Message, error) {
			return messagesOf(pageOf(ctx, m, p))
		},
		View: messageFields.Table("There are no messages.", nil),
	})
}

func pageOf(ctx context.Context, m mailbox, p listParams) ([]mailapi.Summary, error) {
	after, err := p.after(ctx, m)
	if err != nil {
		return nil, err
	}
	if p.Folder == "" && p.Account == "" {
		return m.Inboxes(ctx, p.filter(), after, p.Limit)
	}
	account, err := accountCalled(ctx, m, p.Account)
	if err != nil {
		return nil, err
	}
	folder := mailapi.Folder{Name: mailapi.Inbox}
	if p.Folder != "" {
		if folder, err = folderCalled(ctx, m, account, p.Folder); err != nil {
			return nil, err
		}
	}
	return m.Page(ctx, account.ID, folder.Name, p.filter(), after, p.Limit)
}

type searchParams struct {
	pageParams

	Terms []string
}

func search(on op.Service[mailbox]) op.Operation {
	return op.New(on, op.Spec[mailbox, searchParams, []Message]{
		Verb: "search", Effect: op.Read,
		Summary: "List the messages that hold some words, newest first",
		Help:    "Every word must be in the message, in whole.",
		Params: func(p *searchParams) []op.Param {
			return append([]op.Param{op.Arg("words", &p.Terms, "What to look for")}, p.params(on)...)
		},
		Run: func(ctx context.Context, m mailbox, p searchParams) ([]Message, error) {
			return messagesOf(m.Search(ctx, strings.Join(p.Terms, " "), p.filter(), p.Before, p.Limit))
		},
		View: messageFields.Table("No message holds that.", nil),
	})
}

func thread(on op.Service[mailbox]) op.Operation {
	return op.New(on, op.Spec[mailbox, int64, []Message]{
		Verb: "thread", Effect: op.Read,
		Summary: "List the messages of the conversation a message is in",
		Help:    "The first 100 are listed.",
		Params: func(message *int64) []op.Param {
			return []op.Param{messageParam(on, op.Arg("message", message, messageHelp))}
		},
		Run: func(ctx context.Context, m mailbox, message int64) ([]Message, error) {
			envelope, err := m.Envelope(ctx, message)
			if err != nil {
				return nil, err
			}
			return messagesOf(m.Thread(ctx, envelope.Thread, threadLimit))
		},
		View: messageFields.Table("There are no messages.", nil),
	})
}

type Envelope struct {
	ID        int64             `json:"id"`
	Thread    int64             `json:"thread"`
	Account   string            `json:"account"`
	Folder    string            `json:"folder"`
	Date      time.Time         `json:"date"`
	From      mailapi.Address   `json:"from"`
	To        []mailapi.Address `json:"to"`
	Cc        []mailapi.Address `json:"cc"`
	ReplyTo   []mailapi.Address `json:"reply_to"`
	Subject   string            `json:"subject"`
	MessageID string            `json:"message_id"`
	InReplyTo string            `json:"in_reply_to"`
	Size      int64             `json:"size"`
	Unread    bool              `json:"unread"`
	Flagged   bool              `json:"flagged"`
}

func envelopeOf(ctx context.Context, m mailbox, message int64) (Envelope, error) {
	e, err := m.Envelope(ctx, message)
	return Envelope{
		ID: e.ID, Thread: e.Thread, Account: e.Account, Folder: e.Folder, Date: time.Unix(e.Date, 0).UTC(),
		From: e.From, To: e.To, Cc: e.Cc, ReplyTo: e.ReplyTo, Subject: e.Subject,
		MessageID: e.MessageID, InReplyTo: e.InReplyTo, Size: e.Size,
		Unread: !slices.Contains(e.Flags, mailapi.FlagSeen), Flagged: slices.Contains(e.Flags, mailapi.FlagFlagged),
	}, err
}

type Letter struct {
	Envelope

	Text        string               `json:"text"`
	HTML        string               `json:"html,omitempty"`
	Attachments []mailapi.Attachment `json:"attachments"`
}

var envelopeFields = op.Fields[Envelope]{
	{Label: "From", Value: func(e Envelope) op.Value { return op.Text(mailto.Format([]mailapi.Address{e.From})) }},
	{Label: "To", Value: func(e Envelope) op.Value { return op.Text(mailto.Format(e.To)) }},
	{Label: "Cc", Value: func(e Envelope) op.Value { return op.Text(mailto.Format(e.Cc)) }},
	{Label: "Date", Value: func(e Envelope) op.Value { return op.Time(e.Date.Local()) }},
	{Label: "Folder", Value: func(e Envelope) op.Value { return op.Text(e.Account + "/" + e.Folder).In(op.Muted) }},
	{Label: "Subject", Value: func(e Envelope) op.Value { return op.Text(e.Subject) }},
}

func (l Letter) view() op.Document {
	document := append(envelopeFields.Record(l.Envelope), op.Prose(l.Text))
	return append(document, attached(l.Attachments)...)
}

func attached(attachments []mailapi.Attachment) op.Document {
	if len(attachments) == 0 {
		return nil
	}
	return attachmentFields.Table("", nil)(attachments)
}

var attachmentFields = op.Fields[mailapi.Attachment]{
	{Label: "Part", Value: func(a mailapi.Attachment) op.Value { return op.Text(a.Part) }},
	{Label: "Attachment", Value: func(a mailapi.Attachment) op.Value { return op.Text(shelf.FileName(a.Name, a.Part)) }},
	{Label: "Size", Value: func(a mailapi.Attachment) op.Value { return op.Bytes(uint64(max(a.Size, 0))) }},
}

func show(on op.Service[mailbox]) op.Operation {
	return op.New(on, op.Spec[mailbox, int64, Letter]{
		Verb: "show", Effect: op.Read,
		Summary: "Print a message",
		Help:    "It is printed as text, also when it was sent as a web page. An unread message stays unread.",
		Params: func(message *int64) []op.Param {
			return []op.Param{messageParam(on, op.Arg("message", message, messageHelp))}
		},
		Run: func(ctx context.Context, m mailbox, message int64) (Letter, error) {
			envelope, err := envelopeOf(ctx, m, message)
			if err != nil {
				return Letter{}, err
			}
			body, err := m.Body(ctx, message)
			return Letter{Envelope: envelope, Text: body.Text, HTML: body.HTML, Attachments: body.Attachments}, err
		},
		View: Letter.view,
	})
}

func envelope(on op.Service[mailbox]) op.Operation {
	return op.New(on, op.Spec[mailbox, int64, Envelope]{
		Verb: "envelope", Effect: op.Read,
		Summary: "Print who sent a message, to whom, when and about what",
		Params: func(message *int64) []op.Param {
			return []op.Param{messageParam(on, op.Arg("message", message, messageHelp))}
		},
		Run:  envelopeOf,
		View: envelopeFields.Record,
	})
}

type displayParams struct {
	Message int64
	Remote  bool
}

// Displayed is a message as the mail client shows it.
type Displayed struct {
	op.Content
	// Remote is the addresses of the pictures that it leaves out.
	Remote []string `json:"remote"`
}

func display(on op.Service[mailbox]) op.Operation {
	return op.New(on, op.Spec[mailbox, displayParams, Displayed]{
		Verb: "display", Effect: op.Read,
		Summary: "Print a message as the mail client shows it, headers and all",
		Help:    "Scripts are taken out of it. The pictures it shows from the web are left out unless they are asked for, which tells the sender that the message was read.",
		Params: func(p *displayParams) []op.Param {
			return []op.Param{
				messageParam(on, op.Arg("message", &p.Message, messageHelp)),
				op.Flag("remote", &p.Remote, "Fetch the pictures it shows from the web"),
			}
		},
		Run: func(ctx context.Context, m mailbox, p displayParams) (Displayed, error) {
			fetch := m.Display
			if p.Remote {
				fetch = m.DisplayWithRemote
			}
			shown, err := fetch(ctx, p.Message)
			if err != nil {
				return Displayed{}, err
			}
			message, err := content(shown.Message, nil)
			return Displayed{Content: message, Remote: shown.Remote}, err
		},
		View: func(d Displayed) op.Document { return d.Raw() },
	})
}

// content is all that the file a service handed over holds.
func content(f *os.File, err error) (op.Content, error) {
	if err != nil {
		return op.Content{}, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(f)
	return op.ContentOf(data), err
}

func raw(on op.Service[mailbox]) op.Operation {
	return op.New(on, op.Spec[mailbox, int64, op.Content]{
		Verb: "raw", Effect: op.Read,
		Summary:  "Print a message as it was sent, headers and all",
		Help:     op.ContentHelp,
		Examples: []op.Example{{Args: "4711 > message.eml", Does: "keep a message as a file"}},
		Params: func(message *int64) []op.Param {
			return []op.Param{messageParam(on, op.Arg("message", message, messageHelp))}
		},
		Run: func(ctx context.Context, m mailbox, message int64) (op.Content, error) {
			return content(m.Source(ctx, message))
		},
		View: op.Content.Raw,
	})
}

type attachmentParams struct {
	Message int64
	Part    string
}

// Attachment is what an attachment holds.
type Attachment struct{ op.Content }

// Picture is the attachment when it is an image.
func (a Attachment) Picture() (image []byte, beside any, err error) {
	return a.Data, nil, nil
}

func attachment(on op.Service[mailbox]) op.Operation {
	return op.New(on, op.Spec[mailbox, attachmentParams, Attachment]{
		Verb: "attachment", Effect: op.Read,
		Summary:  "Print what an attachment holds",
		Help:     op.ContentHelp,
		Examples: []op.Example{{Args: "4711 2 > report.pdf", Does: "keep an attachment as a file"}},
		Params: func(p *attachmentParams) []op.Param {
			return []op.Param{
				messageParam(on, op.Arg("message", &p.Message, messageHelp)),
				partParam(on, op.Arg("part", &p.Part, partHelp), &p.Message),
			}
		},
		Run: func(ctx context.Context, m mailbox, p attachmentParams) (Attachment, error) {
			held, err := content(m.Attachment(ctx, p.Message, p.Part))
			return Attachment{held}, err
		},
		View: func(a Attachment) op.Document { return a.Raw() },
	})
}

const partHelp = "The part of an attachment, as show prints it"

func partParam(on op.Service[mailbox], param op.Param, message *int64) op.Param {
	return param.Completing(named.Completing(on, func(ctx context.Context, m mailbox) ([]mailapi.Attachment, error) {
		body, err := m.Body(ctx, *message)
		return body.Attachments, err
	}, func(a mailapi.Attachment) op.Candidate { return op.Candidate{Value: a.Part, Help: a.Name} }))
}

type saveParams struct {
	Message int64
	Parts   []string
	Into    op.File
}

type Saved struct {
	Path string `json:"path"`
	Part string `json:"part"`
	Type string `json:"type"`
	Size int64  `json:"size"`
}

var savedFields = op.Fields[Saved]{
	{Label: "File", Value: func(s Saved) op.Value { return op.Text(s.Path) }},
	{Label: "Size", Value: func(s Saved) op.Value { return op.Bytes(uint64(max(s.Size, 0))) }},
}

func save(on op.Service[mailbox]) op.Operation {
	return op.New(on, op.Spec[mailbox, saveParams, []Saved]{
		Verb: "save", Effect: op.Write,
		Summary: "Save the attachments of a message as files",
		Help:    "A file that is there already is kept, and the attachment gets a number after its name.",
		Examples: []op.Example{
			{Args: "4711 --into ~/Documents", Does: "save every attachment there"},
			{Args: "4711 2", Does: "save one attachment here"},
		},
		Params: func(p *saveParams) []op.Param {
			return []op.Param{
				messageParam(on, op.Arg("message", &p.Message, messageHelp)),
				partParam(on, op.OptionalArg("part", &p.Parts, partHelp+"; every attachment unless given"), &p.Message),
				op.Flag("into", &p.Into, "The folder to save to, the current one unless given"),
			}
		},
		Files: func(ctx context.Context, m mailbox, p saveParams) (op.Files, error) {
			chosen, into, err := p.chosen(ctx, m)
			paths := make([]string, len(chosen))
			for i, a := range chosen {
				paths[i] = filepath.Join(into, shelf.FileName(a.Name, a.Part))
			}
			return op.Files{Changes: paths}, err
		},
		Run:  saveAttachments,
		View: savedFields.Table("Nothing was saved.", nil),
	})
}

// chosen is the attachments to save and the folder they go to.
func (p saveParams) chosen(ctx context.Context, m mailbox) (chosen []mailapi.Attachment, into string, err error) {
	body, err := m.Body(ctx, p.Message)
	if err != nil {
		return nil, "", err
	}
	chosen = body.Attachments
	if len(p.Parts) > 0 {
		chosen = nil
		for _, part := range p.Parts {
			i := slices.IndexFunc(body.Attachments, func(a mailapi.Attachment) bool { return a.Part == part })
			if i < 0 {
				return nil, "", fmt.Errorf("message %d has no attachment %q", p.Message, part)
			}
			chosen = append(chosen, body.Attachments[i])
		}
	}
	if len(chosen) == 0 {
		return nil, "", fmt.Errorf("message %d has no attachments", p.Message)
	}
	into, err = filepath.Abs(string(p.Into))
	if err != nil {
		return nil, "", fmt.Errorf("find the folder to save to: %w", err)
	}
	return chosen, into, nil
}

func saveAttachments(ctx context.Context, m mailbox, p saveParams) ([]Saved, error) {
	chosen, into, err := p.chosen(ctx, m)
	if err != nil {
		return nil, err
	}
	saved := make([]Saved, len(chosen))
	for i, a := range chosen {
		if saved[i], err = saveAttachment(ctx, m, p.Message, a, into); err != nil {
			return nil, err
		}
	}
	return saved, nil
}

func saveAttachment(ctx context.Context, m mailbox, message int64, a mailapi.Attachment, into string) (Saved, error) {
	data, err := m.Attachment(ctx, message, a.Part)
	if err != nil {
		return Saved{}, err
	}
	defer func() { _ = data.Close() }()
	out, err := createNew(into, shelf.FileName(a.Name, a.Part))
	if err != nil {
		return Saved{}, fmt.Errorf("save an attachment: %w", err)
	}
	size, err := io.Copy(out, data)
	if err = errors.Join(err, out.Close()); err != nil {
		return Saved{}, errors.Join(fmt.Errorf("save the attachment %s: %w", out.Name(), err), os.Remove(out.Name()))
	}
	return Saved{Path: out.Name(), Part: a.Part, Type: a.Type, Size: size}, nil
}

func createNew(dir, name string) (*os.File, error) {
	ending := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ending)
	for taken := 1; ; taken++ {
		f, err := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // the folder the user named, and a name without a path in it
		if !errors.Is(err, os.ErrExist) {
			return f, err
		}
		name = fmt.Sprintf("%s (%d)%s", stem, taken+1, ending)
	}
}
