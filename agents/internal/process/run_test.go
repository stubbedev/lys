package process

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/posixsh"
)

func script(text string) Command {
	return Command{Path: posixsh.Path, Args: []string{"-c", text}, Env: []string{"GIVEN=yes", "PATH=" + os.Getenv("PATH")}}
}

func TestRun(t *testing.T) {
	for text, want := range map[string]Ended{
		"read a; echo \"$a $GIVEN\"; echo why >&2; exit 3": {Exit: 3, Out: []byte("in yes\n"), Said: "why"},
		"exit 0":      {},
		"kill -9 $$":  {Exit: Signalled},
		"sleep 100 &": {},
	} {
		got, err := Run(t.Context(), script(text), []byte("in\n"), 100)
		if err != nil || got.Exit != want.Exit || string(got.Out) != string(want.Out) || got.Said != want.Said {
			t.Errorf("%q ended as %+v, %v", text, got, err)
		}
	}
}

func TestRunIsBounded(t *testing.T) {
	if got, err := Run(t.Context(), script("printf 12345"), nil, 5); err != nil || string(got.Out) != "12345" {
		t.Errorf("as much as it may gives %+v, %v", got, err)
	}
	if got, err := Run(t.Context(), script("printf 123; printf 456"), nil, 5); !errors.Is(err, ErrLong{5}) {
		t.Errorf("more than it may gives %+v, %v", got, err)
	}
	if got, err := Run(t.Context(), script("cat >/dev/null; exit 0"), []byte(strings.Repeat("x", 1<<20)), 5); err != nil {
		t.Errorf("a long input gives %+v, %v", got, err)
	}
	if got, err := Run(t.Context(), script("exit 0"), []byte(strings.Repeat("x", 1<<20)), 5); err != nil {
		t.Errorf("an input nobody reads gives %+v, %v", got, err)
	}
	ctx, stop := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer stop()
	if got, err := Run(ctx, script("sleep 1000 & wait"), nil, 5); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("one that goes on gives %+v, %v", got, err)
	}
	if got, err := Run(t.Context(), Command{Path: "/gone"}, nil, 5); err == nil {
		t.Errorf("one that is not there gives %+v", got)
	}
}
