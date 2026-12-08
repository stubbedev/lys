// Package vcftest writes vCard files (.vcf) for tests.
package vcftest

import (
	"encoding/base64"
	"strings"
)

// Sample is a vCard file of four cards. Ann Andersen (vCard 3.0), Dr.
// Ann by her N, manager at Example A/S, Sales, her photo pic in the
// line: work phone +45 12 34 56 78, mobile +45 87 65 43 21, home email
// ann@example.com, work address Main Street 1, 1050 Copenhagen, Denmark,
// website https://example.com/ann, born 2 March 1990, her note two lines,
// the second linking to https://example.com/fair. Jürgen Müller (vCard
// 2.1, named by N alone in ISO-8859-1 quoted-printable): home phone +49
// 30 1234, a note folded by a soft line break. Carl (vCard 4.0): email
// carl@example.com, his photo pic in a data: URI. Dora: her photo named
// at https://example.com/dora.png.
func Sample(pic []byte) []byte {
	b64 := base64.StdEncoding.EncodeToString(pic)
	lines := []string{
		"BEGIN:VCARD",
		"VERSION:3.0",
		"FN:Ann Andersen",
		"N:Andersen;Ann;;Dr.;",
		"ORG:Example A/S;Sales",
		"TITLE:Manager",
		"PHOTO;ENCODING=b;TYPE=PNG:" + b64[:len(b64)/2],
		" " + b64[len(b64)/2:],
		"TEL;TYPE=WORK,VOICE:+45 12 34 56 78",
		"TEL;TYPE=CELL:+45 87 65 43 21",
		"item1.EMAIL;TYPE=INTERNET;TYPE=HOME:ann@example.com",
		"ADR;TYPE=WORK:;;Main Street 1;Copenhagen;;1050;Denmark",
		"URL:https://example.com/ann",
		"BDAY:1990-03-02",
		"NOTE:Met at the fair\\, 2025.\\nSee https://example.com/fair.",
		"END:VCARD",
		"BEGIN:VCARD",
		"VERSION:2.1",
		"N;CHARSET=ISO-8859-1;ENCODING=QUOTED-PRINTABLE:M=FCller;J=FCrgen",
		"TEL;HOME;VOICE:+49 30 1234",
		"NOTE;ENCODING=QUOTED-PRINTABLE:A note that runs on=",
		" past a soft break.",
		"END:VCARD",
		"BEGIN:VCARD",
		"VERSION:4.0",
		"FN:Carl",
		"EMAIL:carl@example.com",
		"PHOTO:data:image/png;base64," + b64,
		"END:VCARD",
		"BEGIN:VCARD",
		"VERSION:4.0",
		"FN:Dora",
		"PHOTO;VALUE=uri:https://example.com/dora.png",
		"END:VCARD",
		"",
	}
	return []byte(strings.Join(lines, "\r\n"))
}
