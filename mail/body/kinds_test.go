package body

import (
	"bytes"
	"encoding/binary"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/stubbedev/lys/lib/mediatype"
)

func shownOf(t *testing.T, raw string) (Display, string, []Notice) {
	t.Helper()
	d, err := Show([]byte(raw), nil)
	if err != nil {
		t.Fatal(err)
	}
	shown, err := ReadDisplay(d.Message)
	if err != nil {
		t.Fatal(err)
	}
	if m, ok := shown.(Markup); ok {
		return d, string(m.HTML), m.Notices
	}
	text := shown.(Text)
	return d, string(text.Text), text.Notices
}

func names(list []Attachment) []string {
	out := make([]string, len(list))
	for i, a := range list {
		out[i] = a.Part + " " + a.Type + " " + a.Name
	}
	return out
}

const forwarded = "From: Grace <grace@navy.example>\r\nTo: ada@example.org\r\nSubject: =?utf-8?q?Caf=C3=A9?=\r\nDate: Mon, 2 Mar 2026 09:00:00 +0000\r\n"

func TestWhatAMessageOfEachKindShows(t *testing.T) {
	text := "Content-Type: text/plain\r\n\r\nhello\r\n"
	inner := forwarded + "Content-Type: multipart/mixed; boundary=i\r\n\r\n--i\r\nContent-Type: text/plain\r\n\r\nthe engine\r\n--i\r\nContent-Type: application/pdf; name=a.pdf\r\n\r\n%PDF\r\n--i--\r\n"
	report := func(first string) string {
		return tree("report", "r", first, "Content-Type: message/delivery-status\r\n\r\nFinal-Recipient: rfc822; a@example.org\r\nAction: failed\r\n",
			"Content-Type: message/rfc822\r\n\r\n"+forwarded+"\r\nreturned\r\n")
	}
	for name, c := range map[string]struct {
		raw     string
		want    []string
		without string
		notices []Notice
		files   []string
	}{
		"a message within": {
			tree("mixed", "m", text, "Content-Type: message/rfc822\r\n\r\n"+inner),
			[]string{"hello", "<b>Café</b>", "Grace &lt;grace@navy.example&gt; → ada@example.org", "Mon, 2 Mar 2026", "the engine"},
			"",
			nil,
			[]string{"2 message/rfc822 Café.eml", "2.2 application/pdf a.pdf"},
		},
		"a message attached": {
			tree("mixed", "m", text, "Content-Type: message/rfc822\r\nContent-Disposition: attachment; filename=a.eml\r\n\r\n"+inner),
			[]string{"hello"},
			"the engine", nil,
			[]string{"2 message/rfc822 a.eml"},
		},
		"nothing but a message": {
			"Content-Type: message/rfc822\r\n\r\n" + forwarded + "\r\nthe engine\r\n", []string{"<b>Café</b>", "the engine"}, "", nil, []string{" message/rfc822 Café.eml"},
		},
		"a report":              {report(text), []string{"hello"}, "Action", nil, []string{"3 message/rfc822 Café.eml"}},
		"a report for programs": {report("Content-Type: text/plain\r\n\r\n"), []string{"Action: failed"}, "returned", nil, []string{"3 message/rfc822 Café.eml"}},
		"an encrypted message": {
			tree("encrypted", "e", "Content-Type: application/pgp-encrypted\r\n\r\nVersion: 1\r\n", "Content-Type: application/octet-stream; name=encrypted.asc\r\n\r\n-----BEGIN\r\n"),
			nil, "BEGIN",
			[]Notice{NoticeEncrypted},
			[]string{"2 application/octet-stream encrypted.asc"},
		},
		"an S/MIME envelope": {
			"Content-Type: application/pkcs7-mime; smime-type=enveloped-data; name=smime.p7m\r\n\r\nx", nil, "x", []Notice{NoticeEncrypted}, []string{" application/pkcs7-mime smime.p7m"},
		},
		"a signed message": {
			tree("signed", "s", text, "Content-Type: application/pgp-signature; name=signature.asc\r\n\r\nabc\r\n"), []string{"hello"}, "abc", []Notice{NoticeSigned}, []string{},
		},
		"enriched text": {
			"Content-Type: text/enriched\r\n\r\n<bold>One</bold> <color><param>red</param>two</color>\r\nthree <<four>\r\n\r\nfive\r\n",
			[]string{"One two three <four>\nfive"},
			"param", nil,
			[]string{},
		},
		"a file alone":   {"Content-Type: application/pdf; name=a.pdf\r\n\r\n%PDF", nil, "PDF", []Notice{NoticeEmpty}, []string{" application/pdf a.pdf"}},
		"a coloured box": {"Content-Type: text/html\r\n\r\n<div style=\"height:9px;background:red\"></div>", []string{"background"}, "", nil, []string{}},
		"a blank page":   {"Content-Type: text/html\r\n\r\n<html><body><p>&nbsp;</p></body></html>", nil, "", []Notice{NoticeEmpty}, []string{}},
		"nothing":        {"Subject: x\r\n\r\n", nil, "x", []Notice{NoticeEmpty}, []string{}},
		"a long text":    {"\r\n" + strings.Repeat("0123456789abcde\n", MaxText/16+1), []string{"0123"}, "", []Notice{NoticeCut}, []string{}},
	} {
		d, shown, notices := shownOf(t, c.raw)
		for _, want := range c.want {
			if !strings.Contains(shown, want) {
				t.Errorf("%s: shows no %q: %.600s", name, want, shown)
			}
		}
		if c.without != "" && strings.Contains(shown, c.without) {
			t.Errorf("%s: shows %q: %.600s", name, c.without, shown)
		}
		if !slices.Equal(notices, c.notices) {
			t.Errorf("%s: the notices %q, want %q", name, notices, c.notices)
		}
		if got := names(d.Attachments); !slices.Equal(got, c.files) {
			t.Errorf("%s: the files %q, want %q", name, got, c.files)
		}
	}
}

