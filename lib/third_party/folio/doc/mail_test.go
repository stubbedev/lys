package doc

import (
	"errors"
	"testing"

	"github.com/stubbedev/lys/lib/third_party/folio/html"
	"github.com/stubbedev/lys/lib/third_party/folio/html/mailtest"
)

// A message opens as one, even with a header field written in raw
// ISO-8859-1, which is no UTF-8 text; a binary file headed like no
// message does not open.
func TestAMessageOpensAsOne(t *testing.T) {
	d, err := Load([]byte("Message-ID: <1@x>\r\nSubject: Caf\xe9\r\n\r\nHello\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if b, ok := d.(bookDoc); !ok || b.d.Kind() != html.KindMail {
		t.Fatalf("the message opens as %T, want a book of mail", d)
	}
	if _, err := Load([]byte("Notes\xe9: x\r\n\r\nHello\r\n")); err == nil {
		t.Error("a binary file headed like no message opens")
	}
}

// A link to a message's attachment leads to the file, which the document
// hands over by the link's path; a path naming none is ErrNoAttachment,
// and so is any path of a document that carries no files.
func TestAMessagesAttachmentLinkLeadsToItsFile(t *testing.T) {
	d, err := Load(mailtest.Attaching("notes.txt", "text/plain", []byte("Attached notes")))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	p, err := d.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	var to string
	for _, l := range p.Links() {
		if l.Attachment != "" {
			if l.Page != -1 || l.URI != "" {
				t.Errorf("the attachment's link %+v leads elsewhere too", l)
			}
			to = l.Attachment
		}
	}
	if data, err := d.Attachment(to); err != nil || string(data) != "Attached notes" {
		t.Fatalf("the attachment at %q holds %q, %v, want its notes", to, data, err)
	}
	if _, err := d.Attachment("mail/9/other.txt"); !errors.Is(err, ErrNoAttachment) {
		t.Errorf("a path naming no attachment = %v, want ErrNoAttachment", err)
	}
	svg, err := Load([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="4" height="4"/>`))
	if err != nil {
		t.Fatal(err)
	}
	defer svg.Close()
	if _, err := svg.Attachment(to); !errors.Is(err, ErrNoAttachment) {
		t.Errorf("a drawing's attachment = %v, want ErrNoAttachment", err)
	}
}
