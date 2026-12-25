package onerender

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// partRows and partEvery are the height of the parts the tests paint, and how
// far each starts below the last, in CSS px.
const partRows, partEvery = 37, 29

// painted is an item of a list with all it is painted through.
type painted struct {
	kind    ItemKind
	content uint64
	root    Rect
	inside  string
}

// paintedIn are the items of l that paint in the rows of a part.
func paintedIn(l *DisplayList) []painted {
	items := l.Items()
	var out []painted
	for _, it := range items {
		if !(it.Root.W > 0) || it.Root.Y >= partRows || it.Root.Y+it.Root.H <= 0 {
			continue
		}
		var inside strings.Builder
		for at := it.Parent; at >= 0; at = items[at].Parent {
			fmt.Fprintf(&inside, "%v %x;", items[at].Kind, items[at].Content)
		}
		out = append(out, painted{it.Kind, it.Content, it.Root, inside.String()})
	}
	return out
}

func partOf(t *testing.T, p *Page, y, scale float64) *DisplayList {
	t.Helper()
	var l DisplayList
	if err := p.Paint(&l, PaintOptions{Part: Rect{0, y, 800, partRows}, DevicePixelRatio: scale}); err != nil {
		t.Fatal(err)
	}
	return &l
}

const partLine = `<p>some words of text</p>`

var partLines = strings.Repeat(partLine, 12)

