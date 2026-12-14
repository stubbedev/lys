package mailapi

import (
	"errors"
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/stubbedev/lys/lib/intconv"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

func TestParseRoleRefusesUnknownRoles(t *testing.T) {
	for _, r := range []string{"", "inbox", "archive", "trash", "sent", "drafts", "junk"} {
		if _, err := ParseRole(r); err != nil {
			t.Errorf("role %q: %v", r, err)
		}
	}
	if _, err := ParseRole("spam"); err == nil {
		t.Error("an unknown role was parsed")
	}
}

func TestReceiveTakesEveryDescriptorAndRefusesAFileThatCameWithout(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = errors.Join(r.Close(), w.Close()) }()
	fd, err := syscall.Dup(int(r.Fd()))
	if err != nil {
		t.Fatal(err)
	}
	got, err := Receive([]File{{Name: "a.txt", Data: dbus.UnixFD(intconv.Must[int32](fd))}})
	if err != nil || len(got) != 1 || got[0].Name() != "a.txt" {
		t.Fatalf("received %v: %v", got, err)
	}
	got.Close()
	if _, err := Receive([]File{{Name: "kept.txt", Data: -1}, {Name: "lost.txt", Data: -1}}); err == nil || !strings.Contains(err.Error(), `"kept.txt" "lost.txt"`) {
		t.Fatalf("files without descriptors: %v", err)
	}
}

func TestEveryAnswerNamesAMethodOfItsOwn(t *testing.T) {
	seen := map[string]bool{}
	for _, a := range Answers {
		m := a.Method()
		if m == "" || seen[m] {
			t.Fatalf("answer %d names %q", a, m)
		}
		seen[m] = true
	}
}
