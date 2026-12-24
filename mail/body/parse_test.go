package body

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/mailheader"
	"github.com/stubbedev/lys/lib/mediatype"
)

const alternative = "From: a@x\r\n" +
	"Content-Type: multipart/mixed; boundary=outer\r\n\r\n" +
	"--outer\r\n" +
	"Content-Type: multipart/alternative; boundary=inner\r\n\r\n" +
	"--inner\r\n" +
	"Content-Type: text/plain; charset=iso-8859-1\r\n" +
	"Content-Transfer-Encoding: quoted-printable\r\n\r\n" +
	"caf=E9 au lait=\r\n, bitte\r\n" +
	"--inner\r\n" +
	"Content-Type: text/html; charset=utf-8\r\n" +
	"Content-Transfer-Encoding: base64\r\n\r\n" +
	"PHA+Y2Fmw6k8L3A+\r\n" +
	"--inner--\r\n" +
	"--outer\r\n" +
	"Content-Type: application/pdf; name=\"=?utf-8?q?r=C3=A9sum=C3=A9.pdf?=\"\r\n" +
	"Content-Disposition: attachment; filename=\"../../etc/passwd\"\r\n" +
	"Content-Transfer-Encoding: base64\r\n\r\n" +
	"JVBERi0xLjQK\r\n" +
	"--outer\r\n" +
	"Content-Type: text/plain\r\n" +
	"Content-Disposition: attachment; filename=notes.txt\r\n\r\n" +
	"not the body\r\n" +
	"--outer--\r\n"

func TestParseReadsTextHTMLAndAttachments(t *testing.T) {
	b, err := Parse([]byte(alternative))
	if err != nil {
		t.Fatal(err)
	}
	if b.Text != "café au lait, bitte" {
		t.Errorf("text %q", b.Text)
	}
	if b.HTML != "<p>café</p>" {
		t.Errorf("html %q", b.HTML)
	}
	want := []Attachment{
		{Part: "2", Type: mediatype.PDF, Name: "passwd", Size: 9},
		{Part: "3", Type: mediatype.Text, Name: "notes.txt", Size: 12},
	}
	if fmt.Sprint(b.Attachments) != fmt.Sprint(want) {
		t.Errorf("attachments %+v, want %+v", b.Attachments, want)
	}
}

func TestParseReadsASinglePartAndHTMLOnlyMessages(t *testing.T) {
	plain, err := Parse([]byte("Subject: x\r\n\r\nhello\r\n"))
	if err != nil || plain.Text != "hello\r\n" || plain.HTML != "" || len(plain.Attachments) != 0 {
		t.Fatalf("plain %+v %v", plain, err)
	}
	html, err := Parse([]byte("Content-Type: text/html\r\n\r\n<html><head><style>p{}</style></head><body><p>Hi <b>there</b></p><script>x()</script></body></html>"))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(strings.Fields(html.Text), " "); got != "Hi there" {
		t.Fatalf("text of an HTML-only message %q", got)
	}
}

func TestParseRefusesWhatItCannotRead(t *testing.T) {
	var b strings.Builder
	b.WriteString("Content-Type: multipart/mixed; boundary=b0\r\n\r\n")
	for i := range maxDepth + 2 {
		fmt.Fprintf(&b, "--b%d\r\nContent-Type: multipart/mixed; boundary=b%d\r\n\r\n", i, i+1)
	}
	deep := b.String()
	many := "Content-Type: multipart/mixed; boundary=b\r\n\r\n" + strings.Repeat("--b\r\n\r\nx\r\n", maxParts+1) + "--b--\r\n"
	for name, tc := range map[string]struct {
		raw  string
		want error
	}{
		"too deep":    {deep, ErrTooLarge},
		"too many":    {many, ErrTooLarge},
		"huge header": {"X: " + strings.Repeat("a", mailheader.Max) + "\r\n\r\n", ErrTooLarge},
	} {
		if _, err := Parse([]byte(tc.raw)); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", name, err, tc.want)
		}
	}
}

func TestExcerptReadsATruncatedMessage(t *testing.T) {
	cut := alternative[:strings.Index(alternative, "PHA+")+2]
	if got := Excerpt([]byte(cut)); got != "café au lait, bitte" {
		t.Fatalf("excerpt of a cut message %q", got)
	}
	header := "Content-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n\r\n"
	if got := Excerpt([]byte(header + "aGVsbG8gd29y")); got != "hello wor" {
		t.Fatalf("excerpt of cut base64 %q", got)
	}
	if got := Excerpt([]byte("\r\nno header at all")); got != "no header at all" {
		t.Fatalf("excerpt without a header %q", got)
	}
	if got := Excerpt([]byte("Content-Type: image/png\r\n\r\n\x89PNG")); got != "" {
		t.Fatalf("excerpt of an image %q", got)
	}
	if got := Excerpt([]byte("\r\n  one\r\n> two\u00a0 \r\n\r\nthree\r\n")); got != "one\n> two\n\nthree" {
		t.Fatalf("excerpt of four lines %q", got)
	}
	long := Excerpt([]byte("\r\n" + strings.Repeat("word ", MaxExcerpt)))
	if utf8.RuneCountInString(long) > MaxExcerpt {
		t.Fatalf("an excerpt of %d runes", utf8.RuneCountInString(long))
	}
}

