package mail

import (
	"context"
	"fmt"
	"html"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/named"
	"github.com/stubbedev/lys/mail/answer"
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

func attachParam(files *[]op.File) op.Param {
	return op.Flag("attach", files, "A file to attach, as often as needed")
}

// attaching is the files of an operation that attaches some.
func attaching[S, P any](attached func(P) []op.File) func(context.Context, S, P) (op.Files, error) {
	return func(_ context.Context, _ S, p P) (op.Files, error) {
		return op.Files{Reads: op.Strings(attached(p))}, nil
	}
}

// writing is what a message says.
type writing struct {
	Text   string
	HTML   string
	Attach []op.File
}

func (w *writing) params() []op.Param {
	return []op.Param{
		op.Flag("text", &w.Text, "What to write").Short('t').OrStdin(),
		op.Flag("html", &w.HTML, "The same as a web page, for those who read mail as one; it needs the plain text too").OrStdin(),
		attachParam(&w.Attach),
	}
}

// sealed hands hand a message that says what w does, over the one it is
// given.
func sealed[R any](w writing, message mailapi.Draft, hand func(mailapi.Draft) (R, error)) (R, error) {
	var none R
	if w.HTML != "" && w.Text == "" {
		return none, op.Errorf(op.Misused, "a message as a web page needs the plain text too, for those who read mail as that")
	}
	files, opened, err := mailapi.OpenFiles(op.Strings(w.Attach))
	if err != nil {
		return none, err
	}
	defer opened.Close()
	message.Text, message.HTML, message.Files = w.Text, w.HTML, mailapi.Attached(files)
	return hand(message)
}

func fromParam(on op.Service[mailbox], from *string, unless string) op.Param {
	return op.Flag("from", from, "The address to send from, "+unless+" unless given").
		Completing(named.Completing(on,
			func(ctx context.Context, m mailbox) ([]mailapi.Identity, error) { return m.Identities(ctx) },
			func(i mailapi.Identity) op.Candidate { return op.Candidate{Value: i.Address, Help: i.Name} }))
}

type letterParams struct {
	writing

	To       []address
	Cc       []address
	Bcc      []address
	Subject  string
	From     string
	Reply    int64
	Replaces int64
}

func (p *letterParams) params(on op.Service[mailbox], to op.Param) []op.Param {
	return slices.Concat([]op.Param{to, op.Flag("subject", &p.Subject, "The subject").Short('s')}, p.writing.params(), []op.Param{
		op.Flag("cc", &p.Cc, "An address to send a copy to, as often as needed"),
		op.Flag("bcc", &p.Bcc, "An address to send a copy to that the others do not see, as often as needed"),
		fromParam(on, &p.From, "the first of identities"),
		messageParam(on, op.Flag("reply", &p.Reply, "The message this one answers, whose conversation it joins")),
		draftParam(on, op.Flag("replaces", &p.Replaces, "The draft this one takes the place of, which is deleted with its attachments")),
	})
}

func (p *letterParams) recipients() []mailapi.Address {
	return plain(slices.Concat(p.To, p.Cc, p.Bcc))
}

func (p *letterParams) message(from mailapi.Identity) mailapi.Draft {
	return mailapi.Draft{
		Account: from.Account, From: from.Address, To: plain(p.To), Cc: plain(p.Cc), Bcc: plain(p.Bcc),
		Subject: p.Subject, Reply: p.Reply, Replaces: p.Replaces,
	}
}

type Sent struct {
	From     string            `json:"from"`
	To       []mailapi.Address `json:"to"`
	Subject  string            `json:"subject"`
	Problems []string          `json:"problems"`
}

func withProblems(document op.Document, problems []string) op.Document {
	for _, problem := range problems {
		document = append(document, op.Line{op.Text(problem).In(op.Warn)})
	}
	return document
}

func (s Sent) view() op.Document {
	return withProblems(op.Answer(op.Text("sent").In(op.Good), op.Text(mailto.Format(s.To))), s.Problems)
}

func send(on op.Service[mailbox]) op.Operation {
	return op.New(on, op.Spec[mailbox, letterParams, Sent]{
		Verb: "send", Effect: op.Destructive,
		WaitsForUser: true,
		Summary:      "Send a message",
		Help:         "It is sent as it is, without a window to look it over in; compose opens one.",
		Examples: []op.Example{
			{Args: `ann@example.org --subject "The report" --text "Here it is." --attach report.pdf`, Does: "send a file"},
			{Args: `ann@example.org --subject "The log" --text - < log.txt`, Does: "send what a file holds"},
		},
		Params: func(p *letterParams) []op.Param { return p.params(on, op.Arg("to", &p.To, addressHelp)) },
		Confirm: func(p letterParams) string {
			return fmt.Sprintf("Send %q to %s?", p.Subject, mailto.Format(p.recipients()))
		},
		Files: attaching[mailbox](func(p letterParams) []op.File { return p.Attach }),
		Run: func(ctx context.Context, m mailbox, p letterParams) (Sent, error) {
			from, err := identityOf(ctx, m, p.From)
			if err != nil {
				return Sent{}, err
			}
			return sealed(p.writing, p.message(from), sending(ctx, m))
		},
		View: Sent.view,
	})
}

func sending(ctx context.Context, m mailbox) func(mailapi.Draft) (Sent, error) {
	return func(message mailapi.Draft) (Sent, error) {
		problems, err := m.Send(ctx, message)
		return Sent{
			From: message.From, To: slices.Concat(message.To, message.Cc, message.Bcc),
			Subject: message.Subject, Problems: problems,
		}, err
	}
}

func identityOf(ctx context.Context, m mailbox, address string) (mailapi.Identity, error) {
	all, err := m.Identities(ctx)
	if err != nil {
		return mailapi.Identity{}, err
	}
	if address == "" {
		return answer.IdentityFor(all, "", nil)
	}
	return identityAt(all, address)
}

func identityAt(all []mailapi.Identity, address string) (mailapi.Identity, error) {
	i := slices.IndexFunc(all, func(i mailapi.Identity) bool { return answer.SameAddress(i.Address, address) })
	if i < 0 {
		return mailapi.Identity{}, fmt.Errorf("no account sends from %q", address)
	}
	return all[i], nil
}

func answerWords() answer.Words {
	return answer.Words{
		Wrote:     func(date, name string) string { return "On " + date + ", " + name + " wrote:" },
		Forwarded: "-------- Forwarded Message --------",
		Subject:   "Subject", Date: "Date", From: "From", To: "To", Cc: "Cc",
		When: func(at time.Time) string { return op.Time(at.Local()).Text },
	}
}

type answerParams struct {
	writing

	Message int64
	All     bool
	To      []address
	From    string
}

func (p *answerParams) params(on op.Service[mailbox], own op.Param) []op.Param {
	return slices.Concat(
		[]op.Param{messageParam(on, op.Arg("message", &p.Message, messageHelp)), own},
		p.writing.params(),
		[]op.Param{fromParam(on, &p.From, "the one the message came to")},
	)
}

func sendReply(on op.Service[mailbox]) op.Operation {
	return op.New(on, op.Spec[mailbox, answerParams, Sent]{
		Verb: "send-reply", Effect: op.Destructive,
		WaitsForUser: true,
		Summary:      "Send a reply to a message",
		Help:         "The message is quoted below the text. The reply is sent as it is, without a window to look it over in; reply opens one.",
		Examples:     []op.Example{{Args: `4711 --all --text "I will be there."`, Does: "answer everybody the message went to"}},
		Params: func(p *answerParams) []op.Param {
			return p.params(on, op.Flag("all", &p.All, "Reply to everybody the message went to").Short('a'))
		},
		Confirm: func(p answerParams) string {
			if p.All {
				return fmt.Sprintf("Send a reply to everybody message %d went to?", p.Message)
			}
			return fmt.Sprintf("Send a reply to message %d?", p.Message)
		},
		Files: attaching[mailbox](func(p answerParams) []op.File { return p.Attach }),
		Run: func(ctx context.Context, m mailbox, p answerParams) (Sent, error) {
			return sendAnswer(ctx, m, replying(p.All), p)
		},
		View: Sent.view,
	})
}

func sendForward(on op.Service[mailbox]) op.Operation {
	return op.New(on, op.Spec[mailbox, answerParams, Sent]{
		Verb: "send-forward", Effect: op.Destructive,
		WaitsForUser: true,
		Summary:      "Forward a message with its attachments",
		Help:         "The message stands below the text. It is sent as it is, without a window to look it over in; forward opens one.",
		Examples:     []op.Example{{Args: `4711 ann@example.org --text "For you."`, Does: "pass a message on"}},
		Params:       func(p *answerParams) []op.Param { return p.params(on, op.Arg("to", &p.To, addressHelp)) },
		Confirm: func(p answerParams) string {
			return fmt.Sprintf("Forward message %d to %s?", p.Message, mailto.Format(plain(p.To)))
		},
		Files: attaching[mailbox](func(p answerParams) []op.File { return p.Attach }),
		Run: func(ctx context.Context, m mailbox, p answerParams) (Sent, error) {
			return sendAnswer(ctx, m, mailapi.AnswerForward, p)
		},
		View: Sent.view,
	})
}

func originalOf(ctx context.Context, m mailbox, message int64) (answer.Original, error) {
	envelope, err := m.Envelope(ctx, message)
	if err != nil {
		return answer.Original{}, err
	}
	body, err := m.Body(ctx, message)
	if err != nil {
		return answer.Original{}, err
	}
	identities, err := m.Identities(ctx)
	return answer.Original{Envelope: envelope, Body: body, Identities: identities}, err
}

func sendAnswer(ctx context.Context, m mailbox, how mailapi.Answer, p answerParams) (Sent, error) {
	original, err := originalOf(ctx, m, p.Message)
	if err != nil {
		return Sent{}, err
	}
	from, err := original.Identity()
	if p.From != "" {
		from, err = identityAt(original.Identities, p.From)
	}
	if err != nil {
		return Sent{}, err
	}
	answered := original.Answer(how, from, answerWords())
	message := mailapi.Draft{
		Account: from.Account, From: from.Address, To: slices.Concat(answered.To, plain(p.To)), Cc: answered.Cc,
		Subject: answered.Subject, Reply: answered.Reply, Parts: make([]mailapi.Part, len(answered.Attachments)),
	}
	for i, a := range answered.Attachments {
		message.Parts[i] = mailapi.Part{Message: p.Message, Part: a.Part}
	}
	return sealed(p.writing, message, func(message mailapi.Draft) (Sent, error) {
		message.Text = strings.TrimLeft(message.Text+"\n\n"+answered.Below, "\n")
		if message.HTML != "" {
			message.HTML += `<br><div style="white-space: pre-wrap">` + html.EscapeString(answered.Below) + "</div>"
		}
		return sending(ctx, m)(message)
	})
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
		Files: attaching[window](func(p composeParams) []op.File { return p.Attach }),
		Run: func(ctx context.Context, w window, p composeParams) (Composed, error) {
			files, opened, err := mailapi.OpenFiles(op.Strings(p.Attach))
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
		Help:    "A draft opens to be written on.",
		Params: func(message *int64) []op.Param {
			return []op.Param{messageParam(on, op.Arg("message", message, messageHelp))}
		},
		Run: func(ctx context.Context, w window, message int64) (Opened, error) {
			return Opened{Message: message}, w.Open(ctx, message, "")
		},
	})
}

func replying(toAll bool) mailapi.Answer {
	if toAll {
		return mailapi.AnswerReplyAll
	}
	return mailapi.AnswerReply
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
			return Opened{Message: p.Message}, w.Answer(ctx, replying(p.All), p.Message, "")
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
