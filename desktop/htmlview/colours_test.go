package htmlview

import (
	"fmt"
	"image/color"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/third_party/onerender"
)

// readable is the least contrast WCAG 2.x asks of body text.
const readable = 4.5

// blackTheme is a dark look whose colours are the ends of the scale.
var blackTheme = Look{Paper: RGB{}, Ink: RGB{R: 0xff, G: 0xff, B: 0xff}, Link: RGB{R: 0x70, G: 0xa0, B: 0xff}, Dark: true, TextPx: 14}

func inkOf(t *testing.T, d *Document, id string) RGB {
	t.Helper()
	return over(d.page.Tree().Style(elementByID(t, d, id)).Color, d.colours.paper)
}

func TestADocumentWithoutBackgroundsOfItsOwnLiesOnTheThemesPaperAndReadsThere(t *testing.T) {
	const x = `<p id="x">x</p>`
	for name, html := range map[string]string{
		"style sheet":                 `<style>p{color:#333}</style>` + x,
		"style attribute":             `<p id="x" style="color:#333">x</p>`,
		"important":                   `<style>p{color:#333!important}</style>` + x,
		"font colour":                 `<font color="#1f497d" id="x">x</font>`,
		"body text colour":            `<body text="#000000">` + x,
		"window text":                 `<body style="color:windowtext">` + x,
		"white body":                  `<body bgcolor="#ffffff" style="color:#222">` + x,
		"nearly white wrapper":        `<div style="background:#fdfdfd;color:#222">` + x + `</div>`,
		"transparent":                 `<div style="background-color:transparent;color:#222">` + x + `</div>`,
		"the same colour, set within": `<div style="color:#222"><div style="color:#222" id="x">x</div></div>`,
		"a light one within a dark":   `<div style="color:#222"><b style="color:#0000ee" id="x">x</b></div>`,
		"a marker behind a word":      `<p>x <span style="background:#ff0">x</span></p>` + x,
		"a colour of a hidden part":   `<div style="display:none;background:#00f">x</div>` + x,
	} {
		for theme, look := range map[string]Look{"dark": darkTheme, "light": lightTheme, "black": blackTheme} {
			t.Run(name+"/"+theme, func(t *testing.T) {
				d := prepareIn(t, look, html)
				if d.colours.paper != look.Paper {
					t.Errorf("the paper is %v, want the theme's %v", d.colours.paper, look.Paper)
				}
				if got := pixel(t, d, 199, 190); got != look.Paper.rgba() {
					t.Errorf("beside the text the document is %v, want the theme's paper %v", got, look.Paper)
				}
				if ink := inkOf(t, d, "x"); contrast(ink, look.Paper) < readable {
					t.Errorf("the text is %v on %v, a contrast of %.1f, want at least %v", ink, look.Paper, contrast(ink, look.Paper), readable)
				}
			})
		}
	}
}

func TestAColourMovedToReadKeepsItsHueAndOneThatReadsStaysAsWritten(t *testing.T) {
	for _, c := range []struct {
		look    Look
		written string
		kept    bool
	}{
		{darkTheme, "#800000", false},
		{darkTheme, "#1f497d", false},
		{darkTheme, "#ff9900", true},
		{lightTheme, "#800000", true},
		{lightTheme, "#1f497d", true},
	} {
		d := prepareIn(t, c.look, `<p id="was" style="background:#ffc;color:`+c.written+`">x</p><p id="x" style="color:`+c.written+`">x</p>`)
		free := prepareIn(t, c.look, `<p id="x" style="color:`+c.written+`">x</p>`)
		was, got := inkOf(t, d, "was"), inkOf(t, free, "x")
		if (got == was) != c.kept {
			t.Errorf("%s on %v is shown in %v, kept as written %v, want %v", c.written, c.look.Paper, got, got == was, c.kept)
		}
		strongest := func(v RGB) int {
			switch max(v.R, v.G, v.B) {
			case v.R:
				return 0
			case v.G:
				return 1
			}
			return 2
		}
		if strongest(got) != strongest(was) {
			t.Errorf("%s on %v is shown in %v, of another hue", c.written, c.look.Paper, got)
		}
	}
}

