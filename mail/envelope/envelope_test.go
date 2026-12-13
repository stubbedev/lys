package envelope

import (
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/emersion/go-imap/v2"

	"github.com/stubbedev/lys/mail/store"
)

func TestReferencesReadsAFoldedFieldAndNoOther(t *testing.T) {
	header := []byte("Subject: <not@this>\r\nReferences: <a@x>\r\n <b@x>\t<bad id@x>\r\n\t<c@x>\r\nIn-Reply-To: <d@x>\r\n\r\nReferences: <body@x>\r\n")
	if got := References(header); !slices.Equal(got, []string{"a@x", "b@x", "c@x"}) {
		t.Fatalf("references %q", got)
	}
	for _, h := range []string{"", "\r\n", "References: none\r\n", "Referencesx: <a@x>\r\n", "References: <unterminated\r\n"} {
		if got := References([]byte(h)); len(got) != 0 {
			t.Errorf("references of %q: %q", h, got)
		}
	}
}

func TestReferencesAreBounded(t *testing.T) {
	header := "References: " + strings.Repeat("<a@x> ", maxIDs+50) + "\r\n"
	if got := References([]byte(header)); len(got) > maxIDs {
		t.Fatalf("%d references kept, want at most %d", len(got), maxIDs)
	}
	long := "References: <" + strings.Repeat("a", maxIDLen+1) + ">\r\n"
	if got := References([]byte(long)); len(got) != 0 {
		t.Fatalf("an over-long id was kept: %d bytes", len(got[0]))
	}
}

func TestAddressListReadsAFieldsAddresses(t *testing.T) {
	header := []byte("To: Ada <ada@example.org>,\r\n =?utf-8?q?Gr=C3=A2ce?= <grace@navy.example>\r\nBcc: \"A, B\" <ab@x>\r\nCc: bad\r\n\r\nTo: body@x\r\n")
	to, err := AddressList(header, "To")
	if err != nil || !slices.Equal(to, []store.Address{{Name: "Ada", Addr: "ada@example.org"}, {Name: "Grâce", Addr: "grace@navy.example"}}) {
		t.Errorf("To %+v %v", to, err)
	}
	if bcc, err := AddressList(header, "bcc"); err != nil || !slices.Equal(bcc, []store.Address{{Name: "A, B", Addr: "ab@x"}}) {
		t.Errorf("Bcc %+v %v", bcc, err)
	}
	if none, err := AddressList(header, "Reply-To"); err != nil || none != nil {
		t.Errorf("a missing field: %+v %v", none, err)
	}
	if _, err := AddressList(header, "Cc"); err == nil || !strings.Contains(err.Error(), "Cc") {
		t.Errorf("a field of no address: %v", err)
	}
}

func TestFromIMAPCleansTheEnvelope(t *testing.T) {
	received := time.Date(2026, 3, 1, 12, 0, 0, 0, time.FixedZone("x", 3600))
	e := &imap.Envelope{
		Subject:   "Hello\r\n\tworld\x00 \xff",
		From:      []imap.Address{{Name: "", Mailbox: "", Host: ""}, {Name: "Ada\nLovelace", Mailbox: "ada", Host: "example.org"}},
		To:        []imap.Address{{Mailbox: "group"}, {Mailbox: "bob", Host: "x"}, {Mailbox: "bad user", Host: "x"}},
		MessageID: "id@x",
		InReplyTo: []string{"", "parent@x"},
	}
	got := FromIMAP(e, received, []byte("References: <root@x> <parent@x>\r\n"))
	if got.Subject != "Hello world �" {
		t.Errorf("subject %q", got.Subject)
	}
	if got.From.Name != "Ada Lovelace" || got.From.Addr != "ada@example.org" {
		t.Errorf("from %+v", got.From)
	}
	if len(got.Recipients.To) != 1 || got.Recipients.To[0].Addr != "bob@x" {
		t.Errorf("to %+v", got.Recipients.To)
	}
	if got.MessageID != "id@x" || got.InReplyTo != "parent@x" || !slices.Equal(got.References, []string{"root@x", "parent@x"}) {
		t.Errorf("ids %q %q %q", got.MessageID, got.InReplyTo, got.References)
	}
	if !got.Date.Equal(received) || got.Date.Location() != time.UTC {
		t.Errorf("date %v, want the received time in UTC", got.Date)
	}
	empty := FromIMAP(nil, received, nil)
	if empty.MessageID != "" || empty.From.Addr != "" || !empty.Date.Equal(received) {
		t.Errorf("no envelope gave %+v", empty)
	}
}

