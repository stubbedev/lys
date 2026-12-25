package htmlview

import (
	"context"
	"errors"
	"image"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/third_party/onerender"
)

// refit has d shown at another viewport and waits for its layout to land, as
// a host's loop does.
func refit(tb testing.TB, d *Document, at Viewport) {
	tb.Helper()
	if err := d.Fit(at); err != nil {
		tb.Fatal(err)
	}
	for d.reflow != nil {
		<-d.news.ready
		if _, err := d.Land(); err != nil {
			tb.Fatal(err)
		}
	}
}

// The widths a pane is dragged through, all narrower than the content of
// wideMessages.
var narrower = []float64{690, 640, 601, 590, 520, 480, 477, 530, 600, 680}

const tableOf900 = `<table width="900"><tr><td>text</td></tr></table>`

func widePhotos(t *testing.T) map[string][]byte {
	return map[string][]byte{"cid:0": bluePNG(t, 1200, 600), "cid:1": bluePNG(t, 300, 100)}
}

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
			d := prepare(t, m.html, widePhotos(t), reading)
			if d.passes != m.layout {
				t.Errorf("opening the message laid it out %d times, want %d", d.passes, m.layout)
			}
			for _, width := range narrower {
				before := d.passes
				refit(t, d, Viewport{Width: width, DPR: 1, LeastZoom: ReadableZoom})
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
		"a wide table and panels for a narrow view": `<style>@media (max-width:500px){p{background:#eef}}</style>` + paragraph + `<table width="650"><tr><td>text</td></tr></table>`,
		"lengths of the view":                       `<div style="width:50vw;background:#0f0">text</div>` + paragraph,
		"a picture nearly as wide":                  paragraph + `<img src="cid:0" width="600">`,
	}
	for name, m := range wideMessages {
		messages[name] = m.html
	}
	photos := widePhotos(t)
	for name, html := range messages {
		t.Run(name, func(t *testing.T) {
			d := prepare(t, html, photos, reading)
			for _, at := range slices.Concat(viewsOf(1, []float64{640, 480, 640}), viewsOf(1.5, []float64{480}), viewsOf(1, []float64{1300, 640})) {
				refit(t, d, at)
				opened := prepare(t, html, photos, at)
				if d.laid != opened.laid || d.Width() != opened.Width() || d.Height() != opened.Height() {
					t.Fatalf("fitted to %+v the message is laid out at %+v, %v by %v, want %+v, %v by %v",
						at, d.laid, d.Width(), d.Height(), opened.laid, opened.Width(), opened.Height())
				}
				settle(t, d, 0, 1)
				settle(t, opened, 0, 1)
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
		refit(t, d, Viewport{Width: c.width, DPR: 1, LeastZoom: ReadableZoom})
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
		colours := d.colours
		refit(t, d, Viewport{Width: c.width, DPR: 1})
		if again := d.colours != colours; again != c.again {
			t.Errorf("at %v px the document was coloured again %v, want %v", c.width, again, c.again)
		}
	}
}

// The pointer restyles the document shown while the next layout is made, and
// that one once it landed, which starts without.
func TestThePointerColoursADocumentBeforeAndAfterALayoutLands(t *testing.T) {
	const page = `<body style="margin:0"><a id="x" href="#y">a link to hover</a>`
	const html = `<style>a:hover{color:#004}</style>` + page
	const over = `<style>a{color:#004}</style>` + page
	d := prepare(t, html, nil, reading)
	drawnTile(t, d)
	x, y := linkCentre(t, d)
	hover := func(at Viewport) {
		t.Helper()
		if _, shown, err := d.Hover(x, y); err != nil || !shown {
			t.Fatalf("at %v px hovering the link shows %v, %v", at.Width, shown, err)
		}
		if got, want := whole(t, d), whole(t, prepare(t, over, nil, at)); !slices.Equal(got.Pix, want.Pix) {
			t.Errorf("at %v px the hovered link is not drawn as one in its colour", at.Width)
		}
	}
	before := reading
	for _, at := range viewsOf(1, []float64{600, 500}) {
		if err := d.Fit(at); err != nil {
			t.Fatal(err)
		}
		hover(before)
		refit(t, d, at)
		if got, want := whole(t, d), whole(t, prepare(t, html, nil, at)); !slices.Equal(got.Pix, want.Pix) {
			t.Errorf("landed at %v px under the pointer the document is not drawn as one opened there", at.Width)
		}
		hover(at)
		if _, err := d.Leave(); err != nil {
			t.Fatal(err)
		}
		before = at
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
			refit(t, d, Viewport{Width: w, DPR: 1})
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
	for name, open := range map[string]func() *Document{
		"opened": func() *Document { return prepare(t, html, nil, reading) },
		"resized": func() *Document {
			d := prepare(t, html, nil, reading)
			refit(t, d, Viewport{Width: 650, DPR: 1})
			return d
		},
	} {
		if got := held(open) / uint64(len(html)); got > heldPerByte {
			t.Errorf("%s the document holds %d bytes for each of its text, want %d at most", name, got, heldPerByte)
		}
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
		refit(t, d, at)
		if d.laid != at || d.passes != before+1 {
			t.Errorf("at %+v the text is laid out at %+v, %d times", at, d.laid, d.passes-before)
		}
	}
}

// A layout for another width is made beside the one shown, which stays until
// Land puts the other in its place.
func TestADocumentStaysAsItIsUntilItsLayoutForAnotherWidthLands(t *testing.T) {
	d := prepare(t, strings.Repeat(paragraph, 40), nil, reading)
	tile, err := d.Tile(0)
	if err != nil {
		t.Fatal(err)
	}
	height := d.Height()
	narrow := Viewport{Width: 300, DPR: 1, LeastZoom: ReadableZoom}
	if err := d.Fit(narrow); err != nil {
		t.Fatal(err)
	}
	<-d.reflow.done
	if again, err := d.Tile(0); err != nil || again != tile || d.Height() != height || d.Viewport() != reading {
		t.Errorf("before it lands the document is %v tall at %+v (%v), want it as it was", d.Height(), d.Viewport(), err)
	}
	landing, err := d.Land()
	if err != nil {
		t.Fatal(err)
	}
	if !landing.Relaid || d.Viewport() != narrow || d.Height() <= height {
		t.Errorf("landed (%+v) the document is %v tall at %+v, want it taller than %v at %+v", landing, d.Height(), d.Viewport(), height, narrow)
	}
}

// However many widths a drag asks for, it makes one layout after another, each
// for the width asked for last by then and on the page of the one before.
func TestADragMakesNoMoreLayoutsThanAreDoneByItsEnd(t *testing.T) {
	const widths = 60
	for name, step := range map[string]int{"one is done after each width": 1, "one is done every seven widths": 7, "none is done before the last width": widths} {
		t.Run(name, func(t *testing.T) {
			d := prepare(t, strings.Repeat(paragraph, 40), nil, reading)
			before, done := d.passes, 0
			land := func() {
				t.Helper()
				<-d.reflow.done
				done++
				if landing, err := d.Land(); err != nil || landing.Relaid != (d.Viewport() == d.asked) {
					t.Fatalf("at %+v, asked for %+v, a layout lands %+v, %v", d.Viewport(), d.asked, landing, err)
				}
			}
			var last Viewport
			var dragged *onerender.Page
			for i := range widths {
				last = Viewport{Width: 690 - float64(i), DPR: 1}
				if err := d.Fit(last); err != nil {
					t.Fatal(err)
				}
				if (i+1)%step != 0 {
					continue
				}
				land()
				if d.reflow == nil {
					dragged = nil
					continue
				}
				if dragged != nil && d.reflow.into.page != dragged {
					t.Error("the document was styled and shaped again on another page")
				}
				dragged = d.reflow.into.page
			}
			for d.reflow != nil {
				land()
			}
			if d.Viewport() != last {
				t.Errorf("the document shows at %+v, want the last width asked for, %+v", d.Viewport(), last)
			}
			if n := d.passes - before; n != done || n > widths/step+2 {
				t.Errorf("%d widths made %d layouts, %d of them done, want one for each %d widths and two at the end", widths, n, done, step)
			}
		})
	}
}

func TestALayoutForAWidthTheViewLeftAgainIsNotShown(t *testing.T) {
	d := prepare(t, strings.Repeat(paragraph, 40), nil, reading)
	if err := d.Fit(Viewport{Width: 300, DPR: 1}); err != nil {
		t.Fatal(err)
	}
	if err := d.Fit(reading); err != nil {
		t.Fatal(err)
	}
	<-d.reflow.done
	if landing, err := d.Land(); err != nil || landing.Relaid || d.Viewport() != reading || !d.settled() {
		t.Errorf("back at %+v the document lands %+v at %+v, %v", reading, landing, d.Viewport(), err)
	}
}

func TestAnotherDeviceScaleShowsAtItsSizeBeforeItsLayoutLands(t *testing.T) {
	d := prepare(t, strings.Repeat(paragraph, 40), nil, reading)
	height := d.Height()
	twice := reading
	twice.DPR = 2
	if err := d.Fit(twice); err != nil {
		t.Fatal(err)
	}
	if d.DeviceWidth() != 1400 || d.Width() != 700 || d.Height() != height {
		t.Errorf("at two pixels each the document is %d px wide and %v by %v, want 1400 and 700 by %v", d.DeviceWidth(), d.Width(), d.Height(), height)
	}
	refit(t, d, twice)
	opened := prepare(t, strings.Repeat(paragraph, 40), nil, twice)
	if got, want := whole(t, d), whole(t, opened); !slices.Equal(got.Pix, want.Pix) {
		t.Error("landed, the document is not drawn as one opened at the scale")
	}
}

func TestASelectionAndAFocusedLinkOutliveAResizeAndAPressHoldsTheLayoutUnderIt(t *testing.T) {
	d := prepare(t, `<p id="p">some words</p><a href="https://example.com/x">a link</a>`, nil, reading)
	if on, err := d.FocusNextLink(); err != nil || !on {
		t.Fatalf("no link takes the focus: %v", err)
	}
	p := boxOf(t, d, "p")
	if err := d.Press(p.X, p.Y+5, 1, false); err != nil {
		t.Fatal(err)
	}
	if err := d.Fit(Viewport{Width: 300, DPR: 1}); err != nil {
		t.Fatal(err)
	}
	<-d.news.ready
	if landing, err := d.Land(); err != nil || landing.Relaid {
		t.Errorf("a layout lands under a press: %+v, %v", landing, err)
	}
	if err := d.Drag(p.X+200, p.Y+5); err != nil {
		t.Fatal(err)
	}
	if err := d.Release(p.X+200, p.Y+5); err != nil {
		t.Fatal(err)
	}
	if len(d.news.ready) != 1 {
		t.Fatal("a release does not tell of the layout that waited for it")
	}
	if _, on := d.Focused(); on {
		t.Fatal("a press beside the link leaves it its focus")
	}
	if on, err := d.FocusNextLink(); err != nil || !on {
		t.Fatalf("no link takes the focus: %v", err)
	}
	landing := landed(t, d)
	if text, _ := d.SelectedText(); !landing.Relaid || d.Viewport().Width != 300 || text != "some words" {
		t.Errorf("released, %+v lands at %+v with %q selected", landing, d.Viewport(), text)
	}
	if href, err := d.ActivateFocused(); err != nil || href != "https://example.com/x" {
		t.Errorf("after the resize the focus is on %q", href)
	}
	refit(t, d, reading)
	if text, _ := d.SelectedText(); text != "some words" {
		t.Errorf("at the first width again %q is selected", text)
	}
}

func TestADocumentDroppedWhileItIsLaidOutShowsAtTheNextWidthAskedFor(t *testing.T) {
	d := prepare(t, strings.Repeat(paragraph, 40), nil, reading)
	narrow := Viewport{Width: 300, DPR: 1}
	if err := d.Fit(narrow); err != nil {
		t.Fatal(err)
	}
	gone := d.reflow.done
	if err := d.Drop(); err != nil {
		t.Fatal(err)
	}
	<-gone
	if landing, err := d.Land(); err != nil || landing.Relaid || d.Viewport() != reading {
		t.Errorf("dropped, the document lands %+v at %+v, %v", landing, d.Viewport(), err)
	}
	refit(t, d, narrow)
	if d.Viewport() != narrow {
		t.Errorf("shown again it is at %+v, want %+v", d.Viewport(), narrow)
	}
}

func TestAPictureLostOnceADocumentWasDroppedGivesWayToItsAlternativeText(t *testing.T) {
	d := prepare(t, photos(1, ""), map[string][]byte{"cid:0": sizedPNG(200, 150)}, oneToOne)
	if err := d.Drop(); err != nil {
		t.Fatal(err)
	}
	settle(t, d, 0, 1)
	if d.Height() >= 150 || d.Viewport() != oneToOne {
		t.Errorf("the document is %v tall at %+v, want its text where it was", d.Height(), d.Viewport())
	}
}

// A picture is fitted to the view by its size; once it is lost its text takes
// the room text does.
func TestAWidePictureThatIsLostIsNoLongerFittedToTheView(t *testing.T) {
	const html = paragraph + `<img src="cid:0" alt="its text">`
	whole := bluePNG(t, 1200, 600)
	d := prepare(t, html, map[string][]byte{"cid:0": whole[:len(whole)-30]}, reading)
	settle(t, d, 0, 1)
	missing := prepare(t, html, nil, reading)
	if d.Height() != missing.Height() || d.Width() != missing.Width() {
		t.Errorf("the document is %v by %v, want %v by %v, as one without the picture", d.Width(), d.Height(), missing.Width(), missing.Height())
	}
}

// The race detector sees what the layout being made and the document shown
// share.
func TestADocumentIsDrawnAndReadWhileItsNextLayoutIsMade(t *testing.T) {
	d := prepare(t, `<style>a:hover{color:#f00}</style><a href="https://example.com/x">a link</a>`+strings.Repeat(paragraph+`<img src="cid:0"><p style="background:url(cid:1)">text</p>`, 40), widePhotos(t), reading)
	for _, at := range viewsOf(1, []float64{600, 500, 640}) {
		if err := d.Fit(at); err != nil {
			t.Fatal(err)
		}
		for row := 0; !d.reflow.over(); row++ {
			if _, err := d.tile(place{row: row % 4}); err != nil {
				t.Fatal(err)
			}
			if _, _, err := d.Hover(20, 20+float64(row%2)*200); err != nil {
				t.Fatal(err)
			}
			if err := d.SelectAll(); err != nil {
				t.Fatal(err)
			}
			d.pictures.next()
		}
		refit(t, d, at)
		if d.Viewport() != at {
			t.Errorf("shown at %+v, want %+v", d.Viewport(), at)
		}
	}
}

// A layout that panics is the error of its document, which stays as it was.
func TestALayoutThatPanicsLeavesTheDocumentAsItIs(t *testing.T) {
	d := prepare(t, paragraph, nil, reading)
	page := d.page
	d.source.fonts = func() (*onerender.Fonts, error) { panic("bad font") }
	if err := d.Fit(Viewport{Width: reading.Width, DPR: 2 * reading.DPR}); err != nil {
		t.Fatal(err)
	}
	if err := d.Settle(context.Background(), image.Rect(0, 0, d.DeviceWidth(), 1)); !errors.Is(err, ErrPanicked) {
		t.Errorf("settling gives %v, want ErrPanicked", err)
	}
	if d.page != page || d.reflow != nil {
		t.Errorf("another page is shown %v, a layout runs %v", d.page != page, d.reflow != nil)
	}
}
