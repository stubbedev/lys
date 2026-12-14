package client

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/ui/widget/richtext"

	"github.com/stubbedev/lys/mail/mailapi"
)

func TestSubjectsTakeOnePrefix(t *testing.T) {
	for in, want := range map[string]string{"Engines": "Re: Engines", "RE: Engines": "RE: Engines", " re:x ": "re:x", "": "Re: "} {
		if got := replySubject(in); got != want {
			t.Errorf("reply to %q: %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{"Engines": "Fwd: Engines", "FW: x": "FW: x", "fwd: x": "fwd: x", "Re: x": "Fwd: Re: x"} {
		if got := forwardSubject(in); got != want {
			t.Errorf("forward %q: %q, want %q", in, got, want)
		}
	}
}

func TestQuotingMarksEveryLineOnceMore(t *testing.T) {
	if got := quoted("a\r\n> b\r\n\r\nc\r\n\r\n"); got != "> a\n>> b\n>\n> c\n" {
		t.Errorf("quoted %q", got)
	}
	if got := quoted("\r\n\n"); got != "" {
		t.Errorf("an empty text quoted as %q", got)
	}
}

func TestASignatureIsSwappedWhereItStandsOrAdded(t *testing.T) {
	swap := func(text, old, sig string) string {
		return withSignature(richtext.FromPlain(text), old, sig).Text()
	}
	if got := swap("Hi\n\n-- \nOld\n\n> quote\n", "Old", "New\r\nLine"); got != "Hi\n\n-- \nNew\nLine\n\n> quote\n" {
		t.Errorf("swapped %q", got)
	}
	if got := swap("Hi\n", "Old", "New"); got != "Hi\n\n-- \nNew\n" {
		t.Errorf("added %q", got)
	}
	if got := swap("Hi\n\n-- \nOld\n", "Old", ""); got != "Hi\n" {
		t.Errorf("removed %q", got)
	}
	if got := swap("Hi\n", "", ""); got != "Hi\n" {
		t.Errorf("no signature %q", got)
	}
	bold := richtext.FromPlain("Hi\n\n-- \nOld\n").ToggleMarks(richtext.Pos{}, richtext.Pos{Offset: 2}, richtext.Bold)
	if got := withSignature(bold, "Old", "New"); got.Text() != "Hi\n\n-- \nNew\n" || got.MarksIn(richtext.Pos{}, richtext.Pos{Offset: 2}) != richtext.Bold {
		t.Errorf("swapping the signature of a formatted text leaves %q, formatted %v", got.Text(), got.Formatted())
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
	mine := func(a string) bool { return a == "me@x" || a == "alias@x" }
	env := mailapi.Envelope{
		From: mailapi.Address{Addr: "grace@y"}, To: []mailapi.Address{{Addr: "me@x"}, {Addr: "alan@y"}, {Addr: "Grace@y"}},
		Cc: []mailapi.Address{{Addr: "alias@x"}, {Addr: "linus@y"}, {Addr: "alan@y"}},
	}
	for _, c := range []struct {
		name   string
		env    mailapi.Envelope
		all    bool
		to, cc string
	}{
		{"sender", env, false, "grace@y", ""},
		{"everyone", env, true, "grace@y", "alan@y,linus@y"},
		{"reply-to", func() mailapi.Envelope { e := env; e.ReplyTo = []mailapi.Address{{Addr: "list@y"}}; return e }(), true, "list@y", "alan@y,Grace@y,linus@y"},
		{"my own message", mailapi.Envelope{From: mailapi.Address{Addr: "me@x"}, To: []mailapi.Address{{Addr: "grace@y"}}}, false, "grace@y", ""},
		{"a note to myself", mailapi.Envelope{From: mailapi.Address{Addr: "me@x"}, To: []mailapi.Address{{Addr: "me@x"}}}, false, "me@x", ""},
	} {
		to := replyTo(c.env, mine)
		var cc []mailapi.Address
		if c.all {
			cc = replyCc(c.env, mine, to)
		}
		if addrs(to) != c.to || addrs(cc) != c.cc {
			t.Errorf("%s: to %q cc %q, want %q and %q", c.name, addrs(to), addrs(cc), c.to, c.cc)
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
		if got, ok := identityFor(ids, c.account, c.addressed); !ok || got.Address != c.want {
			t.Errorf("%s %v: %q, want %q", c.account, c.addressed, got.Address, c.want)
		}
	}
	if _, ok := identityFor(nil, "work", nil); ok {
		t.Error("an identity out of none")
	}
}
