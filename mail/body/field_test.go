package body

import (
	"maps"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/mediatype"
)

func TestParseStructuredReadsWhatReads(t *testing.T) {
	for in, want := range map[string]structured{
		`text/html; charset=utf-8`:                                                      {mediatype.HTML, map[string]string{"charset": "utf-8"}},
		`Text/HTML ; Charset="UTF-8"; format=flowed`:                                    {mediatype.HTML, map[string]string{"charset": "UTF-8", "format": "flowed"}},
		`text/plain; charset=utf-8;;`:                                                   {mediatype.Text, map[string]string{"charset": "utf-8"}},
		`text/plain; name=my file.txt`:                                                  {mediatype.Text, map[string]string{"name": "my file.txt"}},
		`text/plain; name=report (1).txt; charset=utf-8`:                                {mediatype.Text, map[string]string{"name": "report (1).txt", "charset": "utf-8"}},
		`text/plain; charset: utf-8`:                                                    {mediatype.Text, map[string]string{}},
		`text/plain charset=utf-8`:                                                      {mediatype.Text, map[string]string{"charset": "utf-8"}},
		`(a note) text/plain; x=1; x=2`:                                                 {mediatype.Text, map[string]string{"x": "1"}},
		`attachment; filename="a;b \"c\" \d.txt"; size=3`:                               {"attachment", map[string]string{"filename": `a;b "c" \d.txt`, "size": "3"}},
		`attachment; filename="never closed`:                                            {"attachment", map[string]string{"filename": "never closed"}},
		`attachment; filename=x; filename*=utf-8''%e2%82%ac`:                            {"attachment", map[string]string{"filename": "€"}},
		`attachment; filename*=iso-8859-1'da'r%F8d`:                                     {"attachment", map[string]string{"filename": "rød"}},
		`attachment; filename*=plain%20text`:                                            {"attachment", map[string]string{"filename": "plain text"}},
		`attachment; filename*1*=%F8d; filename*0*=windows-1252''r; filename*2=" 5%25"`: {"attachment", map[string]string{"filename": "rød 5%25"}},
		`attachment; filename*0=a; filename*2=c; filename*x=d; filename*-1=e; *=f`:      {"attachment", map[string]string{"filename": "a"}},
		``:    {"", map[string]string{}},
		`;=;`: {"", map[string]string{}},
	} {
		got := parseStructured(in)
		if got.value != want.value || !maps.Equal(got.params, want.params) {
			t.Errorf("%s\nreads as %q %q\nwant     %q %q", in, got.value, got.params, want.value, want.params)
		}
	}
}

func TestAMessageWithAFaultyTypeShowsItsText(t *testing.T) {
	const parts = "--b\r\nContent-Type: text/plain\r\n\r\nthe body\r\n--b\r\nContent-Type: application/pdf; name=a.pdf\r\n\r\npdf\r\n--b--\r\n"
	for name, c := range map[string]struct {
		header, body, text string
		files              int
	}{
		"stray semicolons":            {"text/plain; charset=utf-8;;", "the body", "the body", 0},
		"a colon for an equals sign":  {"text/plain; charset: utf-8", "the body", "the body", 0},
		"no subtype":                  {"text", "the body", "the body", 0},
		"no type at all":              {"; charset=utf-8", "the body", "the body", 0},
		"a charset with a comment":    {"text/plain; charset=iso-8859-1 (Latin 1)", "gr\xf8d", "grød", 0},
		"no boundary":                 {"multipart/mixed", parts, "the body", 1},
		"another boundary":            {"multipart/mixed; boundary=c", parts, "the body", 1},
		"no boundary and no parts":    {"multipart/mixed", "the body\r\n-- \r\nme\r\n--\r\n----\r\n----\r\n", "the body\r\n-- \r\nme\r\n--\r\n----\r\n----\r\n", 0},
		"a boundary that never comes": {"multipart/mixed; boundary=c", "the body", "the body", 0},
	} {
		t.Run(name, func(t *testing.T) {
			b, err := Parse([]byte("Content-Type: " + c.header + "\r\n\r\n" + c.body))
			if err != nil {
				t.Fatal(err)
			}
			if b.Text != c.text || len(b.Attachments) != c.files {
				t.Errorf("text %q and files %+v, want %q and %d", b.Text, b.Attachments, c.text, c.files)
			}
		})
	}
}

func TestAnAttachmentKeepsItsNameWhateverItsHeader(t *testing.T) {
	for header, want := range map[string]Attachment{
		"Content-Type: application/pdf\r\nContent-Disposition: attachment; filename=my report.pdf":                             {Type: mediatype.PDF, Name: "my report.pdf"},
		"Content-Type: application/pdf\r\nContent-Disposition: attachment; filename=rødgrød.pdf":                               {Type: mediatype.PDF, Name: "rødgrød.pdf"},
		"Content-Type: application/pdf\r\nContent-Disposition: attachment;; filename=a.pdf; date=Mon, 2 Mar 2026":              {Type: mediatype.PDF, Name: "a.pdf"},
		"Content-Type: application/pdf\r\nContent-Disposition: attachment; filename*0*=iso-8859-1''r%F8d; filename*1*=%F8.pdf": {Type: mediatype.PDF, Name: "rødø.pdf"},
		"Content-Type: pdf; name=a.pdf":        {Type: mediatype.Bytes, Name: "a.pdf"},
		"Content-Type: application/pdf; name=": {Type: mediatype.PDF},
	} {
		raw := "Content-Type: multipart/mixed; boundary=b\r\n\r\n--b\r\n\r\nhi\r\n--b\r\n" + header + "\r\n\r\nx\r\n--b--\r\n"
		b, err := Parse([]byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		want.Part, want.Size = "2", 1
		if len(b.Attachments) != 1 || b.Attachments[0] != want {
			t.Errorf("%s\nlists %+v, want %+v", strings.ReplaceAll(header, "\r\n", "; "), b.Attachments, want)
		}
	}
}
