package client

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/mail/body"
	"github.com/stubbedev/lys/mail/internal/client/locale"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

const laidOutOriginal = `<html><head><style>td{color:#a00}</style></head><body onload="ping()"><script>ping()</script>
<table width="300"><tr><td>Total</td><td>42</td></tr></table>
<img src="cid:cat@x" alt="cat.png"><img src="https://shop.example/logo.png" width="60" height="20"><img src="https://track.example/pixel.gif" width="1" height="1">
</body></html>`

// forwarding is a forward of a message with a table in it, that shows a picture
// it carries and one that is to be fetched.
func forwarding(t *testing.T) (*harness, composeView) {
	t.Helper()
	f := composingMail(t)
	f.parts["3/2"] = string(pngIn(red))
	f.composing.bodies[3] = mailapi.Body{Text: "Total 42\r\n", HTML: laidOutOriginal, Attachments: []mailapi.Attachment{
		{Part: "2", Type: mediatype.PNG, Name: "cat.png", Size: 4, ContentID: "cat@x"},
		{Part: "3", Type: mediatype.PDF, Name: "notes.pdf", Size: 9},
	}}
	hs := newHarness(t, f)
	hs.start()
	hs.showMessage(t, "Re: Compilers")
	hs.key(nil, 'l', app.ModCtrl)
	m := hs.composing(t)
	hs.do(func() { m.to.input.SetText("alan@example.net") })
	return hs, m
}

// forwardShows reports whether the message forwarded shows below the text, and
// the names of the buttons beside it.
func (hs *harness) forwardShows() (shows bool, buttons []string) {
	hs.run(func() {
		p := hs.c.composer.forwardPane
		if p == nil || !p.root.Visible() {
			return
		}
		shows = p.view.Document() != nil
		for _, b := range treetest.All[*widget.Button](p.root) {
			buttons = append(buttons, b.AccessibleName())
		}
	})
	return shows, buttons
}

func (hs *harness) pressForward(t *testing.T, key string) {
	t.Helper()
	hs.do(func() {
		for _, b := range treetest.All[*widget.Button](hs.c.composer.forwardPane.root) {
			if b.AccessibleName() == locale.T().Get(key) {
				b.OnClick()
				return
			}
		}
		t.Fatalf("the message forwarded has no button %q", key)
	})
}

const forwardedTable = `<table width="300"><tbody><tr><td>Total</td><td>42</td></tr></tbody></table>`

func TestAForwardSendsTheMessageAsItsSenderLaidItOut(t *testing.T) {
	hs, m := forwarding(t)
	if shows, _ := hs.forwardShows(); !shows {
		t.Error("the message forwarded does not show below the text")
	}
	if got := hs.mail.called("RemotePictures"); !slices.Equal(got, []string{"RemotePictures 3", "RemotePictures 3"}) {
		t.Errorf("the pictures to be fetched are asked for by %q, want once to read the message and once to forward it", got)
	}
	if _, _, _, _, _, text := fields(hs, m); strings.Contains(text, "42") || !strings.Contains(text, locale.T().Get("mail-forward-header")) {
		t.Errorf("the text to write in is %q, want the header of the message alone", text)
	}
	hs.do(func() { m.text.Insert("<td>See below") })
	d := sendNow(t, hs, m)
	written, f, ok, err := body.CutForward(d.HTML)
	if err != nil || !ok {
		t.Fatalf("what goes out forwards %t, %v:\n%s", ok, err, d.HTML)
	}
	if !strings.Contains(written, "See below") || strings.Contains(written, "<td>") || !strings.Contains(d.HTML, forwardedTable) {
		t.Errorf("written is\n%s\nand what goes out\n%s", written, d.HTML)
	}
	for _, kept := range []string{"cid:cat@x", "https://shop.example/logo.png"} {
		if !strings.Contains(d.HTML, kept) {
			t.Errorf("the forward does not show %s", kept)
		}
	}
	for _, gone := range []string{"ping", "track.example"} {
		if strings.Contains(d.HTML, gone) {
			t.Errorf("the forward carries %s", gone)
		}
	}
	if !strings.Contains(d.Text, "See below") || strings.Index(d.Text, "42") < strings.Index(d.Text, "See below") || f.Text == "" {
		t.Errorf("its text is %q, want what is written and then the message", d.Text)
	}
	if want := []mailapi.Part{{Message: 3, Part: "2", ContentID: "cat@x"}, {Message: 3, Part: "3"}}; !slices.Equal(d.Parts, want) {
		t.Errorf("the forward carries the parts %+v, want %+v", d.Parts, want)
	}
}

