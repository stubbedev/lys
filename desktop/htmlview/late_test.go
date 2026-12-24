package htmlview

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// awaiting is html laid out with pictures of it that are to come.
func awaiting(t *testing.T, html string, toCome ...string) *Document {
	t.Helper()
	d, err := Prepare(context.Background(), Source{HTML: []byte(html), Look: darkTheme, ToCome: toCome}, testHost(t), reading)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := d.Close(); err != nil {
			t.Error(err)
		}
	})
	return d
}

// supplied gives d the pictures and waits for all that follows.
func supplied(t *testing.T, d *Document, got map[string][]byte) {
	t.Helper()
	if err := d.Supply(got); err != nil {
		t.Fatal(err)
	}
	settle(t, d, 0, 1)
}

// A picture that comes late shows as one that was there, for a layout more
// only where the message does not say how large it is.
func TestAPictureThatComesLateShowsAsOneThatWasThere(t *testing.T) {
	for name, c := range map[string]struct {
		html   string
		layout int
	}{
		"its size in a style":        {`<img src="cid:0" alt="a photo" style="width:60px;height:40px">`, 0},
		"its size in attributes":     {`<img src="cid:0" width=60 height=40>`, 0},
		"a size and other limits":    {`<img src="cid:0" width=60 height=40 style="max-width:100%;border:3px solid red;object-fit:contain">`, 0},
		"in a table":                 {`<table border=1><tr><td><img src="cid:0" width=60 height=40><td>text</table>`, 0},
		"twice":                      {`<img src="cid:0" width=60 height=40><img src="cid:0" width=90 height=20>`, 0},
		"behind a cell":              {`<table><tr><td background="cid:0" width=60 height=40>text</table>`, 0},
		"behind an element":          {`<div style="background:url(cid:0) no-repeat;height:120px">text</div>`, 0},
		"over an element":            {`<div style="background:red;width:200px;height:90px;mask:url(cid:0) no-repeat">text</div>`, 1},
		"a pixel no one sees":        {`<img src="cid:0" width=1 height=1 alt="">`, 0},
		"no size":                    {`<img src="cid:0" alt="a photo">`, 1},
		"no size nor text":           {`<img src="cid:0">`, 1},
		"a width":                    {`<img src="cid:0" width=60>`, 1},
		"a height that is automatic": {`<img src="cid:0" width=60 height=40 style="height:auto">`, 1},
		"a share of the page":        {`<img src="cid:0" style="width:50%;height:40px">`, 1},
		"among flexible boxes":       {`<div style="display:flex"><img src="cid:0" width=600 height=40><p style="flex:1 0 300px">text</p></div>`, 2},
		"the marker of a list":       {`<ul style="list-style-image:url(cid:0)"><li>text</ul>`, 1},
		"wider than the view":        {`<img src="cid:0" width=2000 height=1000>`, 2},
	} {
		t.Run(name, func(t *testing.T) {
			html, photo := paragraph+c.html+paragraph, map[string][]byte{"cid:0": bluePNG(t, 90, 30)}
			d := awaiting(t, html, "cid:0")
			settle(t, d, 0, 1)
			if err := d.SelectAll(); err != nil {
				t.Fatal(err)
			}
			passes := d.passes
			supplied(t, d, photo)
			if got := d.passes - passes; got != c.layout {
				t.Errorf("the picture laid the document out %d times, want %d", got, c.layout)
			}
			there := prepare(t, html, photo, reading)
			if err := there.SelectAll(); err != nil {
				t.Fatal(err)
			}
			settle(t, there, 0, 1)
			got, _ := d.SelectedText()
			if want, _ := there.SelectedText(); got != want || want == "" {
				t.Errorf("the selection is %q, want %q", got, want)
			}
			if d.Height() != there.Height() || !slices.Equal(whole(t, d).Pix, whole(t, there).Pix) {
				t.Errorf("the document is %v tall and not drawn as one with the picture from the start, %v tall", d.Height(), there.Height())
			}
		})
	}
}

func TestAMaskWhosePictureIsNotThereHidesNothing(t *testing.T) {
	const masked = `<div style="background:red;height:90px;mask-image:MASK">text</div>`
	plain := prepare(t, strings.Replace(masked, "MASK", "none", 1), nil, reading)
	html := strings.Replace(masked, "MASK", "url(cid:0)", 1)
	for name, d := range map[string]*Document{"blocked": prepare(t, html, nil, reading), "to come": awaiting(t, html, "cid:0")} {
		if !slices.Equal(whole(t, d).Pix, whole(t, plain).Pix) {
			t.Errorf("with its mask's picture %s an element does not show as without one", name)
		}
	}
}