// partPages are pages whose boxes paint beside where they lie, or are not
// where those they hang from are.
var partPages = map[string]string{
	"paragraphs":                         partLines,
	"negative margins":                   strings.Repeat(`<div style="height:40px;margin-bottom:-90px;background:red">a</div><div style="height:60px;border:2px solid">b</div>`, 8),
	"floats":                             strings.Repeat(`<div style="height:5px"><i style="float:left;height:150px;width:20px;background:red">f</i></div>`+partLine, 8),
	"overflow shown":                     strings.Repeat(`<div style="height:10px;background:red"><div style="height:200px;border:1px solid">tall</div></div>`, 8),
	"overflow hidden":                    strings.Repeat(`<div style="height:30px;overflow:hidden;background:red">`+partLine+partLine+partLine+`</div>`, 8),
	"overflow clip margin":               strings.Repeat(`<div style="height:30px;overflow:clip;overflow-clip-margin:90px">`+partLines+`</div>`, 8),
	"a clipped shadow":                   strings.Repeat(`<div style="height:30px;overflow:hidden;box-shadow:0 60px 5px red">`+partLine+`</div>`, 8),
	"absolute boxes":                     partLines + `<div style="position:relative">` + partLine + `<b style="position:absolute;top:-200px;height:20px;background:red">up</b><b style="position:absolute;top:300px;height:20px;background:red">down</b></div>` + partLines,
	"stacking order":                     `<div style="position:relative;z-index:2;height:80px;background:red">` + partLine + `</div><div style="position:relative;z-index:1;top:-60px;height:90px;background:blue">` + partLine + `</div><div style="position:relative;z-index:-1;top:-100px;height:90px;background:lime">` + partLine + `</div>` + partLines,
	"relative far away":                  partLines + `<p style="position:relative;top:-250px">moved</p>` + partLines + `<p style="position:relative;top:350px">moved</p>`,
	"shadows":                            strings.Repeat(`<div style="height:20px;margin:5px;box-shadow:0 90px 30px 8px red,0 -70px 3px blue">s</div>`, 8),
	"an outline":                         strings.Repeat(`<div style="height:20px;outline:9px solid red;outline-offset:50px">s</div>`, 8),
	"an outline around what overflows":   strings.Repeat(`<div style="height:9px;outline:auto red;outline-offset:70px"><p style="height:150px">s</p></div>`, 8),
	"a thick outline":                    strings.Repeat(`<div style="height:20px;outline:80px solid red">s</div>`, 8),
	"an outline within":                  strings.Repeat(`<div style="height:120px;outline:9px solid red;outline-offset:-50px">s</div>`, 5),
	"an outlined link":                   strings.Repeat(`<p><a style="outline:4px solid;outline-offset:40px">a link<br>on lines</a></p>`, 8),
	"text shadows":                       strings.Repeat(`<p style="text-shadow:0 95px 4px red,0 -80px blue">text</p>`, 8),
	"decorations":                        strings.Repeat(`<p style="text-decoration:underline 190px">text <b>bold</b></p>`, 8),
	"a decoration from above":            `<div style="text-decoration:underline;text-underline-offset:85px">` + partLines + `</div>`,
	"decorations of large text on small": strings.Repeat(`<div style="font-size:140px;text-decoration:underline overline wavy"><p style="font-size:5px;line-height:5px">text</p></div>`, 20),
	"a raised word":                      strings.Repeat(`<p style="text-decoration:underline">low <b style="vertical-align:150px">high</b> <b style="vertical-align:-90px">deep</b></p>`, 8),
	"small lines":                        strings.Repeat(`<p style="font-size:60px;line-height:3px">big text</p>`, 12),
	"a table":                            `<table style="background:red" border="1">` + strings.Repeat(`<tr style="background:lime"><td>one<td>`+partLine+`</tr>`, 12) + `</table>`,
	"collapsed borders":                  `<table style="border-collapse:collapse"><tr><td rowspan="6" style="border:120px solid red">tall` + strings.Repeat(`<tr><td style="border:14px solid blue">cell`, 8) + `</table>`,
	"empty rows":                         `<table style="border-collapse:collapse"><tr><td style="border:9px solid red">a<tr style="height:120px"><tr><td style="border:3px solid">b</table>`,
	"columns of a table":                 `<table><colgroup><col style="background:red"><col style="background:blue"></colgroup>` + strings.Repeat(`<tr><td>a<td>b`, 12) + `</table>`,
	"transforms":                         partLines + `<div style="transform:translateY(-200px) rotate(9deg)">` + partLine + `</div>` + partLines + `<p style="transform:translateY(250px)">down</p>`,
	"inside a transform":                 `<div style="transform:translateY(150px) scale(.5)">` + partLines + partLines + `</div>`,
	"planes":                             partLines + `<div style="transform-style:preserve-3d;transform:rotateX(180deg)"><p style="transform:translateZ(9px)">a</p>` + partLines + `</div>`,
	"filters":                            partLines + `<div style="filter:drop-shadow(0 190px 2px red)">` + partLine + `</div>` + partLines,
	"a backdrop":                         partLines + `<div style="backdrop-filter:blur(30px);height:20px"></div>` + partLines,
	"opacity":                            strings.Repeat(`<div style="opacity:.5">`+partLine+`<div style="mix-blend-mode:multiply;background:red">`+partLine+`</div></div>`, 6),
	"clips and masks":                    strings.Repeat(`<div style="clip-path:inset(4px);height:30px;background:red">`+partLine+`</div><div style="mask-image:linear-gradient(#000,transparent);height:50px;background:red">`+partLine+`</div>`, 6),
	"lists":                              `<ol style="list-style-position:outside">` + strings.Repeat(`<li>item<ul><li>inner</ul>`, 10) + `</ol>`,
	"big markers":                        `<style>li::marker{font-size:90px}</style><ul>` + strings.Repeat(`<li style="line-height:9px">item`, 10) + `</ul>`,
	"flex, reversed":                     `<div style="display:flex;flex-direction:column-reverse">` + partLines + `</div>`,
	"a grid":                             `<div style="display:grid;grid-template-columns:1fr 1fr">` + partLines + `<p style="grid-row:1/9;background:red">tall</p></div>`,
	"fractions":                          strings.Repeat(`<div style="border-top:.3px solid;height:.2px;margin:.3px;outline:.2px solid red"></div><u style="font-size:1px">u</u><hr style="border-width:.4px">`, 60),
	"a tall first line":                  `<style>p::first-line{background:red;font-size:90px;line-height:3px}</style>` + strings.Repeat(`<p><span style="font-size:5px">text</span></p>`, 12),
	"a vertical page":                    `<style>html{writing-mode:vertical-rl;font-size:50px;line-height:9px}p{text-decoration:underline 9px;text-shadow:4px 90px red}</style>` + partLines,
	"a vertical table":                   `<table style="writing-mode:vertical-lr;border-collapse:collapse">` + strings.Repeat(`<tr><td style="border-left:160px solid red">a<td style="border-top:140px solid blue">b`, 3) + `</table>` + partLines,
	"sideways text":                      strings.Repeat(`<p style="writing-mode:sideways-lr;font-size:60px;line-height:5px;outline:3px solid">side</p>`, 4) + partLines,
	"ellipsis":                           strings.Repeat(`<div style="width:60px;overflow:hidden;white-space:nowrap;text-overflow:ellipsis">many words <b>in a</b> line</div>`, 10),
	"an ellipsis of large text":          strings.Repeat(`<div style="font-size:90px;line-height:60px;width:60px;overflow:clip visible;white-space:nowrap;text-overflow:ellipsis"><small style="font-size:9px">many words in a line</small></div>`, 10),
	"a clamped block of large text":      strings.Repeat(`<div style="display:-webkit-box;-webkit-box-orient:vertical;-webkit-line-clamp:2;width:90px"><div style="font-size:90px;line-height:20px"><small style="font-size:9px">many words on more lines than it has lines to show them</small></div></div>`, 10),
	"a summary":                          strings.Repeat(`<details style="font-size:80px;line-height:9px">text</details>`, 8),
	"a box scrolled down":                `<div id="scrolled" style="height:200px;overflow:scroll">` + strings.Repeat(partLines, 4) + `</div>` + partLines,
	"legends":                            strings.Repeat(`<fieldset style="height:9px;overflow:hidden;border:9px groove red"><legend style="font-size:60px;margin-bottom:-60px">legend</legend>text</fieldset>`, 6),
	"a legend that does not scroll":      `<fieldset id="scrolled" style="height:200px;overflow:scroll"><legend style="font-size:30px;position:relative;top:250px">legend</legend><p style="height:460px">text</p></fieldset>` + partLines,
	"a scrolled box":                     `<div style="height:200px;overflow:scroll">` + partLines + partLines + `</div>` + partLines,
	"columns":                            `<div style="columns:3;height:200px">` + partLines + partLines + `</div>` + partLines,
	"vertical text":                      `<div style="writing-mode:vertical-rl;height:300px">` + partLines + `</div>` + partLines,
	"a context to join":                  `<div style="position:relative">` + partLine + `<div style="opacity:.5"><i style="position:absolute;top:270px;height:20px;background:red">far</i>` + partLine + `</div>` + partLines + `</div>`,
	"inlines on lines far apart":         `<p style="width:90px;line-height:70px"><a style="border:9px solid;background:red">` + strings.Repeat("words ", 60) + `</a></p>`,
	"wrapped inlines":                    `<p style="width:90px"><a style="border:3px solid;background:red;padding:9px">` + strings.Repeat("words ", 60) + `</a></p>`,
	"controls":                           strings.Repeat(`<p><input value="text"> <button>press</button> <input type=checkbox checked> <select><option>one<option>two</select></p>`, 8),
	"a shaped border":                    strings.Repeat(`<div style="border-radius:20px;corner-shape:scoop;border:4px solid red;height:40px">x</div><div style="border-shape:circle(90px);border:4px solid red">x</div>`, 8),
	"a border image":                     partLines + `<div style="border:4px solid;border-image:linear-gradient(red,blue) 1 / 1 / 80px">x</div>` + partLines,
	"a first line":                       `<style>p::first-line{background:red}p::first-letter{font-size:70px}</style>` + partLines,
	"ruby and emphasis":                  strings.Repeat(`<p style="text-emphasis:'x'"><ruby>base<rt style="font-size:40px">over</rt></ruby></p>`, 8),
	"ruby and emphasis under":            strings.Repeat(`<p style="text-emphasis:'x';text-emphasis-position:under;ruby-position:under"><ruby>base<rt style="font-size:40px">over</rt></ruby></p>`, 8),
	"pictures":                           strings.Repeat(`<p><img width="40" height="70" alt="a picture"></p><svg width="30" height="20" style="overflow:visible"><rect y="70" width="9" height="90"/></svg>`, 6),
	"a frame":                            partLines + `<iframe srcdoc="<p>inner</p><div style='height:900px;background:red'></div>"></iframe>` + partLines,
}

