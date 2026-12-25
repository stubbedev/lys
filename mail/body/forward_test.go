package body

import (
	"slices"
	"strings"
	"testing"
)

const newsletter = `<html lang="da"><head><style>
/* theirs */ body { margin: 0 } html body .card, :root > table { color: red }
@import url("https://example.com/more.css");
@font-face { font-family: Arial; src: url(https://example.com/a.woff) }
.card, h1 { background: url('cid:back') } * { box-sizing: border-box } body.dark td { color: #fff }
@media (max-width: 600px) { .card, body { width: 100% } }
</style><script>steal()</script></head>
<body class="dark" bgcolor="#112233" style="padding:4px" onload="steal()">
<style media="screen">p { color: blue }</style>
<table width="600"><tr><td class="card">Total</td><td>42</td></tr></table>
<img src="cid:logo%20one" alt="logo"><img src="https://example.com/wide.png" width="600" height="1">
<img src="https://example.com/open?id=1" width="1" height="1"><img src="https://example.com/open?id=2" style="width: 1px; height:0px">
<img src="https://example.com/open?id=3" style="display:none"><a href="javascript:steal()">off</a>
</body></html>`

func forward(t *testing.T, page string) Forward {
	t.Helper()
	f, err := NewForward(page)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func below(t *testing.T, f Forward, written string) string {
	t.Helper()
	page, err := f.Below(written)
	if err != nil {
		t.Fatal(err)
	}
	return page
}

func TestAForwardKeepsThePageAndLeavesOutWhatRunsAndWatches(t *testing.T) {
	f := forward(t, newsletter)
	page := below(t, f, `<html><body><div>see below</div></body></html>`)
	for _, want := range []string{
		`<div>see below</div><div class="lys-forwarded"><div class="lys-forwarded-page dark" style="background-color:#112233;padding:4px" lang="da">`,
		`<table width="600"><tbody><tr><td class="card">Total</td><td>42</td></tr></tbody></table>`,
		`src="cid:logo%20one"`, `src="https://example.com/wide.png"`, `<a>off</a>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %s", want)
		}
	}
	for _, gone := range []string{"steal", "open?id", "@import", "@font-face", "theirs"} {
		if strings.Contains(page, gone) {
			t.Errorf("the page holds %q", gone)
		}
	}
	if !strings.Contains(f.Text, "Total") || strings.Contains(f.Text, "color") {
		t.Errorf("it reads %q", f.Text)
	}
	if want := []string{"back", "logo one"}; !slices.Equal(f.Pictures, want) {
		t.Errorf("it shows the pictures %q, want %q", f.Pictures, want)
	}
	if t.Failed() {
		t.Log(page)
	}
}

func TestTheStylesOfAForwardReachItsOwnPartAlone(t *testing.T) {
	const part, page = ".lys-forwarded ", ".lys-forwarded>.lys-forwarded-page"
	for sheet, want := range map[string]string{
		`p{color:red}`:                          part + `p{color:red}`,
		`a:hover, td > b{x:y}`:                  part + `a:hover,` + part + `td > b{x:y}`,
		`body{margin:0}`:                        page + `{margin:0}`,
		`HTML > Body p{x:y}`:                    page + ` p{x:y}`,
		`html.a body.b p{x:y}`:                  page + `.b p{x:y}`,
		`:root{--a:1}`:                          page + `{--a:1}`,
		`:is(a, b) i{x:y}`:                      part + `:is(a, b) i{x:y}`,
		`body>p,.body{x:y}`:                     page + `>p,` + part + `.body{x:y}`,
		`@media print{p{x:y} body{x:y}}`:        "@media print{" + part + "p{x:y}\n" + page + "{x:y}\n}",
		`@supports (a:b){@media print{p{x:y}}}`: "@supports (a:b){@media print{" + part + "p{x:y}\n}\n}",
		`@keyframes a{from{x:y}}`:               `@keyframes a{from{x:y}}`,
		`@page{margin:0} @font-face{x:y}`:       ``,
		`@import "a.css"; @charset "utf-8";`:    ``,
		`p{color:red`:                           part + `p{color:red}`,
		`}</b> p{x:y} i{color:"}`:               part + "}</b> p{x:y}\n" + part + `i{color:"}"}`,
		`<!-- p{x:y} -->`:                       part + `p{x:y}`,
	} {
		f := forward(t, `<html><head><style>`+sheet+`</style></head><body>x</body></html>`)
		if got := strings.TrimSpace(f.styles); got != want {
			t.Errorf("%s\n is %s\nwant %s", sheet, got, want)
		}
	}
}

func TestAForwardIsCutFromThePageItWasPutIn(t *testing.T) {
	const written = `<html><head></head><body><div>one</div><blockquote>two</blockquote></body></html>`
	f := forward(t, newsletter)
	page := below(t, f, written)
	rest, again, ok, err := CutForward(page)
	if err != nil || !ok || rest != written {
		t.Fatalf("cut %t, %v: %s", ok, err, rest)
	}
	if again.styles != f.styles || again.part != f.part || again.Text != f.Text || !slices.Equal(again.Pictures, f.Pictures) {
		t.Errorf("cut out it is\n%+v\nwant\n%+v", again, f)
	}
	if twice := below(t, again, rest); twice != page {
		t.Errorf("put in again the page is\n%s\nwant\n%s", twice, page)
	}
}

func TestAPageWithoutAForwardIsLeftAsItIs(t *testing.T) {
	for name, page := range map[string]string{
		"none":                   `<html><body><div>one</div></body></html>`,
		"text below it":          `<html><body><div class="lys-forwarded"><div>a</div></div><div>one</div></body></html>`,
		"within a quote":         `<html><body><blockquote><div class="lys-forwarded">a</div></blockquote></body></html>`,
		"an empty page":          ``,
		"a class that begins so": `<html><body><div class="lys-forwarded-page">a</div></body></html>`,
	} {
		rest, _, ok, err := CutForward(page)
		if err != nil || ok || rest != page {
			t.Errorf("%s: cut %t, %v: %s", name, ok, err, rest)
		}
	}
}

func TestAForwardOfAForwardIsOne(t *testing.T) {
	first := below(t, forward(t, newsletter), `<html><body><div>first</div></body></html>`)
	second := below(t, forward(t, first), `<html><body><div>second</div></body></html>`)
	rest, f, ok, err := CutForward(second)
	if err != nil || !ok || strings.Contains(rest, "first") || !strings.Contains(f.Text, "first") || !strings.Contains(f.Text, "Total") {
		t.Errorf("cut %t, %v: %q above %q", ok, err, rest, f.Text)
	}
}
