package body

import (
	"strings"
	"testing"
)

func TestTheTextOfAPageReadsAsThePageDoes(t *testing.T) {
	const plan = "https://example.org/plan"
	for name, c := range map[string]struct{ html, want string }{
		"a word in two styles":        {"<p>Hello <b>Ro</b>bin, see <i>x</i><sup>2</sup>.</p>", "Hello Robin, see x2."},
		"the source's own shape":      {"<div>\n   one\n\n   two\t three\n</div>\n\n<div>four</div>", "one two three\nfour"},
		"paragraphs":                  {"<p>one</p>\n<p>two</p><div>three</div>", "one\n\ntwo\n\nthree"},
		"line breaks":                 {"one<br>two<br><br>three<br>", "one\ntwo\n\nthree"},
		"many line breaks":            {"one" + strings.Repeat("<br>", 9) + "two", "one\n\n\ntwo"},
		"empty paragraphs":            {"<p>one</p><p>&#32;</p><p></p><p>two</p>", "one\n\ntwo"},
		"a no-break space":            {"a&nbsp;&nbsp;b", "a\u00a0\u00a0b"},
		"a link":                      {`see <a href="` + plan + `">the plan</a>, please`, "see the plan <" + plan + ">, please"},
		"a link that says it":         {`<a href="` + plan + `/">example.org/plan</a>`, "example.org/plan"},
		"a mail address that says it": {`<a href="mailto:a@x.example">a@x.example</a>`, "a@x.example"},
		"a link within":               {`<a href="#top">up</a> <a name="top">top</a> <a href="javascript:x()">no</a>`, "up top no"},
		"a link round nothing":        {`one<a href="` + plan + `"><img src="cid:a"></a> two`, "one two"},
		"a picture's text":            {`<a href="` + plan + `"><img src="cid:a" alt="Shop now"></a>`, "Shop now <" + plan + ">"},
		"a list":                      {"<p>Buy:</p><ul>\n<li>bread</li>\n<li><p>butter<br>and jam</p></li></ul>then", "Buy:\n\n- bread\n- butter\n  and jam\n\nthen"},
		"a numbered list":             {"<ol start=3><li>one<li>two</ol>", "3. one\n4. two"},
		"a list in a list":            {"<ol><li>one<ul><li>a<li>b</ul><li>two</ol>", "1. one\n  - a\n  - b\n2. two"},
		"an empty item":               {"<ul><li></li><li>one</li></ul>two", "- one\n\ntwo"},
		"a quote":                     {"<p>Yes.</p><blockquote><p>one</p><p>two</p></blockquote><p>Bye</p>", "Yes.\n\n> one\n>\n> two\n\nBye"},
		"a quote in a quote":          {"<blockquote>one<blockquote>two</blockquote>three</blockquote>", "> one\n>\n>> two\n>\n> three"},
		"a list in a quote":           {"<blockquote><ul><li>one</ul></blockquote>", "> - one"},
		"cells":                       {"<table><tr><th>Name</th><th>Sum</th></tr>\n<tr><td>Bo</td><td>12</td></tr></table>", "Name Sum\nBo 12"},
		"tables for layout":           {"<table><tr><td><table><tr><td><div>one</div></td></tr></table></td><td><p>two</p></td></tr></table>", "one\n\ntwo"},
		"preformatted":                {"<pre>if x {\n    y()\n\n}</pre>", "if x {\n    y()\n\n}"},
		"a rule":                      {"one<hr>two", "one\n\n---\n\ntwo"},
		"what is hidden": {
			`<div style="display:none">preview</div><p style="color:red; Display : NONE !important">a</p><span style="mso-hide:all">b</span><span hidden>c</span><i style="visibility:hidden">d</i><p style="display:block">shown</p>`,
			"shown",
		},
		"what is no text":     {"<title>T</title><style>p{}</style><script>x()</script><template>t</template><!-- c --><noscript>no script</noscript>", "no script"},
		"a page without text": {"<div><img src=\"cid:a\"></div>", ""},
	} {
		got, err := htmlText([]byte(c.html), toRead, MaxText)
		if err != nil {
			t.Fatal(err)
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

func TestThePreviewOfAPageHasWhatItHidesForThatAndNoAddresses(t *testing.T) {
	const page = `<div style="display:none">In short</div><p>See <a href="https://example.org/plan">the plan</a></p>`
	got, err := htmlText([]byte(page), toPreview, MaxText)
	if want := "In short\n\nSee the plan"; err != nil || got != want {
		t.Errorf("%q, %v, want %q", got, err, want)
	}
}

func TestTheTextOfAPageEndsAtItsLimit(t *testing.T) {
	got, err := htmlText([]byte(strings.Repeat("<p>æøå</p>", 1000)), toRead, 100)
	if err != nil || len(got) > 100 || len(got) < 90 || !strings.HasPrefix(got, "æøå\n\næøå") || strings.ContainsRune(got, '\ufffd') {
		t.Errorf("%d bytes, %q, %v, want whole characters up to 100 bytes", len(got), got, err)
	}
}
