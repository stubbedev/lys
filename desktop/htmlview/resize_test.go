package htmlview

import (
	"runtime"
	"slices"
	"strings"
	"testing"
)

// The widths a pane is dragged through, all narrower than the content of
// wideMessages.
var narrower = []float64{690, 640, 601, 590, 520, 480, 477, 530, 600, 680}

const tableOf900 = `<table width="900"><tr><td>text</td></tr></table>`

var widePhotos = map[string][]byte{"cid:0": sizedPNG(1200, 600), "cid:1": sizedPNG(300, 100)}

// wideMessages are messages wider than any of the narrower widths, by how
// many times opening one lays it out.
var wideMessages = map[string]struct {
	html   string
	layout int
}{
	"a wide table":                               {paragraph + tableOf900, 2},
	"a wide picture above a wide table":          {paragraph + `<img src="cid:0">` + tableOf900, 2},
	"a wide picture in a table and a wide table": {`<table width="600"><tr><td><img src="cid:0" width="1000"></td></tr></table>` + tableOf900, 2},
	"pictures wide and narrow":                   {paragraph + `<img src="cid:0"><img src="cid:1">` + tableOf900 + `<img src="cid:0" width="950">`, 2},
	"a wide table with rules for phones":         {`<style>@media (max-width:400px){table{width:100%}}@media print{p{display:none}}</style>` + paragraph + tableOf900, 2},
	"a table written right to left":              {`<body dir="rtl">` + paragraph + tableOf900, 2},
}

func TestAMessageWiderThanTheViewIsLaidOutOnceAtMostAtEachWidth(t *testing.T) {
	for name, m := range wideMessages {
		t.Run(name, func(t *testing.T) {
			d := prepare(t, m.html, widePhotos, reading)
			if d.passes != m.layout {
				t.Errorf("opening the message laid it out %d times, want %d", d.passes, m.layout)
			}
			for _, width := range narrower {
				before := d.passes
				if err := d.Fit(Viewport{Width: width, DPR: 1, LeastZoom: ReadableZoom}); err != nil {
					t.Fatal(err)
				}
				if n := d.passes - before; n > 1 {
					t.Errorf("at %v px the message was laid out %d times, want once at most", width, n)
				}
			}
		})
	}
}

// A message fitted to one width after another shows what one opened at the
// last does: its theme, its pictures' sizes and its zoom.
func TestAMessageFittedToAWidthShowsWhatOneOpenedThereDoes(t *testing.T) {
	messages := map[string]string{
		"text":                     strings.Repeat(paragraph, 3),
		"rules for a narrow view":  `<style>@media (max-width:600px){p{color:#f00;font-size:20px}}</style>` + paragraph,
		"colours of its own":       `<style>p{color:#333}b{color:#800000}</style><b>text</b>` + paragraph,
		"panels":                   `<div style="background:#eef;color:#123">text</div>` + paragraph,
		"a colour for a wide view": `<style>@media (min-width:650px){p{color:#1f497d}}</style>` + paragraph,
		"panels for a narrow view": `<style>@media (max-width:600px){div{background:#eef}}</style><div>text</div>` + paragraph,
		"lengths of the view":      `<div style="width:50vw;background:#0f0">text</div>` + paragraph,
		"a picture nearly as wide": paragraph + `<img src="cid:0" width="600">`,
	}
	for name, m := range wideMessages {
		messages[name] = m.html
	}
	for name, html := range messages {
		t.Run(name, func(t *testing.T) {
			d := prepare(t, html, widePhotos, reading)
			for _, at := range slices.Concat(viewsOf(1, narrower), viewsOf(1.5, narrower[:2]), viewsOf(1, []float64{1300, 640})) {
				if err := d.Fit(at); err != nil {
					t.Fatal(err)
				}
				opened := prepare(t, html, widePhotos, at)
				if d.laid != opened.laid || d.Width() != opened.Width() || d.Height() != opened.Height() {
					t.Fatalf("fitted to %+v the message is laid out at %+v, %v by %v, want %+v, %v by %v",
						at, d.laid, d.Width(), d.Height(), opened.laid, opened.Width(), opened.Height())
				}
				if got, want := whole(t, d), whole(t, opened); !slices.Equal(got.Pix, want.Pix) {
					t.Errorf("fitted to %+v the message is not drawn as one opened there", at)
				}
			}
		})
	}
}