func TestAStrongColourMovesNoFurtherThanItReads(t *testing.T) {
	for _, written := range []string{"#800000", "#0000ee", "#006400"} {
		d := prepareIn(t, darkTheme, `<p id="x" style="color:`+written+`">x</p><p id="grey" style="color:#222">x</p>`)
		if got := contrast(inkOf(t, d, "x"), darkTheme.Paper); got < readable || got > readContrast+0.5 {
			t.Errorf("%s has a contrast of %.1f, want %v and little more", written, got, readContrast)
		}
		if got, ink := contrast(inkOf(t, d, "grey"), darkTheme.Paper), contrast(darkTheme.Ink, darkTheme.Paper); got < ink*keptContrast {
			t.Errorf("near-black text has a contrast of %.1f, want the ink's %.1f", got, ink)
		}
	}
}

func TestTextHiddenInTheColourOfItsPaperStaysHidden(t *testing.T) {
	for name, look := range map[string]Look{"dark": darkTheme, "light": lightTheme, "black": blackTheme} {
		d := prepareIn(t, look, `<p id="hidden" style="color:#ffffff">x</p><p id="x" style="color:#000">x</p>`)
		if got := contrast(inkOf(t, d, "hidden"), look.Paper); got >= hiddenContrast {
			t.Errorf("%s: white text on a white page shows on the theme's paper with a contrast of %.1f", name, got)
		}
		if got := contrast(inkOf(t, d, "x"), look.Paper); got < readable {
			t.Errorf("%s: the black text beside it has a contrast of %.1f, want at least %v", name, got, readable)
		}
	}
}

func TestTextOnABackgroundOfItsOwnReadsOnIt(t *testing.T) {
	yellow := RGB{R: 0xff, G: 0xff}
	for name, c := range map[string]struct {
		html string
		want RGB
	}{
		"the theme's ink":             {`<p>x <span id="x" style="background:#ff0">x</span></p>`, webInk},
		"a colour from around it":     {`<p style="color:#333">x <span id="x" style="background:#ff0">x</span></p>`, RGB{R: 0x33, G: 0x33, B: 0x33}},
		"a colour of its own":         {`<p>x <span id="x" style="background:#ff0;color:#800000">x</span></p>`, RGB{R: 0x80}},
		"the theme's link":            {`<p><a id="x" href="#y" style="background:#ff0">x</a></p>`, webLink},
		"a colour that does not read": {`<p><span id="x" style="background:#ff0;color:#ffa">x</span></p>`, RGB{R: 0xff, G: 0xff, B: 0xaa}},
	} {
		d := prepareIn(t, darkTheme, c.html)
		if got := inkOf(t, d, "x"); got != c.want {
			t.Errorf("%s is %v on %v, want %v", name, got, yellow, c.want)
		}
	}
}

func TestOnlyWhatOpensSomethingLooksLikeALink(t *testing.T) {
	d := prepareIn(t, darkTheme, `<a id="link" href="https://x.example/">x</a> <a id="name" name="top">x</a> <a id="dead">x</a>`)
	for id, want := range map[string]RGB{"link": darkTheme.Link, "name": darkTheme.Ink, "dead": darkTheme.Ink} {
		if got := inkOf(t, d, id); got != want {
			t.Errorf("#%s is %v, want %v", id, got, want)
		}
	}
}

func TestADocumentWithPanelsIsDrawnOnWhiteAsWritten(t *testing.T) {
	for name, panel := range map[string]string{
		"a coloured cell":     `<table style="background-color:#eee"><tr><td>x</td></tr></table>`,
		"a coloured body":     `<style>body{background:#f0f0f0}</style>`,
		"a gradient":          `<div style="background-image:linear-gradient(#fff,#ccc)">x</div>`,
		"a dark banner":       `<div style="background:#123;color:#fff">x</div>`,
		"white within colour": `<div style="background:#dde"><div style="background:#fff">x</div></div>`,
	} {
		t.Run(name, func(t *testing.T) {
			d := prepareIn(t, darkTheme, panel+`<p id="plain">x</p><p id="grey" style="color:#777">x</p><a id="link" href="#x">x</a>`)
			if d.colours.paper != webPaper {
				t.Fatalf("the paper is %v, want white", d.colours.paper)
			}
			for id, want := range map[string]RGB{"plain": webInk, "grey": {R: 0x77, G: 0x77, B: 0x77}, "link": webLink} {
				if got := inkOf(t, d, id); got != want {
					t.Errorf("#%s is %v, want %v", id, got, want)
				}
			}
		})
	}
}