func TestAMessageTakenOutOfAForwardGoesOutOnlyOncePutBack(t *testing.T) {
	for _, back := range []bool{false, true} {
		hs, m := forwarding(t)
		hs.pressForward(t, "mail-compose-forward-remove")
		if shows, _ := hs.forwardShows(); shows {
			t.Error("taken out, the message forwarded still shows")
		}
		if back {
			hs.do(hs.undo)
			if shows, _ := hs.forwardShows(); !shows {
				t.Error("put back, the message forwarded does not show")
			}
		}
		d := sendNow(t, hs, m)
		if strings.Contains(d.HTML, "42") != back || strings.Contains(d.Text, "42") != back || slices.ContainsFunc(d.Parts, func(p mailapi.Part) bool { return p.ContentID != "" }) != back {
			t.Errorf("put back %t, the message goes out as %q with %+v", back, d.HTML, d.Parts)
		}
	}
}

func TestAMessageForwardedAsAFileIsAttachedInPlaceOfShowing(t *testing.T) {
	hs, m := forwarding(t)
	hs.pressForward(t, "mail-compose-forward-attach")
	if shows, _ := hs.forwardShows(); shows {
		t.Error("attached, the message still shows below the text")
	}
	names := hs.attachedNames(m)
	if len(names) != 2 || !strings.HasPrefix(names[1], "Re_ Compilers.eml (") && !strings.HasPrefix(names[1], "Re: Compilers.eml (") {
		t.Errorf("attaches %q", names)
	}
	sendNow(t, hs, m)
	sent := hs.mail.compose().sent[0]
	if len(sent.files) != 1 || sent.files[0].data != hs.mail.shown[3].raw || sent.files[0].media != mediatype.Mail || strings.Contains(sent.HTML, "42") {
		t.Errorf("sends the files %+v and %q", sent.files, sent.HTML)
	}
}

func TestAMessageThatCannotBeAttachedStaysInItsForward(t *testing.T) {
	hs, m := forwarding(t)
	hs.mail.set(func() { delete(hs.mail.shown, 3) })
	hs.pressForward(t, "mail-compose-forward-attach")
	if shows, _ := hs.forwardShows(); !shows || !slices.Contains(hs.toasts, locale.T().Get("mail-compose-attach-failed")) {
		t.Errorf("it shows %t, with the toasts %q", shows, hs.toasts)
	}
	if d := sendNow(t, hs, m); !strings.Contains(d.HTML, forwardedTable) {
		t.Errorf("the forward goes out as %q", d.HTML)
	}
}

func TestADraftOfAForwardGoesOnBeingOne(t *testing.T) {
	hs, m := forwarding(t)
	hs.composeKey(m, 's', app.ModCtrl)
	saved := hs.mail.compose().saved[0]
	d := saved.Draft
	d.Replaces, d.Parts = 7, []mailapi.Part{{Message: 7, Part: "2", ContentID: "cat@x"}, {Message: 7, Part: "3"}}

	f := composingMail(t)
	f.parts["7/2"] = string(pngIn(red))
	f.folders["work"] = append(f.folders["work"], mailapi.Folder{Name: "Drafts", Role: mailapi.RoleDrafts})
	f.lists[FolderOf("work", "Drafts")] = []mailapi.Summary{summary(7, 70, 1, "Ada", d.Subject, "seen", "draft")}
	f.compose().drafts[7] = mailapi.Resumed{Draft: d, Attachments: []mailapi.Attachment{
		{Part: "2", Type: mediatype.PNG, Name: "cat.png", Size: 4, ContentID: "cat@x"}, {Part: "3", Type: mediatype.PDF, Name: "notes.pdf", Size: 9},
	}}
	hs = newHarness(t, f)
	hs.start()
	hs.pickSource(t, FolderOf("work", "Drafts"))
	hs.do(func() { hs.c.messages.activated(0) })
	m = hs.composing(t)
	if shows, buttons := hs.forwardShows(); !shows || !slices.Equal(buttons, []string{locale.T().Get("mail-compose-forward-remove")}) {
		t.Errorf("resumed, the message forwarded shows %t with the buttons %q", shows, buttons)
	}
	if _, _, _, _, _, text := fields(hs, m); strings.Contains(text, "42") {
		t.Errorf("resumed, the text holds the message forwarded: %q", text)
	}
	if names := hs.attachedNames(m); len(names) != 1 || !strings.HasPrefix(names[0], "notes.pdf (") {
		t.Errorf("resumed, it attaches %q", names)
	}
	hs.composeKey(m, xkb.KeyReturn, app.ModCtrl)
	if sent := hs.mail.compose().sent; len(sent) != 1 || strings.Count(sent[0].HTML, forwardedTable) != 1 || strings.Count(sent[0].Text, "42") != 1 || !slices.Equal(sent[0].Parts, d.Parts) {
		t.Errorf("resumed, it sends %+v", sent)
	}
}

func TestAForwardOfPlainTextIsWrittenInTheTextAlone(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	hs.start()
	hs.showMessage(t, "Re: Compilers")
	hs.key(nil, 'l', app.ModCtrl)
	hs.composing(t)
	hs.run(func() {
		if hs.c.composer.forwardPane != nil || hs.c.composer.forward != nil {
			t.Error("a message with no layout of its own is carried below the text")
		}
	})
}