func TestWordDecoderReadsLegacyCharsets(t *testing.T) {
	got, err := NewWordDecoder().DecodeHeader("=?iso-8859-15?q?caf=E9_=A4?= =?windows-1252?q?=93q=94?=")
	if err != nil {
		t.Fatal(err)
	}
	if got != "café €“q”" {
		t.Fatalf("decoded %q", got)
	}
	if _, err := NewWordDecoder().DecodeHeader("=?x-no-such?q?a?="); err == nil {
		t.Fatal("an unknown charset decoded")
	}
}

func checkText(t *testing.T, s string, limit int) {
	got := Text(s, limit)
	if !utf8.ValidString(got) {
		t.Fatalf("Text(%q) = %q is not UTF-8", s, got)
	}
	if n := utf8.RuneCountInString(got); n > limit {
		t.Fatalf("Text(%q) kept %d runes, past %d", s, n, limit)
	}
	if strings.ContainsFunc(got, func(r rune) bool { return r < ' ' || r == 0x7f }) || strings.HasPrefix(got, " ") || strings.HasSuffix(got, " ") || strings.Contains(got, "  ") {
		t.Fatalf("Text(%q) = %q keeps control characters or loose spaces", s, got)
	}
}

func FuzzReferences(f *testing.F) {
	for _, seed := range []string{"References: <a@x> <b@x>\r\n", "References:\r\n <a@x>\r\n\r\n", "Subject: x\r\nReferences: <<>>\r\n", "\r\n"} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, header []byte) {
		ids := References(header)
		if len(ids) > maxIDs {
			t.Fatalf("%d ids", len(ids))
		}
		for _, id := range ids {
			if id == "" || len(id) > maxIDLen || strings.ContainsAny(id, "<> \t\r\n") || !utf8.ValidString(id) {
				t.Fatalf("id %q", id)
			}
		}
	})
}

func FuzzEnvelope(f *testing.F) {
	f.Add("subject", "name", "user", "host", "id@x", "parent@x", []byte("References: <a@x>\r\n"))
	f.Add("=?utf-8?b?w6k=?=", "\x00", "", "", "<>", "", []byte{})
	f.Fuzz(func(t *testing.T, subject, name, mailbox, host, id, parent string, header []byte) {
		decoded, err := NewWordDecoder().DecodeHeader(subject)
		if err != nil {
			decoded = subject
		}
		e := FromIMAP(&imap.Envelope{
			Subject: decoded, MessageID: id, InReplyTo: []string{parent},
			From: []imap.Address{{Name: name, Mailbox: mailbox, Host: host}},
			To:   []imap.Address{{Name: name, Mailbox: mailbox, Host: host}},
		}, time.Unix(0, 0), header)
		checkText(t, e.Subject, maxSubject)
		checkText(t, e.From.Name, maxName)
		for _, v := range []string{e.MessageID, e.InReplyTo, e.From.Addr} {
			if !utf8.ValidString(v) || strings.ContainsAny(v, " \t\r\n<>\x00") {
				t.Fatalf("field %q", v)
			}
		}
	})
}

func FuzzText(f *testing.F) {
	f.Add("a  b\r\n c", 5)
	f.Fuzz(func(t *testing.T, s string, limit int) {
		if limit < 0 || limit > 4096 {
			return
		}
		checkText(t, s, limit)
	})
}
