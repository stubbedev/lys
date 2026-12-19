package client

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/mail/compose"
	"github.com/stubbedev/lys/mail/internal/client/clientbus"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailto"
	"github.com/stubbedev/lys/ui/app"
)

func incoming(t *testing.T, name, media string, data []byte) clientbus.Incoming {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return clientbus.Incoming{Name: name, Type: media, Data: f}
}

func TestFilesHandedToComposeAreAttachedSentAndLeaveTheShelfWithTheMessage(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	hs.start()
	files, err := Receive(hs.shelf, OSFiles{MIME: hs.mime}, []clientbus.Incoming{incoming(t, "plan.txt", "", []byte("the plan\n")), incoming(t, "data.bin", "application/x-thing", []byte{1, 2})})
	if err != nil {
		t.Fatal(err)
	}
	hs.do(func() {
		hs.c.compose(NewMessageWith(mailto.Mail{To: []mailapi.Address{{Addr: "grace@navy.example"}}}, files))
	})
	m := hs.composing(t)
	if got := hs.attachedNames(m); len(got) != 2 || !strings.HasPrefix(got[0], "plan.txt (") || !strings.HasPrefix(got[1], "data.bin (") {
		t.Fatalf("attached %q", got)
	}
	hs.composeKey(m, xkb.KeyReturn, app.ModCtrl)
	sent := hs.mail.compose().sent
	if len(sent) != 1 || len(sent[0].files) != 2 ||
		sent[0].files[0] != (sentFile{name: "plan.txt", media: "text/plain", data: "the plan\n"}) ||
		sent[0].files[1] != (sentFile{name: "data.bin", media: "application/x-thing", data: "\x01\x02"}) {
		t.Fatalf("sent %+v", sent)
	}
	hs.settle()
	for _, f := range files {
		if _, err := os.Stat(f.Path); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s stays on the shelf after the message was sent: %v", f.Path, err)
		}
	}
}

func awaitFinalizers() {
	for range 2 {
		ran := make(chan struct{})
		runtime.SetFinalizer(&struct{ p *int }{}, func(*struct{ p *int }) { close(ran) })
		runtime.GC()
		<-ran
	}
}

func TestSendingLeavesTheDescriptorsOfItsFilesToTheComposerThatOpenedThem(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	hs.start()
	in := []clientbus.Incoming{incoming(t, "a.txt", "", []byte("a")), incoming(t, "b.txt", "", []byte("b"))}
	files, err := Receive(hs.shelf, OSFiles{MIME: hs.mime}, in)
	if err != nil {
		t.Fatal(err)
	}
	hs.do(func() {
		hs.c.compose(NewMessageWith(mailto.Mail{To: []mailapi.Address{{Addr: "grace@navy.example"}}}, files))
	})
	hs.composeKey(hs.composing(t), xkb.KeyReturn, app.ModCtrl)
	hs.settle()
	if sent := hs.mail.compose().sent; len(sent) != 1 || len(sent[0].files) != len(files) {
		t.Fatalf("sent %+v", sent)
	}
	probes := make([]*os.File, 8)
	for i := range probes {
		if probes[i], err = os.Open(in[0].Data.Name()); err != nil {
			t.Fatal(err)
		}
	}
	awaitFinalizers()
	for _, p := range probes {
		if err := p.Close(); err != nil {
			t.Errorf("a descriptor opened after the send was closed behind its owner: %v", err)
		}
	}
}

func TestFilesPastTheLargestMessageAreRefusedAndLeaveNothingOnTheShelf(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	small := incoming(t, "small.txt", "", []byte("ok"))
	big := incoming(t, "big.bin", "", make([]byte, compose.MaxAttached))
	if _, err := Receive(hs.shelf, OSFiles{MIME: hs.mime}, []clientbus.Incoming{small, big}); !errors.Is(err, errTooLarge) {
		t.Fatalf("files past the largest message: %v", err)
	}
	var left []string
	err := filepath.WalkDir(hs.shelf.Dir(), func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			left = append(left, path)
		}
		return err
	})
	if err != nil || len(left) != 0 {
		t.Fatalf("a refused receipt left %q (%v)", left, err)
	}
}

func TestEachAnswerSeedsAMessageOfItsOwnKindFromTheMessage(t *testing.T) {
	seen := map[seedKind]bool{seedNew: true, seedDraft: true}
	for _, how := range mailapi.Answers {
		got := Answering(how, 3)
		if seen[got.kind] || got.id != 3 {
			t.Fatalf("%s seeds %+v", how.Method(), got)
		}
		seen[got.kind] = true
	}
}
