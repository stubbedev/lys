package client

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/app"

	"github.com/stubbedev/lys/mail/body"
	"github.com/stubbedev/lys/mail/internal/client/clientbus"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailto"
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

func TestFilesHandedToComposeAreAttachedSentAndLeaveTheShelfWithTheWindow(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	hs.start()
	files, err := Receive(hs.shelf, OSFiles{MIME: hs.mime}, []clientbus.Incoming{incoming(t, "plan.txt", "", []byte("the plan\n")), incoming(t, "data.bin", "application/x-thing", []byte{1, 2})})
	if err != nil {
		t.Fatal(err)
	}
	hs.do(func() {
		Compose(hs.c.cfg, NewMessageWith(mailto.Mail{To: []mailapi.Address{{Addr: "grace@navy.example"}}}, files), func(string) {})
	})
	w, m := hs.window(t)
	if got := hs.attachedNames(m); len(got) != 2 || !strings.HasPrefix(got[0], "plan.txt (") || !strings.HasPrefix(got[1], "data.bin (") {
		t.Fatalf("attached %q", got)
	}
	hs.composeKey(w, xkb.KeyReturn, app.ModCtrl)
	sent := hs.mail.compose().sent
	if len(sent) != 1 || len(sent[0].files) != 2 ||
		sent[0].files[0] != (sentFile{name: "plan.txt", media: "text/plain", data: "the plan\n"}) ||
		sent[0].files[1] != (sentFile{name: "data.bin", media: "application/x-thing", data: "\x01\x02"}) {
		t.Fatalf("sent %+v", sent)
	}
	hs.settle()
	for _, f := range files {
		if _, err := os.Stat(f.Path); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s stays on the shelf after the window closed: %v", f.Path, err)
		}
	}
}

func TestFilesPastTheLargestMessageAreRefusedAndLeaveNothingOnTheShelf(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	small := incoming(t, "small.txt", "", []byte("ok"))
	big := incoming(t, "big.bin", "", make([]byte, body.MaxMessage))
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