func TestAPartPaintsAllThatShowsInIt(t *testing.T) {
	for name, html := range partPages {
		t.Run(name, func(t *testing.T) {
			// A page that is not shown whole paints a part from all of itself.
			var pages [2]*Page
			for i, whole := range []bool{false, true} {
				p, doc := resizePage(t, `<style>*{margin:0}</style>`+html, Options{Whole: whole, Scrollbars: ScrollbarsHidden})
				if n := doc.ElementByID("scrolled"); n.Valid() {
					p.ScrollTo(p.NodeOf(n), 0, 300)
				}
				pages[i] = p
			}
			scale, next := 1.0, 0.6
			for y := -90.0; y < pages[0].root.H+400; y += partEvery {
				scale, next = next, scale
				want, got := paintedIn(partOf(t, pages[0], y, scale)), paintedIn(partOf(t, pages[1], y, scale))
				if !slices.Equal(got, want) {
					at := 0
					for at < min(len(got), len(want)) && got[at] == want[at] {
						at++
					}
					t.Fatalf("the part at %v shows %d things, want %d, the first other at %d:\ngot  %+v\nwant %+v", y, len(got), len(want), at, got[at:min(at+1, len(got))], want[at:min(at+1, len(want))])
				}
			}
		})
	}
}

// A backdrop filter reads what lies around it, in the part or not.
func TestWhatABackdropFilterReadsIsPaintedInEveryPart(t *testing.T) {
	for filter, behind := range map[string]bool{"": false, `<div style="backdrop-filter:blur(30px);height:20px"></div>`: true} {
		p, _ := resizePage(t, `<div style="height:400px;background:red"></div>`+filter, Options{Whole: true})
		if got := slices.ContainsFunc(partOf(t, p, 450, 1).Items(), func(it Item) bool { return it.Rect.H == 400 }); got != behind {
			t.Errorf("with the filter %q the box above the part is painted %v, want %v", filter, got, behind)
		}
	}
}

