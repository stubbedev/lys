package mail

import (
	"context"
	"html"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/ctl/locale"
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
		return locale.Fail("mail-error-not-one-address", locale.Str("value", strconv.Quote(string(text))))
	}
	*a = address(list[0])
	return nil
}

const addressHelp locale.Key = "mail-param-address"

func plain(list []address) []mailapi.Address {
	out := make([]mailapi.Address, len(list))
	for i, a := range list {
		out[i] = mailapi.Address(a)
	}
	return out
}

func attachParam(files *[]op.File) op.Param {
	return op.Flag("attach", files, locale.Key("mail-param-attach"))
}

// attaching is the files of an operation that attaches some.
func attaching[S, P any](attached func(P) []op.File) func(context.Context, S, *P) (op.Files, error) {
	return func(_ context.Context, _ S, p *P) (op.Files, error) {
		return op.Files{Reads: op.Strings(attached(*p))}, nil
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
		op.Flag("text", &w.Text, locale.Key("mail-param-text")).Short('t').OrStdin(),
		op.Flag("html", &w.HTML, locale.Key("mail-param-html")).OrStdin(),
		attachParam(&w.Attach),
	}
}

// sealed hands hand a message that says what w does, over the one it is
// given.
func sealed[R any](w writing, message mailapi.Draft, hand func(mailapi.Draft) (R, error)) (R, error) {
	var none R
	if w.HTML != "" && w.Text == "" {
		return none, op.Fail(op.Misused, "mail-error-html-without-text")
	}
	files, opened, err := mailapi.OpenFiles(op.Strings(w.Attach))
	if err != nil {
		return none, err
	}
	defer opened.Close()
	message.Text, message.HTML, message.Files = w.Text, w.HTML, mailapi.Attached(files)
	return hand(message)
}

func fromParam(on op.Service[mailbox], from *string, help locale.Key) op.Param {
	return op.Flag("from", from, help).
		Completing(named.Completing(on,
			func(ctx context.Context, m mailbox) ([]mailapi.Identity, error) { return m.Identities(ctx) },
			func(i mailapi.Identity) op.Candidate {
				return op.Candidate{Value: i.Address, Help: locale.Verbatim(i.Name)}
			}))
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
	return slices.Concat([]op.Param{to, op.Flag("subject", &p.Subject, locale.Key("mail-param-subject")).Short('s')}, p.writing.params(), []op.Param{
		op.Flag("cc", &p.Cc, locale.Key("mail-param-cc")),
		op.Flag("bcc", &p.Bcc, locale.Key("mail-param-bcc")),
		fromParam(on, &p.From, "mail-param-from-identities"),
		messageParam(on, op.Flag("reply", &p.Reply, locale.Key("mail-param-reply"))),
		draftParam(on, op.Flag("replaces", &p.Replaces, locale.Key("mail-param-replaces"))),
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
	return withProblems(op.Answer(op.Message(locale.Key("mail-sent")).In(op.Good), op.Text(mailto.Format(s.To))), s.Problems)
}

func send(on op.Service[mailbox]) op.Operation {
	return op.New(on, op.Spec[mailbox, letterParams, Sent]{
		Verb: "send", Effect: op.Destructive,
		WaitsForUser: true,
		Summary:      locale.Key("mail-send"),
		Help:         locale.Key("mail-send-help"),
		Examples: []op.Example{
			{Args: `ann@example.org --subject "The report" --text "Here it is." --attach report.pdf`, Does: locale.Key("mail-send-example-1")},
			{Args: `ann@example.org --subject "The log" --text - < log.txt`, Does: locale.Key("mail-send-example-2")},
		},
		Params: func(p *letterParams) []op.Param { return p.params(on, op.Arg("to", &p.To, addressHelp)) },
		Confirm: func(p letterParams) locale.Text {
			return locale.Say("mail-send-confirm", locale.Str("subject", strconv.Quote(p.Subject)), locale.Str("to", mailto.Format(p.recipients())))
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
		return mailapi.Identity{}, locale.Fail("mail-error-no-identity", locale.Str("address", strconv.Quote(address)))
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
		[]op.Param{fromParam(on, &p.From, "mail-param-from-original")},
	)
}

func sendReply(on op.Service[mailbox]) op.Operation {
	return op.New(on, op.Spec[mailbox, answerParams, Sent]{
		Verb: "send-reply", Effect: op.Destructive,
		WaitsForUser: true,
		Summary:      locale.Key("mail-send-reply"),
		Help:         locale.Key("mail-send-reply-help"),
		Examples:     []op.Example{{Args: `4711 --all --text "I will be there."`, Does: locale.Key("mail-send-reply-example-1")}},
		Params: func(p *answerParams) []op.Param {
			return p.params(on, op.Flag("all", &p.All, locale.Key("mail-param-all")).Short('a'))
		},
		Confirm: func(p answerParams) locale.Text {
			if p.All {
				return locale.Say("mail-send-reply-confirm-all", locale.Int("message", p.Message))
			}
			return locale.Say("mail-send-reply-confirm", locale.Int("message", p.Message))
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
		Summary:      locale.Key("mail-send-forward"),
		Help:         locale.Key("mail-send-forward-help"),
		Examples:     []op.Example{{Args: `4711 ann@example.org --text "For you."`, Does: locale.Key("mail-send-forward-example-1")}},
		Params:       func(p *answerParams) []op.Param { return p.params(on, op.Arg("to", &p.To, addressHelp)) },
		Confirm: func(p answerParams) locale.Text {
			return locale.Say("mail-send-forward-confirm", locale.Int("message", p.Message), locale.Str("to", mailto.Format(plain(p.To))))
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
		message.Text = strings.TrimLeft(message.Text+"\n\n"+answered.Below(), "\n")
		if message.HTML != "" {
			message.HTML += `<br><div style="white-space: pre-wrap">` + html.EscapeString(answered.Below()) + "</div>"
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
		Summary:  locale.Key("mail-compose"),
		Examples: []op.Example{{Args: "ann@example.org --attach report.pdf", Does: locale.Key("mail-compose-example-1")}},
		Params: func(p *composeParams) []op.Param {
			return []op.Param{
				op.OptionalArg("to", &p.To, addressHelp),
				op.Flag("text", &p.Text, locale.Key("mail-compose-text")).Short('t').OrStdin(),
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

func inClient[R any](R) op.Document { return op.Answer(op.Message(locale.Key("mail-opened"))) }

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
		Summary: locale.Key("mail-open"),
		Help:    locale.Key("mail-open-help"),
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
		Summary: locale.Key("mail-reply"),
		Params: func(p *replyParams) []op.Param {
			return []op.Param{
				messageParam(on, op.Arg("message", &p.Message, messageHelp)),
				op.Flag("all", &p.All, locale.Key("mail-param-all")).Short('a'),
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
		Summary: locale.Key("mail-forward"),
		Params: func(message *int64) []op.Param {
			return []op.Param{messageParam(on, op.Arg("message", message, messageHelp))}
		},
		Run: func(ctx context.Context, w window, message int64) (Opened, error) {
			return Opened{Message: message}, w.Answer(ctx, mailapi.AnswerForward, message, "")
		},
	})
}
