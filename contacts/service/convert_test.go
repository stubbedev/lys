package service

import (
	"testing"

	"github.com/stubbedev/lys/lib/vcard"
)

func FuzzRead(f *testing.F) {
	for _, seed := range []string{
		"BEGIN:VCARD\r\nVERSION:3.0\r\nFN:Ada\r\nitem1.TEL:1\r\nitem1.X-ABLabel:_$!<Mobile>!$_\r\nX-ODD;A=\"b:c\":d\\,e\r\nEND:VCARD\r\n",
		"BEGIN:VCARD\nVERSION:2.1\nN;CHARSET=ISO-8859-1;ENCODING=QUOTED-PRINTABLE:M=FCller;J=FCrgen\nTEL;CELL;PREF:+45 1\nEND:VCARD\n",
		"BEGIN:VCARD\r\nVERSION:4.0\r\nFN:Bea\r\nBDAY:--0229\r\nEMAIL;PREF=1;TYPE=work:bea@example.org\r\nPHOTO:data:image/png;base64,aGk=\r\nEND:VCARD\r\n",
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, file []byte) {
		if len(file) > 4096 {
			t.Skip()
		}
		cards, err := cardsOf(file)
		if err != nil {
			t.Skip()
		}
		for _, c := range cards {
			was, err := vcard.Encode(c)
			if err != nil || c.DisplayName() == "" {
				continue
			}
			from := contactOf(c)
			same, err := applied(c, from, from)
			if err != nil {
				continue
			}
			if is, err := vcard.Encode(same); err != nil || string(is) != string(was) {
				t.Fatalf("nothing changed, and yet, %v:\n%q\nof\n%q", err, is, was)
			}
			to := from
			to.Note = "a note"
			noted, err := applied(c, from, to)
			if err != nil {
				t.Fatal(err)
			}
			if is := contactOf(noted); is.Note != to.Note || stale(noted, from, to) {
				t.Fatalf("a note made %+v of %+v", is, from)
			}
		}
	})
}
