package mailto

import (
	"net/mail"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/urischeme"
	"github.com/stubbedev/lys/mail/mailapi"
)

func TestAMailtoURIReadsItsAddressesAndFields(t *testing.T) {
	m, err := Parse("MAILTO:ada@example.org,Grace%20%3Cgrace@navy.example%3E?cc=alan@example.net&BCC=c@x.y,d@x.y&subject=Hello%20%C3%BCber+all&body=line%201%0D%0Aline%202&in-reply-to=%3Cx@y%3E&to=e@x.y#frag")
	if err != nil {
		t.Fatal(err)
	}
	want := Mail{
		To:      []mailapi.Address{{Addr: "ada@example.org"}, {Name: "Grace", Addr: "grace@navy.example"}, {Addr: "e@x.y"}},
		Cc:      []mailapi.Address{{Addr: "alan@example.net"}},
		Bcc:     []mailapi.Address{{Addr: "c@x.y"}, {Addr: "d@x.y"}},
		Subject: "Hello über+all",
		Body:    "line 1\nline 2",
	}
	if !slices.Equal(m.To, want.To) || !slices.Equal(m.Cc, want.Cc) || !slices.Equal(m.Bcc, want.Bcc) || m.Subject != want.Subject || m.Body != want.Body {
		t.Fatalf("parsed %+v, want %+v", m, want)
	}
	if m, err := Parse("mailto:?subject=x"); err != nil || len(m.To) != 0 || m.Subject != "x" {
		t.Fatalf("a mailto: without an address: %+v %v", m, err)
	}
}

func TestWhatIsNoMailtoURIIsRefused(t *testing.T) {
	for _, uri := range []string{
		"https://example.org", "ada@example.org", "mailto:not an address", "mailto:a@b?cc=nobody",
		"mailto:a@b?subject=%0Abcc:x@y", "mailto:%ZZ", "mailto:a@b?body=%FF", urischeme.Mailto + strings.Repeat("a", MaxURI),
		urischeme.Mailto + strings.Repeat("a@b,", mailapi.MaxRecipients) + "c@d",
	} {
		if m, err := Parse(uri); err == nil {
			t.Errorf("%.60q parsed as %+v", uri, m)
		}
	}
}

func TestAddressListsReadAsTheyAreWritten(t *testing.T) {
	list := []mailapi.Address{{Addr: "a@x"}, {Name: "Grâce Höpper", Addr: "g@navy.example"}, {Name: `Lovelace, Ada "A"`, Addr: "ada@example.org"}, {Name: " pad", Addr: "p@x"}}
	text := Format(list)
	if text != `a@x, Grâce Höpper <g@navy.example>, "Lovelace, Ada \"A\"" <ada@example.org>, " pad" <p@x>` {
		t.Errorf("formatted %q", text)
	}
	back, err := Addresses(text)
	if err != nil || !slices.Equal(back, list) {
		t.Fatalf("read back %+v %v", back, err)
	}
	if got, err := Addresses("  "); err != nil || got != nil {
		t.Errorf("no addresses: %+v %v", got, err)
	}
	for _, bad := range []string{"ada", "a@x\nBcc: b@y", "<a@x"} {
		if got, err := Addresses(bad); err == nil {
			t.Errorf("%q read as %+v", bad, got)
		}
	}
}

func FuzzParse(f *testing.F) {
	f.Add("mailto:ada@example.org?subject=Hi&body=x%0Ay&cc=b@c.d")
	f.Add("mailto:%22a%2C%20b%22%20%3Cab@x%3E")
	f.Add("mailto:?to=&cc=&bcc=&body=%0D%0D%0A")
	f.Fuzz(func(t *testing.T, uri string) {
		m, err := Parse(uri)
		if err != nil {
			return
		}
		for _, a := range slices.Concat(m.To, m.Cc, m.Bcc) {
			if parsed, err := mail.ParseAddress(a.Addr); err != nil || parsed.Address != a.Addr {
				t.Fatalf("%q gave the address %q (%v)", uri, a.Addr, err)
			}
		}
		if strings.ContainsAny(m.Subject, "\r\n") || strings.Contains(m.Body, "\r") {
			t.Fatalf("%q gave the subject %q and body %q", uri, m.Subject, m.Body)
		}
		back, err := Addresses(Format(m.To))
		if err != nil || !slices.Equal(back, m.To) {
			t.Fatalf("%q: its addresses %+v read back as %+v (%v)", uri, m.To, back, err)
		}
	})
}
