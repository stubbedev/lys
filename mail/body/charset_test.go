package body

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/mediatype"
)

func TestAnHTMLPartsCharsetIsTheHeadersThenTheHeads(t *testing.T) {
	meta := func(charset string) string { return `<html><head><meta charset="` + charset + `"></head><body>` }
	pragma := `<meta http-equiv="Content-Type" content="` + mediatype.HTML + `; charset=windows-1251">`
	for name, c := range map[string]struct{ kind, in, want string }{
		"the head alone":            {mediatype.HTML, meta("windows-1251") + "\xc4\xe0", "Да"},
		"a pragma":                  {mediatype.HTML, pragma + "\xc4\xe0", "Да"},
		"after a false utf-8":       {mediatype.HTML + "; charset=utf-8", pragma + "\xc4\xe0", "Да"},
		"the header first":          {mediatype.HTML + "; charset=iso-8859-1", meta("windows-1251") + "\xc4\xe0", "Äà"},
		"neither, UTF-8":            {mediatype.HTML, "<p>blå", "blå"},
		"neither, western":          {mediatype.HTML, "<p>bl\xe5", "blå"},
		"UTF-8 under a false head":  {mediatype.HTML, meta("windows-1251") + "Да", "Да"},
		"a head naming UTF-8":       {mediatype.HTML, meta("utf-8") + "bl\xe5", "blå"},
		"a head naming nothing":     {mediatype.HTML, meta("x-no-such") + "bl\xe5", "blå"},
		"a head is no text's":       {mediatype.Text, meta("windows-1251") + "\xc4", "Ä"},
		"a charset the web refuses": {mediatype.Text + "; charset=cp850", "gr\x9bd", "grød"},
	} {
		b, err := Parse([]byte("Content-Type: " + c.kind + "\r\n\r\n" + c.in))
		if err != nil {
			t.Fatal(err)
		}
		if got := b.HTML + b.Text; !strings.Contains(got, c.want) || strings.Contains(got, "\ufffd") {
			t.Errorf("%s: %q, want %q in it", name, got, c.want)
		}
	}
}
