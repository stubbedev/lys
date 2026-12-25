package client

import (
	"context"
	"io"
	"log"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/htmlview"
	"github.com/stubbedev/lys/mail/body"
	"github.com/stubbedev/lys/mail/bodyview"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/ui/fontfiles"
)

func shownAt(id int64) opened { return opened{envelope: mailapi.Envelope{ID: id}} }

// testBudget is what a layout of a few hundred elements passes.
const testBudget = 4 << 20

func TestTheLastFewDisplaysAreKeptAndTheOldestLeave(t *testing.T) {
	d := displays{budget: testBudget}
	for id := range int64(keptDisplays) {
		d.put(id, shownAt(id), id)
	}
	if o, ok := d.get(0); !ok || o.envelope.ID != 0 {
		t.Fatal("a kept display was not found")
	}
	d.put(keptDisplays, shownAt(keptDisplays), keptDisplays)
	if _, ok := d.get(1); ok {
		t.Fatal("past the limit the least recently shown display is still served")
	}
	for _, id := range []int64{0, 2, keptDisplays} {
		if _, ok := d.get(id); !ok {
			t.Errorf("display %d left", id)
		}
	}
}

func formOf(t *testing.T, raw string) bodyview.Form {
	t.Helper()
	d, err := body.Show([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	f, err := bodyview.Read(strings.NewReader(string(d.Message)), d.Remote)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestShowingAMessageAgainReplacesItsDisplay(t *testing.T) {
	d := displays{budget: testBudget}
	d.put(1, opened{form: formOf(t, "Subject: a\r\n\r\ntext")}, 1)
	d.put(1, opened{}, 1)
	if o, ok := d.get(1); !ok || o.form.Size() != 0 {
		t.Fatalf("message 1 is served in %d bytes, want the display put last", o.form.Size())
	}
	if len(d.recent) != 1 {
		t.Errorf("%d displays kept of one message", len(d.recent))
	}
}

func TestAMessageKeptIsCompletedWhereItIs(t *testing.T) {
	d := displays{budget: testBudget}
	d.put(1, shownAt(1), 1)
	d.put(2, shownAt(2), 2)
	form := formOf(t, "Subject: a\r\n\r\ntext")
	d.complete(1, form)
	d.complete(3, form)
	if len(d.recent) != 2 || d.recent[0].id != 1 || d.recent[0].open.form.Size() != form.Size() || d.recent[1].open.form.Size() != 0 {
		t.Errorf("message 1 and 3 completed, %d messages are kept, the oldest %d in %d bytes", len(d.recent), d.recent[0].id, d.recent[0].open.form.Size())
	}
}

func TestMessagesAreKeptWithinTheirBudget(t *testing.T) {
	var conf config.Config
	form := formOf(t, "Content-Type: text/html\r\n\r\n<p>"+strings.Repeat("many words ", testBudget*2/5/170/11))
	laid, err := form.LayOut(context.Background(), bodyview.Layout{
		Look: htmlview.Look{TextPx: 14}, At: htmlview.Viewport{Width: 800, DPR: 1},
		Host: htmlview.Host{Fonts: htmlview.NewFonts(fontfiles.Installed{}, func() htmlview.Families { return htmlview.FamiliesOf(conf.General) }, log.New(io.Discard, "", 0))},
	})
	if err != nil {
		t.Fatal(err)
	}
	withPictures := func(share float64) opened {
		return opened{form: form.With(map[string][]byte{"cid:a": make([]byte, int(testBudget*share))}), doc: laid.Document}
	}
	text, pictures, over := opened{form: form, doc: laid.Document}, withPictures(0.4), withPictures(1.1)
	for name, c := range map[string]struct {
		put         []opened
		shown       int64
		laid, forms []int64
	}{
		"within it all keep their layouts":            {[]opened{text, text, text}, 2, []int64{0, 1, 2}, []int64{0, 1, 2}},
		"past it the oldest lose theirs":              {[]opened{text, text, text, text}, 3, []int64{1, 2, 3}, []int64{0, 1, 2, 3}},
		"the one shown keeps its own":                 {[]opened{text, text, text, text}, 0, []int64{0, 2, 3}, []int64{0, 1, 2, 3}},
		"past it in forms the oldest leave":           {[]opened{pictures, pictures, pictures, pictures}, 3, []int64{1, 2, 3}, []int64{1, 2, 3}},
		"the one shown is kept whatever its size":     {[]opened{text, over}, 1, []int64{0, 1}, []int64{0, 1}},
		"one that is large and not shown is not kept": {[]opened{text, over}, 0, []int64{0}, []int64{0}},
	} {
		d := displays{budget: testBudget}
		for id, o := range c.put {
			d.put(int64(id), o, min(int64(id), c.shown))
		}
		var laid, forms []int64
		for _, k := range d.recent {
			forms = append(forms, k.id)
			if k.open.doc != nil {
				laid = append(laid, k.id)
			}
		}
		if !slices.Equal(laid, c.laid) || !slices.Equal(forms, c.forms) {
			t.Errorf("%s: messages %v are kept and %v of them laid out, want %v and %v", name, forms, laid, c.forms, c.laid)
		}
	}
}

func TestAMessageWhoseLayoutLeftIsShownWithoutTheService(t *testing.T) {
	f := twoAccounts(t)
	f.shown[2] = shownMail{raw: "Subject: Kernel\r\nContent-Type: text/html\r\n\r\n<p>words" + strings.Repeat("<b></b>", testBudget>>11)}
	hs := newHarness(t, f)
	hs.c.reader.shown.budget = testBudget
	hs.start()
	document := func(subject string) (doc *htmlview.Document) {
		hs.pickMessage(t, subject)
		hs.run(func() { doc = hs.c.reader.view.Document() })
		return doc
	}
	small, large := document("Re: Compilers"), document("Kernel")
	asked := func() []string { return hs.mail.called("Display", "RemotePictures", "Envelope") }
	before := asked()
	if document("Re: Compilers") != small {
		t.Error("a small message is laid out again after a large one")
	}
	if !hs.pictureShows(t) {
		t.Error("the picture from the internet left")
	}
	if document("Kernel") == large {
		t.Error("a message larger than all that is kept keeps its layout while another shows")
	}
	if calls := asked(); len(calls) != len(before) {
		t.Errorf("showing the messages again called %v", calls[len(before):])
	}
}