func TestADocumentWrittenForTheDarkIsReadableWhicheverWayItSaysSo(t *testing.T) {
	const (
		meta     = `<meta name="color-scheme" content="light dark">`
		property = `<style>:root{color-scheme:light dark}</style>`
		media    = `<style>@media (prefers-color-scheme: dark){.d{color:#fff;background:#222}}</style>`
		card     = `<div class="d" style="background-color:#fff"><p id="x" style="color:#222">x</p></div>`
		panel    = `<div style="background:#eef" class="p"><p id="on">x</p></div>`
		only     = `<style>:root{color-scheme:dark}</style>`
	)
	for name, html := range map[string]string{
		"meta":             meta + card,
		"property":         property + card,
		"media":            media + card,
		"meta and panel":   meta + card + panel,
		"media and panel":  media + card + panel,
		"dark alone":       only + `<p id="x" style="color:#eee">x</p>`,
		"meta, no colours": meta + `<p id="x">x</p>`,
	} {
		for theme, look := range map[string]Look{"dark": darkTheme, "light": lightTheme} {
			t.Run(name+"/"+theme, func(t *testing.T) {
				d := prepareIn(t, look, html)
				if look.Dark && d.colours.paper != look.Paper {
					t.Errorf("in the dark the paper is %v, want the theme's", d.colours.paper)
				}
				if got := pixel(t, d, 199, 199); got != d.colours.paper.rgba() {
					t.Errorf("below the text the document is %v, not its paper %v", got, d.colours.paper)
				}
				shownElements(d.page, d.colours.paper, func(id onerender.NodeID, st *onerender.Style, on ground) {
					if v, _ := d.page.Tree().Attr(id, "id"); v == "" {
						return
					}
					if got := contrast(over(st.Color, on.colour), on.colour); got < readable {
						t.Errorf("text %v on %v has a contrast of %.1f, want at least %v", st.Color, on.colour, got, readable)
					}
				})
			})
		}
	}
}

func TestADarkAwareDocumentTakesItsOwnDarkStyles(t *testing.T) {
	const html = `<style>div{color:#111;border-top:4px solid}@media (prefers-color-scheme: dark){div{color:#0f0}}</style><body style="margin:0"><div style="height:10px"></div>`
	if got := pixel(t, prepareIn(t, darkTheme, html), 50, 1); got != (color.RGBA{G: 0xff, A: 0xff}) {
		t.Errorf("in the dark theme the rule is %v, want its dark style's green", got)
	}
	if got := pixel(t, prepareIn(t, lightTheme, html), 50, 1); got != (color.RGBA{R: 0x11, G: 0x11, B: 0x11, A: 0xff}) {
		t.Errorf("in the light theme the rule is %v, want its own #111", got)
	}
}

func TestAColourDoesNotChangeTheSizeOfTextThatSetsNone(t *testing.T) {
	size := func(html string) (string, string) {
		d := prepareIn(t, darkTheme, html)
		id := elementByID(t, d, "x")
		size, _ := d.page.ResolvedValue(id, "", "font-size")
		leading, _ := d.page.ResolvedValue(id, "", "line-height")
		return size, leading
	}
	const x = `<p id="x">` + "some text that sets no size of its own" + `</p>`
	wantSize, wantLeading := size(x)
	if want := fmt.Sprintf("%vpx", darkTheme.TextPx); wantSize != want {
		t.Fatalf("plain text is %s, want the desktop's %s", wantSize, want)
	}
	for name, html := range map[string]string{
		"a stray colour": x + `<p style="color:#333">x</p>`,
		"a panel":        x + `<div style="background:#eef">x</div>`,
		"a small footer": x + `<p style="font-size:10px">x</p>`,
	} {
		if got, leading := size(html); got != wantSize || leading != wantLeading {
			t.Errorf("%s: the text is %s at %s, want %s at %s", name, got, leading, wantSize, wantLeading)
		}
	}
	sized := `<div style="background:#eef;font-size:13px">` + strings.Repeat("text of a size of its own ", 10) + `</div>` + x
	if got, _ := size(sized); got != "16px" {
		t.Errorf("a page that sets its sizes has text without one at %s, want a browser's 16px", got)
	}
}

