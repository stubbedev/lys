package sockdir

import (
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestADirHoldsASocketWhateverTheTestIsCalledAndGoesAwayAfterwards(t *testing.T) {
	var dir string
	t.Run(strings.Repeat("a test name far longer than any socket path may be ", 4), func(t *testing.T) {
		dir = Dir(t)
		ln, err := net.Listen("unix", filepath.Join(dir, "lys-shell", "..", "widget.sock"))
		if err != nil {
			t.Fatalf("bind in %s: %v", dir, err)
		}
		_ = ln.Close()
		if strings.Contains(dir, "a test name") {
			t.Errorf("dir %s carries the test name", dir)
		}
	})
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("dir %s outlived its test: %v", dir, err)
	}
}

func TestTheTempDirOfALongTestCannotHoldASocket(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	t.Run(strings.Repeat("a test name far longer than any socket path may be ", 4), func(t *testing.T) {
		if ln, err := net.Listen("unix", filepath.Join(t.TempDir(), "widget.sock")); err == nil {
			_ = ln.Close()
			t.Fatal("a socket bound under t.TempDir() of a long test: sockdir would be unnecessary")
		}
	})
}

func TestDirRefusesATMPDIRTooLongForASocketNamingThePathAndTheLimit(t *testing.T) {
	tmp := filepath.Join(t.TempDir(), strings.Repeat("a-temporary-directory-deeper-than-any-socket-path-may-be-", 2))
	if err := os.Mkdir(tmp, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", tmp)
	dir, err := create()
	if err == nil {
		t.Fatalf("create() = %s under TMPDIR=%s, want a refusal", dir, tmp)
	}
	for _, want := range []string{tmp, "sun_path's " + strconv.Itoa(sunPathLen)} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the refusal %q does not name %q", err, want)
		}
	}
	if left, err := os.ReadDir(tmp); err != nil || len(left) != 0 {
		t.Errorf("the refused directory stayed behind in %s: %v %v", tmp, left, err)
	}
}

func TestTheRoomADirLeavesIsExactlyWhatSunPathHolds(t *testing.T) {
	base, err := os.MkdirTemp("", "ls")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(base) })
	pad := sunPathLen - 1 - len(base) - 1 - 1 - nameRoom
	if pad < 1 {
		t.Fatalf("TMPDIR %s leaves no room to pad a directory to the limit", os.TempDir())
	}
	widest := filepath.Join(base, strings.Repeat("p", pad))
	tooWide := widest + "p"
	for _, dir := range []string{widest, tooWide} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := fits(widest); err != nil {
		t.Fatalf("fits(%s) = %v, want room for a %d-byte name", widest, err, nameRoom)
	}
	ln, err := net.Listen("unix", filepath.Join(widest, strings.Repeat("s", nameRoom)))
	if err != nil {
		t.Fatalf("a %d-byte name under the widest dir that fits: %v", nameRoom, err)
	}
	_ = ln.Close()
	if err := fits(tooWide); err == nil {
		t.Fatalf("fits(%s) = nil, one byte past the limit", tooWide)
	}
	if ln, err := net.Listen("unix", filepath.Join(tooWide, strings.Repeat("s", nameRoom))); err == nil {
		_ = ln.Close()
		t.Fatalf("a %d-byte name bound one byte past what fits allows: the limit is not sun_path's", nameRoom)
	}
}
