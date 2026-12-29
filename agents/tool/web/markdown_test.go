package web

import (
	"net/url"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func read(t testing.TB, page string, plain bool) string {
	t.Helper()
	at, err := url.Parse("https://page.example/dir/page")
	if err != nil {
		t.Fatal(err)
	}
	root, err := html.Parse(strings.NewReader(page))
	if err != nil {
		t.Skip(err)
	}
	return written(root, at, plain)
}

func TestAPageAsMarkdown(t *testing.T) {
	long := "<p>" + strings.Repeat("word ", 50) + "</p>"
	for page, want := range map[string]string{
		"<h2> A \n b </h2><p>one<p>two<hr>":                                          "## A b\n\none\n\ntwo\n\n---",
		"a <b>b</b>, <em> c</em><br>d <code>e</code>":                                "a **b**, *c*\nd `e`",
		`<a href="/x (1)">up</a> <a href="#y">here</a> <a href="javascript:z">z</a>`: "[up](https://page.example/x%20%281%29) here z",
		`<a href="x"></a><b> </b>end`:                                                "end",
		`<base href="https://b.example/"><a href="x">x</a>`:                          "[x](https://b.example/x)",
		"<ul><li>a<li>b<ul><li>c</ul></ul>":                                          "- a\n- b\n  - c",
		`<ol start=9><li>a<li><p>b<p>c</ol>`:                                         "9. a\n10. b\n    c",
		"<pre><code class='x language-go'>if a {\n\tb\n}\n</code></pre>":             "```go\nif a {\n\tb\n}\n```",
		"<pre>```</pre>":                                                            "````\n```\n````",
		"<blockquote>a<p>b</blockquote>":                                            "> a\n> \n> b",
		"<table><tr><th>a<th>b|c<tr><td>1<td><p>2<p>3</table>":                      "| a | b\\|c |\n| --- | --- |\n| 1 | 2 3 |",
		"<table><tr><td><table><tr><td>in</table><td>out</table>":                   "| in |\n| --- |\n\nout",
		`<img src=x alt="a cat"><img src=y>`:                                        "[picture: a cat]",
		"<nav>menu</nav>text<footer>foot</footer>":                                  "text",
		"<nav>menu</nav>":                                                           "menu",
		"<p>round" + long + "<main>main" + long + "</main>":                         "main\n\n" + strings.TrimSpace(strings.Repeat("word ", 50)),
		`a<p hidden>b</p><p style="display:none">c</p><script>d</script><!-- e -->`: "a",
		`<a href=x><h3>card</h3><p>text</a>`:                                        "### card\n\n[text](https://page.example/dir/x)",
	} {
		if got := read(t, page, false); got != want {
			t.Errorf("%s\ngives %q\nwant  %q", page, got, want)
		}
	}
	if got := read(t, "<h1>a</h1><ul><li><a href=x>b</a> <b>c</b></ul><pre>d</pre>", true); got != "a\n\n- b c\n\nd" {
		t.Errorf("as text it is %q", got)
	}
}

func FuzzMarkdown(f *testing.F) {
	f.Add("<table><tr><td><ul><li><pre>`</table>", false)
	f.Add(strings.Repeat("<ul><li><blockquote><b>x", 300), true)
	f.Fuzz(func(t *testing.T, page string, plain bool) {
		if len(page) > 1<<12 {
			return
		}
		if out := read(t, page, plain); len(out) > 64*len(page)+1<<12 {
			t.Errorf("%d bytes became %d", len(page), len(out))
		}
	})
}