// Between the width a layout needs and the least zoom of it only the zoom
// changes.
func TestAWideLayoutIsNotLaidOutAgainWhileItsZoomIsReadable(t *testing.T) {
	d := prepare(t, wideTable("900"), nil, reading)
	for _, c := range []struct {
		width, laid float64
		passes      int
	}{{690, 900, 0}, {640, 900, 0}, {900, 900, 0}, {1000, 1000, 1}, {650, 900, 1}, {800, 900, 0}} {
		before := d.passes
		if err := d.Fit(Viewport{Width: c.width, DPR: 1, LeastZoom: ReadableZoom}); err != nil {
			t.Fatal(err)
		}
		if d.laid.Width != c.laid || d.passes-before != c.passes || d.zoom() != c.width/c.laid {
			t.Errorf("at %v px the table is laid out %v wide in %d layouts and shown at %v of its size, want %v wide in %d", c.width, d.laid.Width, d.passes-before, d.zoom(), c.laid, c.passes)
		}
	}
}

func TestAResizeColoursTheDocumentAgainOnlyWhereOtherRulesHold(t *testing.T) {
	d := prepare(t, `<style>p{color:#333}@media (max-width:500px){p{color:#1f497d}}</style>`+paragraph, nil, reading)
	for _, c := range []struct {
		width float64
		again bool
	}{{600, false}, {520, false}, {480, true}, {400, false}, {700, true}} {
		page, colours := d.page, d.colours
		if err := d.Fit(Viewport{Width: c.width, DPR: 1}); err != nil {
			t.Fatal(err)
		}
		if again := d.colours != colours; again != c.again || again != (d.page != page) {
			t.Errorf("at %v px the document was coloured again %v, on another page %v, want %v", c.width, again, d.page != page, c.again)
		}
	}
}

func TestAResizeUnderThePointerTakesBackTheColoursItGave(t *testing.T) {
	const html = `<style>a:hover{color:#004}</style><body style="margin:0"><a id="x" href="#y">a link to hover</a>`
	d := prepare(t, html, nil, reading)
	drawnTile(t, d)
	x, y := linkCentre(t, d)
	for _, at := range viewsOf(1, []float64{600, 500}) {
		if shown, err := d.Hover(x, y); err != nil || !shown {
			t.Fatalf("hovering the link shows %v, %v", shown, err)
		}
		if err := d.Fit(at); err != nil {
			t.Fatal(err)
		}
		if got, want := whole(t, d), whole(t, prepare(t, html, nil, at)); !slices.Equal(got.Pix, want.Pix) {
			t.Errorf("fitted to %v px under the pointer the document is not drawn as one opened there", at.Width)
		}
	}
}

// What a document of much text holds is its layout, whatever widths it was
// laid out at before.
func TestAResizedDocumentHoldsNoMoreThanOneOpenedAtItsWidth(t *testing.T) {
	html := strings.Repeat("<p>"+strings.Repeat(paragraph, 4)+"</p>", 100)
	last := Viewport{Width: 560, DPR: 1}
	opened := held(func() *Document { return prepare(t, html, nil, last) })
	resized := held(func() *Document {
		d := prepare(t, html, nil, reading)
		for _, w := range []float64{600, 500, 640, last.Width} {
			if err := d.Fit(Viewport{Width: w, DPR: 1}); err != nil {
				t.Fatal(err)
			}
		}
		return d
	})
	if resized > opened*5/4 {
		t.Errorf("resized the document holds %d bytes, one opened at its width %d", resized, opened)
	}
}

// heldPerByte is how much a document of text may hold for each byte of it: its
// layout, not what that was made with, which is as much again twice.
const heldPerByte = 200

func TestADocumentOfOneLongTextDoesNotKeepWhatItWasLaidOutWith(t *testing.T) {
	html := "<pre>" + strings.Repeat("a line of a log that is as long as many another line\n", 10000) + "</pre>"
	if got := held(func() *Document { return prepare(t, html, nil, reading) }) / uint64(len(html)); got > heldPerByte {
		t.Errorf("the document holds %d bytes for each of its text, want %d at most", got, heldPerByte)
	}
}

// held is how much of the heap the document open gives holds.
func held(open func() *Document) uint64 {
	before := heapInUse()
	d := open()
	held := heapInUse() - before
	runtime.KeepAlive(d)
	return held
}

func heapInUse() uint64 {
	runtime.GC()
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.HeapAlloc
}

func viewsOf(dpr float64, widths []float64) []Viewport {
	views := make([]Viewport, len(widths))
	for i, w := range widths {
		views[i] = Viewport{Width: w, DPR: dpr, LeastZoom: ReadableZoom}
	}
	return views
}

// Text is wrapped at every width: only content that needs its width keeps it.
func TestAMessageOfTextIsWrappedAtEveryWidth(t *testing.T) {
	d := prepare(t, paragraph, nil, reading)
	for _, at := range viewsOf(1, narrower) {
		before := d.passes
		if err := d.Fit(at); err != nil {
			t.Fatal(err)
		}
		if d.laid != at || d.passes != before+1 {
			t.Errorf("at %+v the text is laid out at %+v, %d times", at, d.laid, d.passes-before)
		}
	}
}
