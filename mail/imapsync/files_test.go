package imapsync

import (
	"testing"

	"github.com/stubbedev/lys/mail/third_party/goimap"
)

func TestThePaperclipMarksWhatTheReaderListsAsAFile(t *testing.T) {
	part := func(kind, subtype, name, disposition, id string) *imap.BodyStructureSinglePart {
		p := &imap.BodyStructureSinglePart{Type: kind, Subtype: subtype, ID: id, Extended: &imap.BodyStructureSinglePartExt{}}
		if name != "" {
			p.Params = map[string]string{"name": name}
		}
		if disposition != "" {
			p.Extended.Disposition = &imap.BodyStructureDisposition{Value: disposition}
		}
		return p
	}
	multi := func(subtype string, children ...imap.BodyStructure) *imap.BodyStructureMultiPart {
		return &imap.BodyStructureMultiPart{Subtype: subtype, Children: children}
	}
	text, page := part("text", "plain", "", "", ""), part("TEXT", "HTML", "", "inline", "")
	for name, c := range map[string]struct {
		structure imap.BodyStructure
		want      bool
	}{
		"text":                     {text, false},
		"two versions":             {multi("alternative", text, page), false},
		"a picture the text shows": {multi("related", page, part("image", "png", "a.png", "inline", "<a@x>")), false},
		"a picture attached":       {multi("related", page, part("image", "png", "a.png", "attachment", "<a@x>")), true},
		"a picture beside":         {multi("mixed", text, part("image", "png", "a.png", "", "")), true},
		"a document":               {multi("mixed", multi("alternative", text, page), part("application", "pdf", "a.pdf", "", "")), true},
		"a text with a name":       {multi("mixed", text, part("text", "plain", "log.txt", "", "")), true},
		"a text attached":          {multi("mixed", text, part("text", "plain", "", "Attachment", "")), true},
		"a version with a name":    {multi("Alternative", text, part("text", "html", "page.html", "", "")), false},
		"a file among versions":    {multi("alternative", text, part("text", "calendar", "invite.ics", "attachment", "")), true},
		"a PGP signature":          {multi("signed", text, part("application", "PGP-Signature", "signature.asc", "attachment", "")), false},
		"an S/MIME signature":      {multi("signed", text, part("application", "x-pkcs7-signature", "smime.p7s", "attachment", "")), false},
		"a file that is signed":    {multi("signed", multi("mixed", text, part("application", "pdf", "a.pdf", "", "")), part("application", "pgp-signature", "", "", "")), true},
	} {
		if got := carriesFiles(c.structure); got != c.want {
			t.Errorf("%s: %t, want %t", name, got, c.want)
		}
	}
}
