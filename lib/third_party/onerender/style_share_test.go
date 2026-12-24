package onerender

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/third_party/onehtml"
)

func shareTestPage(t *testing.T, html string) *Page {
	t.Helper()
	doc, err := onehtml.Parse(strings.NewReader(html))
	if err != nil {
		t.Fatal(err)
	}
	p := NewPage(Options{Width: 600, Height: 800, DevicePixelRatio: 2})
	if err := p.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	return p
}

func stylesOf(p *Page, tag string) []*Style {
	var styles []*Style
	for i := range p.tree.nodes {
		if n := &p.tree.nodes[i]; n.kind == NodeElement && n.tag == tag {
			styles = append(styles, n.style)
		}
	}
	return styles
}

func TestACellThatSetsTheDefaultPaddingKeepsIt(t *testing.T) {
	const plain, own = `<td>text`, `<td style="padding:1px">text`
	for _, cells := range [][]string{{plain, plain, own, own}, {own, own, plain, plain}} {
		p := shareTestPage(t, `<table cellpadding=9><tr>`+strings.Join(cells, "")+`</table>`)
		for i, st := range stylesOf(p, "td") {
			want := PxLength(9)
			if cells[i] == own {
				want = PxLength(1)
			}
			if st.Padding != [4]Length{want, want, want, want} {
				t.Errorf("cell %d, %s, is padded %v, want %v", i, cells[i], st.Padding, want)
			}
		}
	}
}

func TestAnElementOfNoLanguageDoesNotShareTheStyleOfOneThatInherits(t *testing.T) {
	const inherits, none, own = `<p>text`, `<p lang="">text`, `<p lang=ko>text`
	languages := map[string]string{inherits: "ja", none: "", own: "ko"}
	for _, paragraphs := range [][]string{{inherits, none, own, inherits, none, own}, {none, inherits, none, inherits}} {
		p := shareTestPage(t, `<div lang=ja>`+strings.Join(paragraphs, "")+`</div>`)
		for i, st := range stylesOf(p, "p") {
			if want := languages[paragraphs[i]]; st.Lang != want {
				t.Errorf("paragraph %d, %s, is in the language %q, want %q", i, paragraphs[i], st.Lang, want)
			}
		}
	}
}

// A message is tables in tables, and a style is several kilobytes.
func TestElementsThatLookTheSameShareAStyle(t *testing.T) {
	const row = `<table width=600 cellpadding=0 align=center style="margin:0;padding:4px"><tr><td style="color:#333"><center><font color=red>` +
		`<img src="cid:%[1]d" alt="picture %[1]d" width=20 height=10><b>Item</b></font></center></td><td align=right>10,00</td></tr></table>`
	html := strings.Builder{}
	const rows = 20
	for i := range rows {
		fmt.Fprintf(&html, row, i)
	}
	p := shareTestPage(t, html.String())
	for tag, looks := range map[string]int{"table": 1, "tr": 1, "td": 2, "center": 1, "font": 1, "img": 1, "b": 1} {
		styles := stylesOf(p, tag)
		distinct := map[*Style]bool{}
		for _, st := range styles {
			distinct[st] = true
		}
		if len(styles) != rows*looks || len(distinct) != looks {
			t.Errorf("%d %s elements have %d styles, want %d elements and %d styles", len(styles), tag, len(distinct), rows*looks, looks)
		}
	}
}

func TestASharedStyleIsTheOneTheElementWouldHaveAlone(t *testing.T) {
	styleClassVerify, styleClassSame = true, styleEqual
	defer func() { styleClassVerify, styleClassSame = false, nil }()
	tables := []string{`<table>`, `<table border=1>`, `<table border=0>`, `<table border=3 bordercolor=red>`, `<table cellpadding=9>`, `<table cellspacing=7 align=center>`,
		`<table align=right width=300 bgcolor=#eee>`, `<table style="border:2px outset gray" border=1>`, `<table rules=all frame=box>`, `<table style="border-spacing:2px" cellspacing=5>`}
	cells := []string{`<td>`, `<td style="padding:1px">`, `<td align=right>`, `<td style="border:0">`, `<td width=50 height=20 valign=top>`, `<th>`, `<th style="font-weight:bold;text-align:center">`, `<td nowrap bgcolor=blue>`}
	contents := []string{`text`, `<img src="cid:0" border=2>`, `<img src="cid:0" style="border:0" border=2 hspace=3>`, `<img src="cid:0" vspace=4 align=left width=30>`,
		`<font size=5 face=serif>text</font>`, `<font color=red size="+1">text</font>`, `<center>text</center>`, `<a href="x">link</a>`, `<a name=x>no link</a>`}
	html := strings.Builder{}
	for range 2 {
		for _, table := range tables {
			html.WriteString(table)
			for i, content := range contents {
				html.WriteString(`<tr height=30>`)
				for _, cell := range cells[i%2:] {
					html.WriteString(cell + content)
				}
			}
			html.WriteString(`</table>`)
		}
	}
	for _, sheet := range []string{``, `<!DOCTYPE html>`, `<style>table{margin:4px} td{padding:1px} img{border:0;max-width:100%} .x{color:red}</style>`} {
		shareTestPage(t, sheet+html.String())
	}
}
