package client

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/mail/internal/client/locale"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/shelf"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
)

const compilersLink = "lys:message/work/compilers@navy.example"

func (hs *harness) open(t *testing.T, uri string) {
	t.Helper()
	do, err := opening(uri)
	if err != nil {
		t.Fatal(err)
	}
	hs.do(func() { do(hs.c) })
}

func (hs *harness) showing() (id int64) {
	hs.run(func() { id = hs.c.reader.current })
	return id
}

func (hs *harness) lastToast() string {
	var last string
	hs.run(func() {
		if len(hs.toasts) > 0 {
			last = hs.toasts[len(hs.toasts)-1]
		}
	})
	return last
}

func TestTheLinkOfAMessagePastesWithItsSubject(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	hs.start()
	hs.pickMessage(t, "Re: Compilers")
	hs.do(hs.c.copyLink)
	if len(hs.copied) != 1 || hs.lastToast() != locale.T().Get("mail-link-copied") {
		t.Fatalf("copied %d, and it says %q", len(hs.copied), hs.lastToast())
	}
	for mime, want := range map[string]string{mediatype.Markdown: "[Re: Compilers](" + compilersLink + ")\n", transfer.TextMimes()[0]: compilersLink} {
		if got, err := hs.copied[0].Bytes(mime); err != nil || string(got) != want {
			t.Errorf("as %s it is %q, %v, want %q", mime, got, err, want)
		}
	}
}

func TestALinkThatIsNotCopiedSaysWhy(t *testing.T) {
	for name, tc := range map[string]struct {
		subject string
		fails   error
		says    string
	}{
		"without a Message-ID": {"Kernel", nil, "mail-no-link"},
		"no clipboard":         {"Re: Compilers", errors.New("no seat"), "mail-copy-failed"},
	} {
		t.Run(name, func(t *testing.T) {
			hs := newHarness(t, composingMail(t))
			hs.start()
			hs.pickMessage(t, tc.subject)
			hs.copyFails = tc.fails
			hs.do(hs.c.copyLink)
			if got := hs.lastToast(); got != locale.T().Get(tc.says) || len(hs.copied) != 0 {
				t.Errorf("copied %d, and it says %q", len(hs.copied), got)
			}
		})
	}
}

func TestALinkOpensItsMessageInTheFolderItIsInNow(t *testing.T) {
	f := composingMail(t)
	hs := newHarness(t, f)
	hs.start()
	hs.do(hs.c.reader.gone)
	hs.open(t, compilersLink)
	if got := hs.showing(); got != 3 {
		t.Fatalf("the reader shows %d", got)
	}
	src := FolderOf("work", mailapi.Inbox)
	f.set(func() {
		at := slices.IndexFunc(f.lists[src], func(m mailapi.Summary) bool { return m.ID == 3 })
		moved := f.lists[src][at]
		f.lists[src] = slices.Delete(f.lists[src], at, at+1)
		to := FolderOf("work", "Lists")
		f.lists[to] = append(f.lists[to], moved)
		env := f.composing.envelopes[3]
		env.Folder = "Lists"
		f.composing.envelopes[3] = env
	})
	hs.do(hs.c.reader.gone)
	hs.open(t, compilersLink)
	var at Source
	hs.run(func() { at = hs.c.messages.source() })
	if got := hs.showing(); got != 3 || at != FolderOf("work", "Lists") {
		t.Errorf("once it moved the reader shows %d in %+v", got, at)
	}
}

func TestALinkToAMessageThatIsGoneSaysSo(t *testing.T) {
	for _, uri := range []string{"lys:message/work/gone@x", "lys:message/closed/compilers@navy.example"} {
		hs := newHarness(t, composingMail(t))
		hs.start()
		hs.open(t, uri)
		if got := hs.readerLabels(); !slices.Equal(got, []string{locale.T().Get("mail-message-gone")}) || hs.showing() != 0 {
			t.Errorf("%s shows %d and says %q", uri, hs.showing(), got)
		}
	}
}

func TestALinkThatCannotBeLookedUpLeavesWhatIsShown(t *testing.T) {
	f := composingMail(t)
	f.refused = map[string]error{"Linked": errors.New("the bus is down")}
	hs := newHarness(t, f)
	hs.start()
	was := hs.showing()
	hs.open(t, compilersLink)
	if got := hs.showing(); got != was || hs.lastToast() != locale.T().Get("mail-message-failed") {
		t.Errorf("the reader shows %d, not %d, and it says %q", got, was, hs.lastToast())
	}
}

func TestALinkOpenedBeforeThereAreAccountsWaitsForThem(t *testing.T) {
	f := composingMail(t)
	accounts := f.accounts
	f.accounts = nil
	hs := newHarness(t, f)
	hs.start()
	hs.open(t, compilersLink)
	f.set(func() { f.accounts = accounts })
	hs.do(func() { hs.c.AccountsChanged(accounts) })
	if got := hs.showing(); got != 3 {
		t.Errorf("the reader shows %d", got)
	}
}

func TestAMessageIsDraggedOutAsALinkAsAFileAndAsText(t *testing.T) {
	f := composingMail(t)
	f.shown[2] = f.shown[3]
	hs := newHarness(t, f)
	hs.start()
	hs.key(nil, 't', app.ModCtrl)
	hs.selectRows(0, 2)
	picked := hs.selectedSubjects()
	if !slices.Equal(picked, []string{"Re: Compilers", "Kernel"}) {
		t.Fatalf("picked %q", picked)
	}
	was := len(f.called(""))
	var content *widget.DragContent
	hs.do(func() { content = hs.c.drag() })
	if asked := f.called("")[was:]; len(asked) != 0 {
		t.Errorf("a drag alone asked %q", asked)
	}
	read := func(mime string) []byte {
		t.Helper()
		data, err := content.Bytes(mime)
		if err != nil {
			t.Fatalf("as %s: %v", mime, err)
		}
		return data
	}
	if got, want := transfer.ParseLinks(read(mediatype.TitledLink)), []transfer.Link{{Title: "Re: Compilers", Address: compilersLink}, {Title: "Kernel"}}; !slices.Equal(got, want) {
		t.Errorf("as links they are %q, want %q", got, want)
	}
	paths := transfer.FilePaths(transfer.ParseURIList(read(mediatype.URIList)))
	if len(paths) != 2 || filepath.Base(paths[0]) != "Re: Compilers"+shelf.MailExtension {
		t.Fatalf("as files they are %q", paths)
	}
	if data, err := os.ReadFile(paths[0]); err != nil || string(data) != f.shown[3].raw {
		t.Errorf("the file holds %q, %v", data, err)
	}
	if got := string(read(mediatype.Text)); got != "Re: Compilers\nKernel" {
		t.Errorf("as text they are %q", got)
	}
}

func TestAMessageThatCannotBeReadIsNotDraggedOut(t *testing.T) {
	f := composingMail(t)
	hs := newHarness(t, f)
	hs.start()
	hs.pickMessage(t, "Kernel")
	var content *widget.DragContent
	hs.run(func() { content = hs.c.drag() })
	down := errors.New("the bus is down")
	f.set(func() { f.err = down })
	for _, mime := range []string{mediatype.TitledLink, mediatype.URIList} {
		if got, err := content.Bytes(mime); !errors.Is(err, down) {
			t.Errorf("as %s it is %q, %v", mime, got, err)
		}
	}
	f.set(func() { f.err = nil })
}
