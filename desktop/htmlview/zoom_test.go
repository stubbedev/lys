package htmlview

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/htmlview/htmlviewtest"
)

const wideDoc = htmlviewtest.Wide

func TestContentWiderThanTheViewIsZoomedOutToFitItNotClipped(t *testing.T) {
	d := prepare(t, wideDoc, nil, Viewport{Width: 200, DPR: 2})
	if got := d.Height(); got != 40 {
		t.Errorf("80 px of content 400 px wide shown 200 px wide is %v tall, want 40", got)
	}
	if got := pixel(t, d, 395, 10); got != red {
		t.Errorf("the red box's right end, at the view's right edge, reads %v", got)
	}
	if got := pixel(t, d, 395, 60); got != blue {
		t.Errorf("the link's right end reads %v, want blue", got)
	}
	if got := pixel(t, d, 10, 60); got != webPaper.rgba() {
		t.Errorf("left of the link reads %v, want the paper", got)
	}
}

func TestContentThatFitsOrIsClippedByItsOwnBoxIsNotZoomed(t *testing.T) {
	for name, html := range map[string]string{
		"fits":    `<body style="margin:0"><div style="width:150px;height:40px;background:#f00"></div>`,
		"clipped": `<body style="margin:0"><div style="width:150px;height:40px;overflow:hidden;background:#f00"><div style="width:900px;height:10px"></div></div>`,
		"scrolls": `<body style="margin:0"><div style="width:150px;height:40px;overflow-x:auto;background:#f00"><div style="width:900px;height:10px"></div></div>`,
	} {
		t.Run(name, func(t *testing.T) {
			d := prepare(t, html, nil, Viewport{Width: 200, DPR: 1})
			if got := d.Height(); got != 40 {
				t.Errorf("the document is %v tall, want 40", got)
			}
			if got := pixel(t, d, 149, 10); got != red {
				t.Errorf("the box's last column reads %v, want red", got)
			}
			if got := pixel(t, d, 151, 10); got == red {
				t.Error("the box reaches past its 150 px")
			}
		})
	}
}

func TestAZoomedDocumentFitsAgainWhenTheViewWidens(t *testing.T) {
	d := prepare(t, wideDoc, nil, Viewport{Width: 200, DPR: 1})
	if err := d.Fit(Viewport{Width: 500, DPR: 1}); err != nil {
		t.Fatal(err)
	}
	if got := d.Height(); got != 80 {
		t.Errorf("widened past its content the document is %v tall, want 80", got)
	}
	if got := pixel(t, d, 450, 10); got == red {
		t.Error("widened past its content the red box still fills the view")
	}
}

// longLine is a line of code no narrow view holds.
var longLine = strings.Repeat("$table->boolean('switch_open_portal_thumbnail_custom_fields_enabled')->default(false); ", 8)

func TestCodeAndLongWordsInAMessageWrapInsteadOfZoomingItOut(t *testing.T) {
	for name, html := range map[string]string{
		"a code block":               `<body style="margin:0"><table><tr><td><pre>` + longLine + `</pre></td></tr></table>`,
		"a code block of its own":    `<body style="margin:0"><pre style="white-space:pre">` + longLine + `</pre></body>`,
		"a long word in a cell":      `<body style="margin:0"><table><tr><td>` + strings.Repeat("x", 600) + `</td></tr></table>`,
		"inline code in a cell":      `<body style="margin:0"><table><tr><td><code>` + strings.Repeat("y", 600) + `</code></td></tr></table>`,
		"a long link in a paragraph": `<body style="margin:0"><p>` + strings.Repeat("https://example.com/segment/", 30) + `</p>`,
		"a long link in a div":       `<body style="margin:0"><div>` + strings.Repeat("https://example.com/segment/", 30) + `</div>`,
		"a long link and a break":    `<body style="margin:0"><p>` + strings.Repeat("https://example.com/segment/", 30) + `<br>after</p>`,
		"a long word and a new line": `<body style="margin:0"><pre>` + strings.Repeat("x", 600) + "\nafter</pre>",
		"a long link":                `<body style="margin:0"><p><a href="https://example.com/x">` + strings.Repeat("https://example.com/segment/", 30) + `</a></p>`,
	} {
		t.Run(name, func(t *testing.T) {
			d := prepare(t, html, nil, Viewport{Width: 300, DPR: 1})
			if d.laid != d.at {
				t.Errorf("laid out at %+v, zoomed out from %+v, want it wrapped at the view's width", d.laid, d.at)
			}
		})
	}
}

func TestAFixedWidthLayoutStillZoomsOutRatherThanClip(t *testing.T) {
	d := prepare(t, `<body style="margin:0"><table width="900" style="height:40px"><tr><td>x</td></tr></table>`, nil, Viewport{Width: 300, DPR: 1})
	if d.laid.Width < 900 {
		t.Errorf("a 900 px table in a 300 px view is laid out %v wide, want it zoomed out whole", d.laid.Width)
	}
}

// A column keeps the words of a language whole beside one that takes all
// the width, whatever long word stands in another, and the message stays as
// wide as the view.
func TestAShortWordStaysWholeInANarrowColumn(t *testing.T) {
	const word = `<span id="w">`
	long := strings.Repeat("https://example.com/segment/", 30)
	text := strings.Repeat("some words of a sentence ", 20)
	for name, c := range map[string]struct {
		word, html string
	}{
		"beside a cell that takes all": {"Amount", `<table width="100%"><tr><td>` + word + `</span></td><td width="100%">` + text + `</td></tr></table>`},
		"in a heading cell":            {"Reservation", `<table width="100%"><tr><th>` + word + `</span></th><td width="100%">` + text + `</td></tr></table>`},
		"beside a long link":           {"Address:", `<table width="100%"><tr><td>` + word + `</span></td><td width="100%">` + long + `</td></tr></table>`},
		"over a long link":             {"Amount", `<table width="100%"><tr><td>` + word + `</span></td><td width="100%">` + text + `</td></tr><tr><td>` + long + `</td><td>x</td></tr></table>`},
		"a line number":                {"1204", `<table><tr><td><code>` + word + `</span></code></td><td><pre>` + longLine + `</pre></td></tr></table>`},
	} {
		t.Run(name, func(t *testing.T) {
			d := prepare(t, strings.Replace(c.html, word, word+c.word, 1), nil, Viewport{Width: 400, DPR: 1})
			alone := boxOf(t, prepare(t, `<p>`+word+c.word+`</span>`, nil, d.at), "w")
			if got := boxOf(t, d, "w"); got.H > 1.5*alone.H {
				t.Errorf("%q is %v tall, want one line, %v", c.word, got.H, alone.H)
			}
			if d.laid != d.at {
				t.Errorf("laid out at %+v, zoomed out from %+v", d.laid, d.at)
			}
		})
	}
}

func TestALongWordTakesNoMoreThanItsClaimFromTheColumnsBesideIt(t *testing.T) {
	d := prepare(t, `<table width="100%" cellspacing="0" cellpadding="0"><tr><td id="long">`+strings.Repeat("x", 600)+
		`</td><td width="100%">text</td></tr></table>`, nil, Viewport{Width: 700, DPR: 1})
	if got := boxOf(t, d, "long").W; got != wordClaim {
		t.Errorf("the column of a long word is %v wide, want %v", got, wordClaim)
	}
}