// growingPage is a page as long as the piece in its middle is often in it.
type growingPage struct{ before, piece, after string }

func (g growingPage) of(t *testing.T, times int) *Page {
	t.Helper()
	p, _ := resizePage(t, `<style>*{margin:0;padding:0}</style>`+g.before+strings.Repeat(g.piece, times)+g.after, Options{Whole: true, Scrollbars: ScrollbarsHidden})
	return p
}

const (
	grownParagraph = `<p>some <b>words</b> of text</p>`
	grownLayers    = `<div style="opacity:.9"><div style="opacity:.8">text</div>` + grownParagraph + `</div><div style="position:relative;z-index:1">` + grownParagraph + `</div>`
	grownFloat     = `<div style="height:20px"><i style="float:left;height:90px">f</i></div>`
)

var growingPages = map[string]growingPage{
	"paragraphs":        {``, grownParagraph, ``},
	"one block of text": {`<pre>`, "a line of text\n", `</pre>`},
	"a table of tables": {`<table><tr><td><table>`, `<tr><td>` + grownParagraph, `</table></table>`},
	"layers":            {``, grownLayers, ``},
	"boxes that reach":  {``, grownFloat, ``},
}

// What it takes to paint a part does not follow from the length of the page:
// that is gone over once, for the first part.
func TestAPartIsPaintedFromWhatShowsInIt(t *testing.T) {
	for name, html := range growingPages {
		type cost struct{ walked, items int }
		paint := func(times int) cost {
			p := html.of(t, times)
			partOf(t, p, 300, 1)
			first := p.walked
			l := partOf(t, p, 600, 1)
			if first <= times {
				t.Errorf("%s: the first part of %d pieces was painted from %d", name, times, first)
			}
			return cost{p.walked, l.Len()}
		}
		short, long := paint(100), paint(3000)
		if long != short || short.items == 0 {
			t.Errorf("%s: a part of a long page takes %+v, of a short one %+v", name, long, short)
		}
	}
}

// A box that is painted in every part leaves out all beside it that is not.
func TestAPartWithAMovedBoxHoldsNothingElseThatDoesNotShow(t *testing.T) {
	var held []int
	for _, times := range []int{100, 1000} {
		lines := strings.Repeat(`<p style="background:red">text</p>`, times)
		p, _ := resizePage(t, lines+`<div style="transform:translateY(9px)">moved</div>`+lines, Options{Whole: true})
		held = append(held, partOf(t, p, 300, 1).Len())
	}
	if held[0] != held[1] || held[0] == 0 {
		t.Errorf("a part of a short page holds %d items, of a long one %d", held[0], held[1])
	}
}

// How far things paint is found anew where styles or the layout change it.
func TestAPartPaintsWhatStylesAndLayoutsMadeSinceShowInIt(t *testing.T) {
	const html = `<style>*{margin:0}p{height:30px}a:hover{box-shadow:0 200px red}@media(max-width:500px){b{position:relative;top:300px}}</style>` +
		`<a id="a" href="x">link</a><br><b>bold</b>` + `<p></p><p></p><p></p><p></p><p></p><p></p><p></p><p></p><p></p><p></p><p></p><p></p>`
	opts := Options{Whole: true, Scrollbars: ScrollbarsHidden}
	p, doc := resizePage(t, html, opts)
	shown := func(y float64) int { return len(paintedIn(partOf(t, p, y, 1))) }
	empty, layouts := shown(200), p.layouts
	p.Pointer(pointAt(p, doc.ElementByID("a")))
	if got := shown(200); got != empty+1 || p.layouts != layouts {
		t.Errorf("a part shows %d things once a shadow falls into it, want %d, after %d layouts", got, empty+1, p.layouts-layouts)
	}
	below := shown(300)
	p.Resize(400, 600, 1)
	if got := shown(300); got != below+1 {
		t.Errorf("a part shows %d things once a word is laid out in it, want %d", got, below+1)
	}
}
