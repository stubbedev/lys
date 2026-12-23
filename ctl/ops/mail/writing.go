package mail

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/named"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailto"
)

type address mailapi.Address

func (a address) String() string { return mailto.Format([]mailapi.Address{mailapi.Address(a)}) }

func (a *address) UnmarshalText(text []byte) error {
	list, err := mailto.Addresses(string(text))
	if err != nil {
		return err
	}
	if len(list) != 1 {
		return fmt.Errorf("%q is not one address", text)
	}
	*a = address(list[0])
	return nil
}

const addressHelp = "An address, bare or as in \"Ann <ann@example.org>\""

func plain(list []address) []mailapi.Address {
	out := make([]mailapi.Address, len(list))
	for i, a := range list {
		out[i] = mailapi.Address(a)
	}
	return out
}

func paths(files []op.File) []string {
	out := make([]string, len(files))
	for i, f := range files {
		out[i] = string(f)
	}
	return out
}

func attachParam(files *[]op.File) op.Param {
	return op.Flag("attach", files, "A file to attach, as often as needed")
}

type sendParams struct {
	To      []address
	Cc      []address
	Bcc     []address
	Subject string
	Text    string
	From    string
	Attach  []op.File
}

func (p *sendParams) recipients() []mailapi.Address {
	return plain(slices.Concat(p.To, p.Cc, p.Bcc))
}

type Sent struct {
	From     string            `json:"from"`
	To       []mailapi.Address `json:"to"`
	Subject  string            `json:"subject"`
	Problems []string          `json:"problems"`
}

func (s Sent) view() op.Document {
	document := op.Answer(op.Text("sent").In(op.Good), op.Text(mailto.Format(s.To)))
	for _, problem := range s.Problems {
		document = append(document, op.Line{op.Text(problem).In(op.Warn)})
	}
	return document
}

func send(on op.Service[mailbox]) op.Operation {
	return op.New(on, op.Spec[mailbox, sendParams, Sent]{
		Verb: "send", Effect: op.Destructive,
		WaitsForUser: true,
		Summary:      "Send a message",
		Help:         "It is sent as it is, without a window to look it over in; compose opens one.",
		Examples: []op.Example{
			{Args: `ann@example.org --subject "The report" --text "Here it is." --attach report.pdf`, Does: "send a file"},
			{Args: `ann@example.org --subject "The log" --text - < log.txt`, Does: "send what a file holds"},
		},
		Params: func(p *sendParams) []op.Param {
			return []op.Param{
				op.Arg("to", &p.To, addressHelp),
				op.Flag("subject", &p.Subject, "The subject").Short('s'),
				op.Flag("text", &p.Text, "What to write").Short('t').OrStdin(),
				op.Flag("cc", &p.Cc, "An address to send a copy to, as often as needed"),
				op.Flag("bcc", &p.Bcc, "An address to send a copy to that the others do not see, as often as needed"),
				op.Flag("from", &p.From, "The address to send from, the first of identities unless given").
					Completing(named.Completing(on,
						func(ctx context.Context, m mailbox) ([]mailapi.Identity, error) { return m.Identities(ctx) },
						func(i mailapi.Identity) op.Candidate { return op.Candidate{Value: i.Address, Help: i.Name} })),
				attachParam(&p.Attach),
			}
		},
		Confirm: func(p sendParams) string {
			return fmt.Sprintf("Send %q to %s?", p.Subject, mailto.Format(p.recipients()))
		},
		Run:  sendMessage,
		View: Sent.view,
	})
}

func sendMessage(ctx context.Context, m mailbox, p sendParams) (Sent, error) {
	from, err := identityOf(ctx, m, p.From)
	if err != nil {
		return Sent{}, err
	}
	files, opened, err := mailapi.OpenFiles(paths(p.Attach))
	if err != nil {
		return Sent{}, err
	}
	defer opened.Close()
	draft := mailapi.Draft{
		Account: from.Account, From: from.Address, To: plain(p.To), Cc: plain(p.Cc), Bcc: plain(p.Bcc),
		Subject: p.Subject, Text: p.Text, Files: mailapi.Attached(files),
	}
	problems, err := m.Send(ctx, draft)
	return Sent{From: from.Address, To: p.recipients(), Subject: p.Subject, Problems: problems}, err
}

