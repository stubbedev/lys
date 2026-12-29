package process

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/posixsh"
)

func shell(t *testing.T, script string) (Server, *bufio.Reader) {
	t.Helper()
	s, err := StartServer(Command{Path: posixsh.Path, Args: []string{"-c", script}, Dir: t.TempDir(), Env: []string{"A=b", "PATH=" + os.Getenv("PATH")}})
	if err != nil {
		t.Fatal(err)
	}
	return s, bufio.NewReader(s)
}

func line(t *testing.T, r *bufio.Reader) string {
	t.Helper()
	text, err := r.ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(text)
}

func TestAServerIsSpokenWith(t *testing.T) {
	s, out := shell(t, `read a; echo "$a $A $HOME"; echo oops >&2; read b`)
	if _, err := s.Write([]byte("hello\n")); err != nil {
		t.Fatal(err)
	}
	if got := line(t, out); got != "hello b" {
		t.Errorf("it said %q", got)
	}
	if err := s.Close(); err != nil {
		t.Error(err)
	}
	if got := s.Said(); got != "oops" {
		t.Errorf("its error output is %q", got)
	}
}

func TestWhatAServerStartedEndsWithIt(t *testing.T) {
	s, out := shell(t, `sleep 60 & echo $!; read b`)
	pid, err := strconv.Atoi(line(t, out))
	if err != nil {
		t.Fatal(err)
	}
	child, err := unix.PidfdOpen(pid, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(child)
	if err := s.Close(); err != nil {
		t.Error(err)
	}
	if n, err := unix.Poll([]unix.PollFd{{Fd: int32(child), Events: unix.POLLIN}}, 10_000); err != nil || n != 1 {
		t.Errorf("%d still runs: %v", pid, err)
	}
}

func TestAServerThatDoesNotEndIsEnded(t *testing.T) {
	s, out := shell(t, `trap '' TERM; echo on; while :; do sleep 1; done`)
	line(t, out)
	if err := s.Close(); err != nil {
		t.Error(err)
	}
}

func TestAProgramThatIsNotThere(t *testing.T) {
	if s, err := StartServer(Command{Path: "/none/such"}); err == nil || !strings.Contains(err.Error(), "start /none/such") {
		t.Errorf("%v, %v", s, err)
	}
}

func TestTheEndOfALongErrorOutputIsKept(t *testing.T) {
	var kept tail
	for range 100 {
		if _, err := kept.Write([]byte(strings.Repeat("a", 1000))); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := kept.Write([]byte("the end")); err != nil {
		t.Fatal(err)
	}
	if got := kept.text(); len(got) != maxSaid || !strings.HasSuffix(got, "athe end") {
		t.Errorf("%d bytes are kept", len(got))
	}
}

func TestFind(t *testing.T) {
	dir := t.TempDir()
	for name, mode := range map[string]os.FileMode{"tool": 0o700, "text": 0o600} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, mode); err != nil {
			t.Fatal(err)
		}
	}
	env := []string{"PATH=/none:.:" + dir}
	for name, want := range map[string]string{"tool": dir + "/tool", "./tool": dir + "/tool", dir + "/tool": dir + "/tool", "text": "", "other": "", "./other": ""} {
		if got, err := Find(name, dir, env); got != want || (err == nil) != (want != "") {
			t.Errorf("Find(%s) = %q, %v, want %q", name, got, err, want)
		}
	}
	if _, err := exec.LookPath("sh"); err == nil {
		if got, err := Find("sh", dir, nil); err == nil {
			t.Errorf("without a PATH it found %s", got)
		}
	}
}