// A picture that does not come shows as one the document never had.
func TestAPictureThatDoesNotComeShowsAsItsAlternativeText(t *testing.T) {
	for _, html := range []string{
		`<img src="cid:0" alt="a photo" width=60 height=40>`,
		`<img src="cid:0" alt="a photo">`,
		`<img src="cid:0" alt="a photo" width=60 height=40><img src="cid:1" width=60 height=40>`,
	} {
		photo := map[string][]byte{"cid:1": bluePNG(t, 90, 30)}
		d := awaiting(t, paragraph+html+paragraph, "cid:0", "cid:1")
		settle(t, d, 0, 1)
		supplied(t, d, photo)
		without := prepare(t, paragraph+html+paragraph, photo, reading)
		settle(t, without, 0, 1)
		if d.Height() != without.Height() || !slices.Equal(whole(t, d).Pix, whole(t, without).Pix) {
			t.Errorf("%s: a picture that did not come does not show as its alternative text", html)
		}
		supplied(t, d, map[string][]byte{"cid:0": bluePNG(t, 90, 30)})
		if named(t, d, "cid:0").lost != nil || !d.settled() {
			t.Errorf("%s: the picture does not show when it comes after all", html)
		}
	}
}

func TestManyPicturesThatComeLateLayTheDocumentOutOnce(t *testing.T) {
	var html strings.Builder
	var toCome []string
	got := map[string][]byte{}
	for i := range 20 {
		url := fmt.Sprintf("cid:%d", i)
		fmt.Fprintf(&html, `<p><img src="%s"></p>`, url)
		toCome, got[url] = append(toCome, url), bluePNG(t, 40, 40)
	}
	d := awaiting(t, html.String(), toCome...)
	settle(t, d, 0, 1)
	passes := d.passes
	supplied(t, d, got)
	if d.passes != passes+1 {
		t.Errorf("twenty pictures laid the document out %d times, want once", d.passes-passes)
	}
}

// A picture may come while the document is being laid out for another width,
// and between that and its landing.
func TestAPictureThatComesWhileTheViewIsResizedShows(t *testing.T) {
	photo, at := map[string][]byte{"cid:0": bluePNG(t, 90, 30)}, Viewport{Width: 480, DPR: 1, LeastZoom: ReadableZoom}
	for name, img := range map[string]string{
		"its size known":         `<img src="cid:0" width=60 height=40>` + tableOf900,
		"its size unknown":       `<img src="cid:0">` + tableOf900,
		"its size unknown there": `<style>@media (max-width:500px){img{height:auto !important}}</style><img src="cid:0" width=60 height=40>`,
	} {
		html := paragraph + img
		there := prepare(t, html, photo, at)
		settle(t, there, 0, 1)
		for when, wait := range map[string]func(*reflow){"while": func(*reflow) {}, "after": func(r *reflow) { <-r.done }} {
			d := awaiting(t, html, "cid:0")
			if err := d.Fit(at); err != nil {
				t.Fatal(err)
			}
			wait(d.reflow)
			supplied(t, d, photo)
			if !d.isAt(at) || d.Height() != there.Height() || !slices.Equal(whole(t, d).Pix, whole(t, there).Pix) {
				t.Errorf("%s, %s the layout is made: the document is not drawn as one opened there with the picture", name, when)
			}
		}
	}
}

// What was made of a document no one showed lands when it is shown.
func TestNewsFromBeforeItsHostListensIsTold(t *testing.T) {
	d := awaiting(t, `<img src="cid:0">`, "cid:0")
	if err := d.Supply(map[string][]byte{"cid:0": bluePNG(t, 40, 40)}); err != nil {
		t.Fatal(err)
	}
	<-d.reflow.done
	for len(d.news.ready) == 0 {
	}
	told := 0
	d.OnNews(func() { told++ })
	if told != 1 {
		t.Errorf("the host was told %d times of what was there already, want once", told)
	}
	quiet := awaiting(t, paragraph)
	quiet.OnNews(func() { t.Error("a document with no news told of some") })
}