func identityOf(ctx context.Context, m mailbox, address string) (mailapi.Identity, error) {
	all, err := m.Identities(ctx)
	if err != nil {
		return mailapi.Identity{}, err
	}
	for _, identity := range all {
		if address == "" || strings.EqualFold(identity.Address, address) {
			return identity, nil
		}
	}
	if len(all) == 0 {
		return mailapi.Identity{}, errors.New("no account sends mail")
	}
	return mailapi.Identity{}, fmt.Errorf("no account sends from %q", address)
}

type composeParams struct {
	To     []address
	Text   string
	Attach []op.File
}

type Composed struct {
	To []mailapi.Address `json:"to"`
}

func compose(shown op.Service[window]) op.Operation {
	return op.New(shown, op.Spec[window, composeParams, Composed]{
		Verb: "compose", Effect: op.Write,
		Summary:  "Open a new message in the mail client",
		Examples: []op.Example{{Args: "ann@example.org --attach report.pdf", Does: "begin a message with a file"}},
		Params: func(p *composeParams) []op.Param {
			return []op.Param{
				op.OptionalArg("to", &p.To, addressHelp),
				op.Flag("text", &p.Text, "What to begin the message with").Short('t').OrStdin(),
				attachParam(&p.Attach),
			}
		},
		Run: func(ctx context.Context, w window, p composeParams) (Composed, error) {
			files, opened, err := mailapi.OpenFiles(paths(p.Attach))
			if err != nil {
				return Composed{}, err
			}
			defer opened.Close()
			to := make([]string, len(p.To))
			for i, a := range p.To {
				to[i] = a.String()
			}
			return Composed{To: plain(p.To)}, w.Compose(ctx, mailapi.NewMessage{To: to, Body: p.Text, Files: files}, "")
		},
		View: inClient[Composed],
	})
}

func inClient[R any](R) op.Document { return op.Answer(op.Text("opened in the mail client")) }

type Opened struct {
	Message int64 `json:"message"`
}

func inWindow[P any](shown op.Service[window], spec op.Spec[window, P, Opened]) op.Operation {
	spec.Effect = op.Write
	spec.View = inClient[Opened]
	return op.New(shown, spec)
}

func open(on op.Service[mailbox], shown op.Service[window]) op.Operation {
	return inWindow(shown, op.Spec[window, int64, Opened]{
		Verb:    "open",
		Summary: "Open a message in the mail client",
		Params: func(message *int64) []op.Param {
			return []op.Param{messageParam(on, op.Arg("message", message, messageHelp))}
		},
		Run: func(ctx context.Context, w window, message int64) (Opened, error) {
			return Opened{Message: message}, w.Open(ctx, message, "")
		},
	})
}

type replyParams struct {
	Message int64
	All     bool
}

func reply(on op.Service[mailbox], shown op.Service[window]) op.Operation {
	return inWindow(shown, op.Spec[window, replyParams, Opened]{
		Verb:    "reply",
		Summary: "Begin a reply in the mail client",
		Params: func(p *replyParams) []op.Param {
			return []op.Param{
				messageParam(on, op.Arg("message", &p.Message, messageHelp)),
				op.Flag("all", &p.All, "Reply to everybody the message went to").Short('a'),
			}
		},
		Run: func(ctx context.Context, w window, p replyParams) (Opened, error) {
			how := mailapi.AnswerReply
			if p.All {
				how = mailapi.AnswerReplyAll
			}
			return Opened{Message: p.Message}, w.Answer(ctx, how, p.Message, "")
		},
	})
}

func forward(on op.Service[mailbox], shown op.Service[window]) op.Operation {
	return inWindow(shown, op.Spec[window, int64, Opened]{
		Verb:    "forward",
		Summary: "Begin to forward a message in the mail client",
		Params: func(message *int64) []op.Param {
			return []op.Param{messageParam(on, op.Arg("message", message, messageHelp))}
		},
		Run: func(ctx context.Context, w window, message int64) (Opened, error) {
			return Opened{Message: message}, w.Answer(ctx, mailapi.AnswerForward, message, "")
		},
	})
}
