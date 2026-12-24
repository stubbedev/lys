package body

import (
	"bytes"
	"encoding/base64"
	"mime/quotedprintable"
	"strings"
	"testing"
)

func TestTransferDecodedReadsPastWhatTheEncodingDoesNotAllow(t *testing.T) {
	long := strings.Repeat("long line ", 2000)
	for name, c := range map[string]struct{ encoding, in, want string }{
		"soft break":                  {"quoted-printable", "caf=C3=A9 au =\r\nlait\r\n", "café au lait\r\n"},
		"white space after a break":   {"quoted-printable", "one= \t\r\ntwo", "onetwo"},
		"trailing white space":        {"quoted-printable", "one \t\r\ntwo ", "one\r\ntwo"},
		"lower-case digits":           {"quoted-printable", "caf=c3=a9", "café"},
		"an equals sign as text":      {"quoted-printable", "a=b =ZZ =4", "a=b =ZZ =4"},
		"an equals sign at the end":   {"quoted-printable", "cut=", "cut"},
		"a long line":                 {"Quoted-Printable", long + "end", long + "end"},
		"bare line feeds":             {"quoted-printable", "a=\nb\nc", "ab\nc"},
		"a foreign character":         {"base64", "aGVs!bG8g\r\nd29ybGQ=", "hello world"},
		"no padding":                  {"base64", "aGVsbG8gd29ybGQ", "hello world"},
		"two padded runs":             {"base64", "aGVsbG8=IHdvcmxk", "hello world"},
		"a lone character at the end": {"base64", "aGVsbG8gd29ybGQhA", "hello world!"},
		"a comment on the encoding":   {" BASE64 (yes (really)) ", "aGk=", "hi"},
		"an encoding with parameters": {"base64; x=y", "aGk=", "hi"},
		"no encoding":                 {"", "a=3D", "a=3D"},
		"an encoding nobody knows":    {"x-uuencode", "a=3D", "a=3D"},
	} {
		t.Run(name, func(t *testing.T) {
			if got := string(transferDecoded(c.encoding, []byte(c.in))); got != c.want {
				t.Errorf("%q in %s reads as %.80q, want %.80q", c.in[:min(len(c.in), 40)], c.encoding, got, c.want)
			}
		})
	}
}

func TestQuotedPrintableGoesOnAfterAControlByte(t *testing.T) {
	for c := range byte(0x20) {
		if c == '\n' {
			continue
		}
		in := "before" + string(rune(c)) + "after"
		if got := string(quotedPrintableDecoded([]byte(in))); got != in {
			t.Errorf("%q reads as %q", in, got)
		}
	}
}

func TestTheDecodersReadWhatTheStandardEncodersWrite(t *testing.T) {
	all := make([]byte, 0, 4*256)
	for i := range 4 * 256 {
		all = append(all, byte(i*7+i/256))
	}
	for n := range 6 {
		data := all[:len(all)-n]
		if got := base64Decoded([]byte(base64.StdEncoding.EncodeToString(data))); !bytes.Equal(got, data) {
			t.Errorf("%d bytes of base64 came back as %d others", len(data), len(got))
		}
		var b bytes.Buffer
		w := quotedprintable.NewWriter(&b)
		w.Binary = true
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		if got := quotedPrintableDecoded(b.Bytes()); !bytes.Equal(got, data) {
			t.Errorf("%d bytes of quoted-printable came back as %d others", len(data), len(got))
		}
	}
}

func TestAFaultyPartKeepsItsBytes(t *testing.T) {
	data := bytes.Repeat([]byte("0123456789"), 2000)
	encoded := base64.StdEncoding.EncodeToString(data)
	raw := "Content-Type: multipart/mixed; boundary=b\r\n\r\n" +
		"--b\r\nContent-Type: text/html\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n<p>" + strings.Repeat("word ", 2000) + "last</p>\r\n" +
		"--b\r\nContent-Type: application/pdf; name=a.pdf\r\nContent-Transfer-Encoding: base64\r\n\r\n" + encoded[:5000] + "!" + strings.TrimRight(encoded[5000:], "=") + "\r\n--b--\r\n"
	b, err := Parse([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(b.HTML, "last</p>") {
		t.Errorf("the HTML ends in %q after %d bytes", b.HTML[max(0, len(b.HTML)-20):], len(b.HTML))
	}
	got, err := Part([]byte(raw), "2")
	if err != nil || !bytes.Equal(got, data) {
		t.Errorf("the attachment is saved as %d bytes, %v, want %d", len(got), err, len(data))
	}
}