func TestClipKeepsWholeRunes(t *testing.T) {
	if got := string(clip([]byte("aé€"), 4)); got != "aé" {
		t.Fatalf("clip %q", got)
	}
	if got := string(clip([]byte("abc"), 5)); got != "abc" {
		t.Fatalf("clip %q", got)
	}
}

func FuzzParse(f *testing.F) {
	f.Add([]byte(alternative))
	f.Add([]byte("Content-Type: text/html\r\n\r\n<p>x"))
	f.Add([]byte("Content-Type: multipart/mixed; boundary=a\r\n\r\n--a\r\n\r\n--a--"))
	f.Fuzz(func(t *testing.T, raw []byte) {
		b, err := Parse(raw)
		if err != nil {
			if !errors.Is(err, ErrDamaged) && !errors.Is(err, ErrTooLarge) {
				t.Fatalf("an error that is neither damaged nor too large: %v", err)
			}
			return
		}
		if !utf8.ValidString(b.Text) || !utf8.ValidString(b.HTML) || len(b.Text) > MaxText || len(b.HTML) > MaxHTML || len(b.Attachments) > maxAttachment {
			t.Fatalf("body out of bounds: %d text, %d html, %d attachments", len(b.Text), len(b.HTML), len(b.Attachments))
		}
		for _, a := range b.Attachments {
			if strings.ContainsAny(a.Name, "/\\\x00") || !utf8.ValidString(a.Name) {
				t.Fatalf("attachment name %q", a.Name)
			}
		}
	})
}

func FuzzExcerpt(f *testing.F) {
	f.Add([]byte(alternative[:200]))
	f.Add([]byte("\r\nplain"))
	f.Fuzz(func(t *testing.T, raw []byte) {
		got := Excerpt(raw)
		if !utf8.ValidString(got) || utf8.RuneCountInString(got) > MaxExcerpt {
			t.Fatalf("excerpt of %d runes, valid %v", utf8.RuneCountInString(got), utf8.ValidString(got))
		}
	})
}

const ftextNames = "From: a@x\r\nX-CopenhostA/S-Class: ham\r\nX-Foo[1]: x\r\nX-A@B: y\r\nSubject: hi\r\n\r\nthe body\r\n"

func TestParseReadsEveryRFC5322FieldName(t *testing.T) {
	b, err := Parse([]byte(ftextNames))
	if err != nil || b.Text != "the body\r\n" {
		t.Fatalf("Parse = %+v, %v, want the body", b, err)
	}
}

func TestParseReadsAMessageWhoseHeaderHoldsALineThatIsNoField(t *testing.T) {
	b, err := Parse([]byte("From: a@x\r\nno colon\r\nSubject: hi\r\n\r\nthe body"))
	if err != nil || b.Text != "the body" {
		t.Fatalf("Parse = %+v, %v, want the body", b, err)
	}
}

func TestParseReadsAPartWhoseHeaderHasAnyRFC5322FieldName(t *testing.T) {
	raw := "Content-Type: multipart/mixed; boundary=b\r\n\r\n--b\r\nX-A/B: y\r\nContent-Type: text/html\r\n\r\n<p>the part</p>\r\n--b\r\nno colon\r\nContent-Type: application/pdf\r\n\r\nx\r\n--b--\r\n"
	b, err := Parse([]byte(raw))
	if err != nil || b.HTML != "<p>the part</p>" || len(b.Attachments) != 1 {
		t.Fatalf("Parse = %+v, %v, want the HTML part and the attachment", b, err)
	}
	d, err := Show([]byte(raw), nil)
	if err != nil || !slices.Equal(d.Skipped, []string{"no colon"}) {
		t.Fatalf("Show skipped %q, %v, want the part's line that is no field", d.Skipped, err)
	}
}

func TestParseNamesThePartsContentIDs(t *testing.T) {
	b, err := Parse(relatedPicture(`<img src="cid:pic@x">`, ""))
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Attachments) != 1 || b.Attachments[0].ContentID != "pic@x" {
		t.Errorf("the picture is %+v, want it named by its Content-ID pic@x", b.Attachments)
	}
	plain, err := Parse([]byte(alternative))
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range plain.Attachments {
		if a.ContentID != "" {
			t.Errorf("the attachment %+v without a Content-ID names %q", a, a.ContentID)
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

func TestASignatureIsNoFileOfTheMessage(t *testing.T) {
	raw := "Content-Type: multipart/signed; boundary=s\r\n\r\n--s\r\nContent-Type: text/plain\r\n\r\nhello\r\n" +
		"--s\r\nContent-Type: application/pgp-signature; name=signature.asc\r\nContent-Disposition: attachment\r\n\r\nabc\r\n--s--\r\n"
	b, err := Parse([]byte(raw))
	if err != nil || strings.TrimSpace(b.Text) != "hello" || len(b.Attachments) != 0 {
		t.Errorf("a signed message is %+v, %v, want its text and no file", b, err)
	}
	if got, err := Part([]byte(raw), "2"); err != nil || string(got) != "abc" {
		t.Errorf("its signature is %q, %v", got, err)
	}
}
