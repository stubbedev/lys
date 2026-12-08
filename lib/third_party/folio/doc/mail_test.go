package doc

import (
	"testing"

	"github.com/stubbedev/lys/lib/third_party/folio/html"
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