func TestAPartOfAMessageWithinIsFound(t *testing.T) {
	raw := tree("mixed", "m", "Content-Type: text/plain\r\n\r\nhello\r\n", "Content-Type: message/rfc822\r\n\r\n"+forwarded+"Content-Type: application/pdf; name=a.pdf\r\n\r\n%PDF")
	b, err := Parse([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"2 message/rfc822 Café.eml", "2.1 application/pdf a.pdf"}; !slices.Equal(names(b.Attachments), want) {
		t.Fatalf("the files %q, want %q", names(b.Attachments), want)
	}
	if got, err := Part([]byte(raw), "2.1"); err != nil || string(got) != "%PDF" {
		t.Errorf("part 2.1 is %q, %v", got, err)
	}
	if !strings.Contains(b.Text, "hello\r\n\nCafé\nGrace <grace@navy.example> → ada@example.org\nMon, 2 Mar 2026 09:00:00 +0000\n\n") {
		t.Errorf("the text is %q", b.Text)
	}
}

func TestMessagesNestedPastTheLimitAreRefused(t *testing.T) {
	raw := strings.Repeat("Content-Type: message/rfc822\r\n\r\n", maxDepth+2)
	if _, err := Parse([]byte(raw)); err == nil {
		t.Error("read")
	}
}

type tnefBuilder struct{ bytes.Buffer }

func (b *tnefBuilder) number(v any) {
	if err := binary.Write(b, binary.LittleEndian, v); err != nil {
		panic(err)
	}
}

func (b *tnefBuilder) attribute(id uint32, value []byte) {
	b.WriteByte(1)
	b.number(id)
	b.number(uint32(len(value)))
	b.Write(value)
	b.number(uint16(0))
}

func mapiProperties(add ...func(*tnefBuilder)) []byte {
	var b tnefBuilder
	b.number(uint32(len(add)))
	for _, a := range add {
		a(&b)
	}
	return b.Bytes()
}

func sizedProperty(kind, id uint16, value []byte) func(*tnefBuilder) {
	return func(b *tnefBuilder) {
		b.number([]uint16{kind, id})
		b.number(uint32(1))
		b.number(uint32(len(value)))
		b.Write(value)
		b.Write(make([]byte, (4-len(value)%4)%4))
	}
}

func outlookMessage(body ...func(*tnefBuilder)) []byte {
	var name []byte
	for _, u := range utf16.Encode([]rune("Året i tal.pdf\x00")) {
		name = binary.LittleEndian.AppendUint16(name, u)
	}
	var b tnefBuilder
	b.number(uint32(tnefMagic))
	b.number(uint16(1))
	b.attribute(tnefProperties, mapiProperties(body...))
	b.attribute(tnefNextFile, nil)
	b.attribute(tnefFileTitle, []byte("RET~1.PDF\x00"))
	b.attribute(tnefFileData, []byte("%PDF"))
	b.attribute(tnefFileProps, mapiProperties(
		func(b *tnefBuilder) { b.number([]uint16{0x03, 0x0e20}); b.number(uint32(4)) },
		func(b *tnefBuilder) {
			b.number([]uint16{mapiString, mapiNamed + 1})
			b.Write(make([]byte, mapiGUID))
			b.number([]uint32{1, 3})
			b.WriteString("ab\x00\x00")
			b.number([]uint32{1, 2})
			b.WriteString("x\x00\x00\x00")
		},
		sizedProperty(mapiUnicode, mapiLongName, name),
		sizedProperty(mapiString, mapiType, []byte("Application/PDF\x00")),
	))
	b.attribute(tnefNextFile, nil)
	b.attribute(tnefFileTitle, []byte("notes.txt\x00"))
	b.attribute(tnefFileData, []byte("two"))
	return b.Bytes()
}

func TestAWinmailDatIsTheFilesInIt(t *testing.T) {
	dat := "Content-Type: application/ms-tnef; name=winmail.dat\r\n\r\n"
	packed := string(outlookMessage(sizedProperty(mapiBinary, mapiHTML, []byte("<p>From <b>Outlook</b></p>"))))
	raw := tree("mixed", "m", "Content-Type: text/plain\r\n\r\nhello\r\n", dat+packed)
	d, shown, _ := shownOf(t, raw)
	if want := []string{"2.1 " + mediatype.PDF + " Året i tal.pdf", "2.2 " + mediatype.Bytes + " notes.txt"}; !slices.Equal(names(d.Attachments), want) {
		t.Errorf("the files %q, want %q", names(d.Attachments), want)
	}
	if !strings.Contains(shown, "hello") || strings.Contains(shown, "Outlook") {
		t.Errorf("shows %q beside its text", shown)
	}
	if got, err := Part([]byte(raw), "2.2"); err != nil || string(got) != "two" {
		t.Errorf("the second file is %q, %v", got, err)
	}
	if _, shown, notices := shownOf(t, dat+packed); !strings.Contains(shown, "From <b>Outlook</b>") || notices != nil {
		t.Errorf("alone it shows %q with %q", shown, notices)
	}
	if d, _, _ := shownOf(t, dat+"no such thing"); !slices.Equal(names(d.Attachments), []string{" application/ms-tnef winmail.dat"}) {
		t.Errorf("one that does not read lists %q", names(d.Attachments))
	}
}

func FuzzTNEF(f *testing.F) {
	whole := outlookMessage(sizedProperty(mapiString, mapiBody, []byte("text\x00")))
	f.Add(whole)
	f.Add(whole[:len(whole)/2])
	f.Fuzz(func(t *testing.T, data []byte) {
		got, ok := readTNEF(data)
		if ok != (len(data) >= 4 && binary.LittleEndian.Uint32(data) == tnefMagic) || len(got.files) > maxAttachment {
			t.Fatalf("read: %t, %d files", ok, len(got.files))
		}
	})
}
