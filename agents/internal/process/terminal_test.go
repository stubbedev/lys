package process

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/agents/internal/secret"
	"github.com/stubbedev/lys/lib/posixsh"
	"github.com/stubbedev/lys/lib/pty"
)

// written is an output that a test waits on.
type written struct {
	mu   sync.Mutex
	text bytes.Buffer
	more chan struct{}
}

func (w *written) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n, err := w.text.Write(p)
	select {
	case w.more <- struct{}{}:
	default:
	}
	return n, err
}

func (w *written) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.text.String()
}

func (w *written) await(t *testing.T, what string) {
	t.Helper()
	for !strings.Contains(w.String(), what) {
		select {
		case <-w.more:
		case <-t.Context().Done():
			t.Fatalf("it never wrote %q: %q", what, w)
		}
	}
}

func onTerminal(t *testing.T, script string) (*Terminal, *written) {
	t.Helper()
	out := &written{more: make(chan struct{}, 1)}
	cmd := exec.Command(posixsh.Path, "-c", script)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
	p, err := StartOnTerminal(cmd, unix.Winsize{Col: 100, Row: 30}, out, func() {})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Stop(p.Interrupt) })
	return p, out
}

func freely(pty.Input) error { return nil }

func TestAProgramHasATerminalOfItsOwn(t *testing.T) {
	t.Parallel()
	p, out := onTerminal(t, `stty size; [ -t 0 ] && [ -t 1 ] && [ -t 2 ] && : >/dev/tty && echo mine; read a; echo "got $a"; exit 3`)
	out.await(t, "mine")
	if err := p.Type([]byte("word"+enter), freely); err != nil {
		t.Fatal(err)
	}
	<-p.Ended()
	if got := out.String(); got != "30 100\r\nmine\r\nword\r\ngot word\r\n" || p.Exit() != 3 {
		t.Errorf("it wrote %q and ended with %d", got, p.Exit())
	}
	if err := p.Type([]byte("more"), freely); err == nil {
		t.Error("something is typed after the end")
	}
}

func TestInterruptAndStopReachAProgramOnATerminal(t *testing.T) {
	t.Parallel()
	p, out := onTerminal(t, `trap 'echo caught' INT; echo ready; while :; do sleep 0.01; done`)
	out.await(t, "ready")
	if err := p.Type([]byte{'C' & 0x1f}, freely); err != nil {
		t.Fatal(err)
	}
	out.await(t, "caught")
	p.Stop(p.Interrupt)
	if p.Exit() != Signalled {
		t.Errorf("it ended with %d", p.Exit())
	}
}

func TestTypingIsJudgedByHowItIsTakenAtTheTime(t *testing.T) {
	t.Parallel()
	p, out := onTerminal(t, `echo first; read a; stty -echo; printf 'Password: '; read b; stty -icanon; echo keys; c=$(dd bs=1 count=2 2>/dev/null); stty echo icanon; echo "$b|$a|$b|$c"; read d`)
	const password = "hunter2 hunter2"
	refused := errors.New("refused")
	var asked []pty.Input
	refuses := func(in pty.Input) error {
		asked = append(asked, in)
		return refused
	}
	typing := func(after string, types func(func(pty.Input) error) error) {
		t.Helper()
		out.await(t, after)
		if err := types(refuses); !errors.Is(err, refused) {
			t.Errorf("typed though refused after %q: %v", after, err)
		}
		if err := types(freely); err != nil {
			t.Fatal(err)
		}
	}
	typing("first", func(refuses func(pty.Input) error) error { return p.Type([]byte("a"+enter), refuses) })
	typing("Password: ", func(refuses func(pty.Input) error) error { return p.Answer(password, refuses) })
	typing("keys", func(refuses func(pty.Input) error) error { return p.Type([]byte("no"), refuses) })
	out.await(t, secret.LeftOut+"|a|"+secret.LeftOut+"|no")
	if want := []pty.Input{{Echoes: true, Lines: true}, {Lines: true}, {}}; !slices.Equal(asked, want) {
		t.Errorf("judged by %+v, want %+v", asked, want)
	}
	if got := out.String(); strings.Contains(got, "hunter2") {
		t.Errorf("it wrote %q", got)
	}
}

func TestWhatHoldsTheTerminalAfterTheEndIsNotWaitedFor(t *testing.T) {
	t.Parallel()
	p, _ := onTerminal(t, `setsid sh -c ': >held; trap "" HUP; exec sleep 5' & while [ ! -e held ]; do sleep 0.01; done; rm held`)
	<-p.Ended()
}

func TestTheVeil(t *testing.T) {
	t.Parallel()
	const left = secret.LeftOut
	for _, tc := range []struct {
		name    string
		secrets []string
		writes  []string
		want    string
	}{
		{"nothing to hide", nil, []string{"a", "b"}, "ab"},
		{"within a write", []string{"secret"}, []string{"a secret secret."}, "a " + left + " " + left + "."},
		{"over writes", []string{"secret"}, []string{"a s", "ecr", "et b"}, "a " + left + " b"},
		{"begun and another", []string{"secret"}, []string{"sec", "ond"}, "second"},
		{"begun at the end", []string{"secret"}, []string{"is"}, "is"},
		{"most of it at the end", []string{"secret"}, []string{"a secre"}, "a " + left},
		{"the longer one", []string{"secret", "secrets"}, []string{"secrets"}, left},
		{"one that begins again", []string{"abab!"}, []string{"abab", "ab!"}, "ab" + left},
		{"one too short to tell", []string{"abc"}, []string{"abcd"}, "abcd"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var out bytes.Buffer
			v := &veil{out: &out}
			for _, one := range tc.secrets {
				v.hide(one)
			}
			for _, text := range tc.writes {
				if n, err := v.Write([]byte(text)); n != len(text) || err != nil {
					t.Fatal(n, err)
				}
			}
			v.lift()
			if out.String() != tc.want {
				t.Errorf("wrote %q, want %q", out.String(), tc.want)
			}
		})
	}
}

func FuzzVeil(f *testing.F) {
	f.Add("secret", "a secret, a secre", 3)
	f.Add("abab!", "ababab!ab", 5)
	f.Fuzz(func(t *testing.T, hidden, text string, at int) {
		if at < 0 || at > len(text) || len(hidden) < fewestHidden || len(text) > 1<<12 {
			return
		}
		var out bytes.Buffer
		v := &veil{out: &out}
		v.hide(hidden)
		for _, part := range []string{text[:at], text[at:]} {
			if _, err := v.Write([]byte(part)); err != nil {
				t.Fatal(err)
			}
		}
		written := out.Len()
		v.lift()
		if want := strings.ReplaceAll(text, hidden, secret.LeftOut); !strings.HasPrefix(want, out.String()[:written]) {
			t.Errorf("%q without %q cut at %d is %q, want %q", text, hidden, at, out.String(), want)
		}
	})
}