func TestALinkReadsUnderThePointerAndTakesItsColourBackAfter(t *testing.T) {
	for _, c := range []struct {
		name, rest string
		recolours  bool
	}{
		{"a link in the theme's colour", "", true},
		{"a link in a colour that reads", "color:#ff9900", true},
		{"a link whose colour was moved to read", "color:#1f497d", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := prepareIn(t, darkTheme, `<style>a{`+c.rest+`}a:hover{color:#004}</style><body style="margin:0"><a id="x" href="#y">a link to hover</a>`)
			drawnTile(t, d)
			rest := inkOf(t, d, "x")
			x, y := linkCentre(t, d)
			for range 2 {
				_, shown, err := d.Hover(x, y)
				if err != nil || shown != c.recolours {
					t.Fatalf("hovering the link shows %v, %v, want %v", shown, err, c.recolours)
				}
				got := inkOf(t, d, "x")
				if (got != rest) != c.recolours || contrast(got, darkTheme.Paper) < readable {
					t.Errorf("under the pointer the link is %v on %v, from %v", got, darkTheme.Paper, rest)
				}
				if _, again, err := d.Hover(x+1, y); err != nil || again {
					t.Errorf("moving within the link changed what shows: %v, %v", again, err)
				}
				if _, err := d.Leave(); err != nil {
					t.Fatal(err)
				}
				if got := inkOf(t, d, "x"); got != rest {
					t.Errorf("after the pointer left the link is %v, want %v again", got, rest)
				}
			}
		})
	}
}

func TestADocumentIsShownAsWrittenAndBackAgain(t *testing.T) {
	const html = `<div style="color:#8a6d3b">stray <span id="x" style="color:#c0c0c0">pale</span></div><p style="color:#1f497d">text</p>`
	asWritten := func(look Look) Look { look.AsWritten = true; return look }
	for name, look := range map[string]Look{"dark": darkTheme, "light": lightTheme, "black": blackTheme} {
		t.Run(name, func(t *testing.T) {
			d := prepareIn(t, look, html)
			for _, on := range []bool{true, false, true} {
				want := prepareIn(t, look, html)
				if on {
					want = prepareIn(t, asWritten(look), html)
				}
				d.ReadAs(Reading{AsWritten: on})
				settle(t, d, 0, 1)
				if d.Reading().AsWritten != on || !slices.Equal(whole(t, d).Pix, whole(t, want).Pix) {
					t.Errorf("as written %v the document is not drawn as one opened so", on)
				}
			}
			if got := inkOf(t, d, "x"); d.colours.paper != webPaper || got != (RGB{R: 0xc0, G: 0xc0, B: 0xc0}) {
				t.Errorf("as written the text is %v on %v", got, d.colours.paper)
			}
		})
	}
}

// What is asked for while a layout is under way shows in the end, whichever
// of the two changed.
func TestTheColoursAndTheWidthAskedForLastShow(t *testing.T) {
	d := prepare(t, `<p style="color:#1f497d">text</p>`, nil, reading)
	narrow := Viewport{Width: 400, DPR: 1}
	d.ReadAs(Reading{AsWritten: true})
	if err := d.Fit(narrow); err != nil {
		t.Fatal(err)
	}
	settle(t, d, 0, 1)
	if d.colours.paper != webPaper || d.at != narrow {
		t.Errorf("the document is on %v at %+v", d.colours.paper, d.at)
	}
	if err := d.Fit(reading); err != nil {
		t.Fatal(err)
	}
	d.ReadAs(Reading{})
	settle(t, d, 0, 1)
	if d.colours.paper != darkTheme.Paper || d.at != reading {
		t.Errorf("the document is on %v at %+v", d.colours.paper, d.at)
	}
	d.ReadAs(Reading{})
	if d.reflow != nil {
		t.Error("asking for what is shown lays the document out")
	}
}
