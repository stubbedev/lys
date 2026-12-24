package answer

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/mail/mailapi"
)

func words() Words {
	return Words{
		Wrote:     func(date, name string) string { return name + ", " + date + ":" },
		Forwarded: "-- forwarded --",
		Subject:   "Subject", Date: "Date", From: "From", To: "To", Cc: "Cc",
		When: func(at time.Time) string { return at.UTC().Format(time.DateOnly) },
	}
}

func subjectOf(how mailapi.Answer, subject string) string {
	return Original{Envelope: mailapi.Envelope{Subject: subject}}.Answer(how, mailapi.Identity{}, words()).Subject
}

func TestSubjectsTakeOnePrefix(t *testing.T) {
	for in, want := range map[string]string{
		"Engines": "Re: Engines", "RE: Engines": "RE: Engines", " re:x ": "re:x", "": "Re: ",
		"AW: Dinner": "Re: Dinner", "Re: AW: Re: SV:Dinner": "Re: Dinner", "Re[2]: Dinner": "Re: Dinner", "Antwort: Dinner": "Re: Dinner", "回复:Dinner": "Re: Dinner",
		"Fwd: Dinner": "Re: Fwd: Dinner", "Rest: Dinner": "Re: Rest: Dinner", "AW Dinner": "Re: AW Dinner", "RE:": "RE:",
	} {
		if got := subjectOf(mailapi.AnswerReply, in); got != want {
			t.Errorf("reply to %q: %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{
		"Engines": "Fwd: Engines", "FW: x": "FW: x", "fwd: x": "fwd: x", "Re: x": "Fwd: Re: x",
		"WG: x": "Fwd: x", "Fwd: VB: x": "Fwd: x", "ENC: Re: x": "Fwd: Re: x",
	} {
		if got := subjectOf(mailapi.AnswerForward, in); got != want {
			t.Errorf("forward %q: %q, want %q", in, got, want)
		}
	}
}

func TestQuotingMarksEveryLineOnceMore(t *testing.T) {
	if got := quoted("a\r\n> b\r\n\r\nc\r\n\r\n"); got != "> a\n>> b\n>\n> c\n" {
		t.Errorf("quoted %q", got)
	}
	if got := quoted("a\n\n \n\n\nb\n\nc"); got != "> a\n>\n> b\n>\n> c\n" {
		t.Errorf("a text full of empty lines is quoted as %q", got)
	}
	if got := quoted("\r\n\n"); got != "" {
		t.Errorf("an empty text quoted as %q", got)
	}
}

func TestBelowAnAnswerStandsWhatItAnswersAndTheSignature(t *testing.T) {
	from := mailapi.Identity{Address: "me@x", Signature: "Me\n"}
	o := Original{
		Envelope: mailapi.Envelope{
			ID: 7, Date: 1772623800, Subject: "Engines",
			From: mailapi.Address{Name: "Grace", Addr: "grace@y"}, To: []mailapi.Address{{Addr: "me@x"}},
		},
		Body:       mailapi.Body{Text: "Will it run?\r\n", Attachments: []mailapi.Attachment{{Part: "2"}}},
		Identities: []mailapi.Identity{from},
	}
	reply := o.Answer(mailapi.AnswerReply, from, words())
	if want := "Grace, 2026-03-04:\n> Will it run?\n\n-- \nMe\n"; reply.Below() != want || reply.Reply != 7 || reply.Attachments != nil {
		t.Errorf("a reply is %+v, want %q below it", reply, want)
	}
	forward := o.Answer(mailapi.AnswerForward, from, words())
	want := "-- forwarded --\nSubject: Engines\nDate: 2026-03-04\nFrom: Grace <grace@y>\nTo: me@x\n\nWill it run?\n\n-- \nMe\n"
	if forward.Below() != want || forward.Reply != 0 || len(forward.Attachments) != 1 || forward.To != nil {
		t.Errorf("a forward is %+v, want %q below it", forward, want)
	}
}

func addrs(list []mailapi.Address) string {
	var out []string
	for _, a := range list {
		out = append(out, a.Addr)
	}
	return strings.Join(out, ",")
}

func TestRepliesGoToWhoShouldHearThem(t *testing.T) {
	mine := []mailapi.Identity{{Address: "me@x"}, {Address: "alias@x"}}
	env := mailapi.Envelope{
		From: mailapi.Address{Addr: "grace@y"}, To: []mailapi.Address{{Addr: "me@x"}, {Addr: "alan@y"}, {Addr: "Grace@y"}},
		Cc: []mailapi.Address{{Addr: "alias@x"}, {Addr: "linus@y"}, {Addr: "alan@y"}},
	}
	toList := env
	toList.ReplyTo = []mailapi.Address{{Addr: "list@y"}}
	for _, c := range []struct {
		name   string
		env    mailapi.Envelope
		how    mailapi.Answer
		to, cc string
	}{
		{"sender", env, mailapi.AnswerReply, "grace@y", ""},
		{"everyone", env, mailapi.AnswerReplyAll, "grace@y", "alan@y,linus@y"},
		{"reply-to", toList, mailapi.AnswerReplyAll, "list@y", "alan@y,Grace@y,linus@y"},
		{"my own message", mailapi.Envelope{From: mailapi.Address{Addr: "me@x"}, To: []mailapi.Address{{Addr: "grace@y"}}}, mailapi.AnswerReply, "grace@y", ""},
		{"a note to myself", mailapi.Envelope{From: mailapi.Address{Addr: "me@x"}, To: []mailapi.Address{{Addr: "me@x"}}}, mailapi.AnswerReply, "me@x", ""},
		{"nobody", mailapi.Envelope{}, mailapi.AnswerReplyAll, "", ""},
	} {
		got := Original{Envelope: c.env, Identities: mine}.Answer(c.how, mine[0], words())
		if addrs(got.To) != c.to || addrs(got.Cc) != c.cc {
			t.Errorf("%s: to %q cc %q, want %q and %q", c.name, addrs(got.To), addrs(got.Cc), c.to, c.cc)
		}
	}
}

func TestTheIdentityIsTheAddressTheMessageCameTo(t *testing.T) {
	ids := []mailapi.Identity{{Account: "work", Address: "ada@work"}, {Account: "work", Address: "lists@work"}, {Account: "home", Address: "ada@home"}}
	for _, c := range []struct {
		account   string
		addressed []mailapi.Address
		want      string
	}{
		{"work", []mailapi.Address{{Addr: "x@y"}, {Addr: "LISTS@work"}, {Addr: "ada@work"}}, "lists@work"},
		{"work", []mailapi.Address{{Addr: "ada@home"}}, "ada@work"},
		{"home", nil, "ada@home"},
		{"gone", nil, "ada@work"},
	} {
		halves := len(c.addressed) / 2
		o := Original{Envelope: mailapi.Envelope{Account: c.account, To: c.addressed[:halves], Cc: c.addressed[halves:]}, Identities: slices.Clone(ids)}
		if got, err := o.Identity(); err != nil || got.Address != c.want {
			t.Errorf("%s %v: %q (%v), want %q", c.account, c.addressed, got.Address, err, c.want)
		}
	}
	if _, err := (Original{}).Identity(); !errors.Is(err, ErrNoIdentity) {
		t.Errorf("without an address to send from: %v", err)
	}
}
