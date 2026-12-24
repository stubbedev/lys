package body

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/htmlmark"
)

const (
	marked    = `<details ` + htmlmark.Quote + `="" open=""><summary></summary>`
	unmarked  = `</details>`
	wordLine  = `border:none;border-top:solid #E1E1E1 1.0pt;padding:3.0pt 0cm 0cm 0cm`
	wordHead  = `<div><div style="` + wordLine + `"><p>From: Ada</p></div></div>`
	gmailHead = `<div class="gmail_attr">On Monday Ada wrote:<br/></div>`
)

var longQuote = strings.Repeat("<p>what was said</p>", foldedLines)

// foldsOf is the page a message with html shows, "[" and "]" where the quote is
// marked.
func foldsOf(t *testing.T, html, subject string) string {
	t.Helper()
	s, err := sanitize([]byte(`<html><head></head><body>`+html+`</body></html>`), locationsOf(&walker{}), subject)
	if err != nil {
		t.Fatal(err)
	}
	page := strings.TrimSuffix(strings.TrimPrefix(string(s.markup), `<html><head></head><body>`), `</body></html>`)
	if strings.Contains(page, marked) {
		page = strings.NewReplacer(marked, "[", unmarked, "]").Replace(page)
	}
	return strings.ReplaceAll(page, longQuote, "LONG")
}

func TestTheMessagesQuotedAtTheEndAreMarked(t *testing.T) {
	for name, c := range map[string]struct{ subject, html, want string }{
		"Gmail": {
			"Re: Lunch", `<div>yes</div><div class="gmail_quote gmail_quote_container">` + gmailHead + `<blockquote class="gmail_quote">LONG</blockquote></div>`,
			`<div>yes</div>[<div class="gmail_quote gmail_quote_container">` + gmailHead + `<blockquote class="gmail_quote">LONG</blockquote></div>]`,
		},
		"Apple Mail":         {"Re: Lunch", `yes<div><br/><blockquote type="cite">LONG</blockquote></div><br/>`, `yes<div><br/>[<blockquote type="cite">LONG</blockquote>]</div><br/>`},
		"Outlook":            {"RE: Lunch", `<div class="WordSection1"><p>yes</p>` + wordHead + `LONG</div>`, `<div class="WordSection1"><p>yes</p>[` + wordHead + `LONG]</div>`},
		"Outlook on the web": {"Sv: Lunch", `<div>yes</div><div id="appendonsend"></div><hr/><div id="divRplyFwdMsg">From: Ada</div>LONG`, `<div>yes</div>[<div id="appendonsend"></div><hr/><div id="divRplyFwdMsg">From: Ada</div>LONG]`},
		"in a cell":          {"Re: Lunch", `<table><tbody><tr><td>yes` + wordHead + `LONG</td></tr></tbody></table>`, `<table><tbody><tr><td>yes[` + wordHead + `LONG]</td></tr></tbody></table>`},
		"a counter below it": {"Re: Lunch", `yes<blockquote type="cite">LONG</blockquote><img src="cid:a" width="1" height="1"/>`, `yes[<blockquote type="cite">LONG</blockquote>]<img src="cid:a" width="1" height="1"/>`},
		"the last of two":    {"Re: Lunch", `<blockquote type="cite">LONG</blockquote>yes<blockquote type="cite">LONG</blockquote>`, `<blockquote type="cite">LONG</blockquote>yes[<blockquote type="cite">LONG</blockquote>]`},
	} {
		if got := foldsOf(t, strings.ReplaceAll(c.html, "LONG", longQuote), c.subject); got != c.want {
			t.Errorf("%s: the page is\n%s, want\n%s", name, got, c.want)
		}
	}
}

func TestAnyOtherQuoteIsLeftAsItIs(t *testing.T) {
	const quote = `<blockquote type="cite">LONG</blockquote>`
	for name, c := range map[string]struct{ subject, html string }{
		"answered below":           {"Re: Lunch", `hello` + quote + `<p>yes</p>`},
		"answered in the middle":   {"Re: Lunch", `hello` + quote + `yes` + quote + `no`},
		"a picture below":          {"Re: Lunch", `hello` + quote + `<img src="cid:a"/>`},
		"of a few lines":           {"Re: Lunch", `yes<blockquote type="cite"><p>lunch?</p></blockquote>`},
		"nothing said above":       {"Re: Lunch", quote},
		"nothing seen above":       {"Re: Lunch", `<div style="display:none">seen by nobody</div>` + quote},
		"forwarded":                {"Fwd: Lunch", `see below` + quote},
		"forwarded by Outlook":     {"FW: Lunch", `see below` + wordHead + `LONG`},
		"Outlook's and no reply":   {"Lunch", `see below` + wordHead + `LONG`},
		"Gmail's forward":          {"Lunch", `see below<div class="gmail_quote"><div class="gmail_attr">Forwarded message</div>LONG</div>`},
		"no message's":             {"News", `they say<blockquote>LONG</blockquote>`},
		"more after Outlook's end": {"Re: Lunch", `<div>yes` + wordHead + `LONG</div><p>and more</p>`},
	} {
		if got := foldsOf(t, strings.ReplaceAll(c.html, "LONG", longQuote), c.subject); got != c.html {
			t.Errorf("%s: the page is\n%s, want\n%s", name, got, c.html)
		}
	}
}

func TestASendersOwnMarksAreTakenOut(t *testing.T) {
	const sent = `yes<details ` + htmlmark.Quote + `="folds" open=""><summary>x</summary>text</details><div DATA-LYS-PLAIN="">y</div>`
	if got, want := foldsOf(t, sent, "Lunch"), `yes<details open=""><summary>x</summary>text</details><div>y</div>`; got != want {
		t.Errorf("the page is\n%s, want\n%s", got, want)
	}
}

func TestTheQuoteAtTheEndOfPlainTextIsMarked(t *testing.T) {
	long := strings.Repeat("> what was said\n", foldedLines+1)
	for text, folds := range map[string]bool{
		"yes\n\nOn Monday Ada wrote:\n" + long:                  true,
		"yes\n" + strings.ReplaceAll(long, "> ", "> > ") + long: true,
		"yes\n> lunch?\n":    false,
		long + "\nyes\n":     false,
		long:                 false,
		"yes\nno\n" + "text": false,
	} {
		page, err := TextPage([]byte(text))
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(string(page), marked+`<blockquote`); got != folds {
			t.Errorf("%q has its quote marked %v:\n%s", text, got, page)
		}
		if !strings.Contains(string(page), "<div style=\"margin:0\" "+htmlmark.Plain) {
			t.Errorf("%q is not marked as plain text", text)
		}
	}
}
