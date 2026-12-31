package client

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/ui/widget"
)

// The header, the attachments and the place in the text stay as they are while
// what they show does.
func TestAnOpenMessageStaysAsItIsWhileItSaysTheSame(t *testing.T) {
	mail := composingMail(t)
	long := mail.shown[3]
	long.raw = "Subject: Re: Compilers\r\n\r\n" + strings.Repeat("Will it run?\r\n", 200)
	mail.shown[3] = long
	hs := newHarness(t, mail)
	hs.start()
	hs.showMessage(t, "Re: Compilers")
	r := hs.c.reader
	parts := func() (header, files []widget.Widget) {
		hs.run(func() { header, files = slices.Clone(r.about.Children()), slices.Clone(r.files.Children()) })
		return header, files
	}
	header, files := parts()
	if len(header) == 0 || len(files) == 0 {
		t.Fatalf("the header has %d parts and there are %d attachments", len(header), len(files))
	}
	at := func() (y int) {
		hs.run(func() { y = r.page.AxisRange(widget.Column).Offset })
		return y
	}
	win := newFrameWindow(t, hs, windowWidth, windowHeight)
	win.settle(t, "a message to scroll", func() bool {
		along := r.page.AxisRange(widget.Column)
		return along.Total > along.Page
	})
	hs.do(func() { r.page.SetOffset(0, 10) })
	was := at()
	if was == 0 {
		t.Fatal("the message is not scrolled")
	}
	from := mail.compose().envelopes[r.current]
	for name, again := range map[string]func(){
		"the contacts changed":  hs.c.ContactsChanged,
		"it is opened anew":     func() { r.show(r.current, r.subject) },
		"it is shown from away": func() { hs.c.Reveal(from) },
	} {
		hs.do(again)
		if h, f := parts(); !slices.Equal(h, header) || !slices.Equal(f, files) {
			t.Errorf("%s: the message is made again", name)
		}
		if now := at(); now != was {
			t.Errorf("%s: the message is at %d, want %d", name, now, was)
		}
	}
	mail.contacts.Hold([]contactsapi.Recipient{{Name: "The Admiral", To: []contactsapi.Mailbox{{Address: from.From.Addr}}}}, nil)
	hs.do(hs.c.ContactsChanged)
	h, f := parts()
	if slices.Equal(h, header) {
		t.Error("the header does not follow the contacts")
	}
	if !slices.Equal(f, files) {
		t.Error("another name makes the attachments again")
	}
}
