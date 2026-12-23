package rofi

import (
	"bytes"
	"context"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/shell/service/launcheripc"
)

// quietWindow is how long a menu gets to end by itself before a test
// concludes that it stays open.
const quietWindow = 150 * time.Millisecond

// surface is the shell's side of the menus.
type surface struct {
	opened chan *launcheripc.Session
	gone   chan uint64
}

func (s *surface) Open(menu *launcheripc.Session) { s.opened <- menu }

func (s *surface) ClientGone(id uint64) { s.gone <- id }

func (s *surface) staysOpen(t *testing.T, exit <-chan int, when string) {
	t.Helper()
	select {
	case <-s.gone:
		t.Fatalf("%s the shell was told that its client is gone", when)
	case code := <-exit:
		t.Fatalf("%s the command ended with status %d", when, code)
	case <-time.After(quietWindow):
	}
}

func serveMenus(t *testing.T) *surface {
	t.Helper()
	s := &surface{opened: make(chan *launcheripc.Session, 1), gone: make(chan uint64, 1)}
	stop, err := launcheripc.NewServer(s).Listen()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stop)
	return s
}

func start(ctx context.Context, stdin string, stdout io.Writer, args ...string) (exit <-chan int) {
	ended := make(chan int, 1)
	go func() { ended <- rofi.Run(ctx, args, strings.NewReader(stdin), stdout, io.Discard) }()
	return ended
}

func TestAShownModeStaysOpenUntilTheShellEndsIt(t *testing.T) {
	s := serveMenus(t)
	exit := start(t.Context(), "", io.Discard, "-show", "drun")
	menu := waittest.For(t, s.opened, "the menu to open")
	if menu.Options.Mode == nil || *menu.Options.Mode != "drun" || menu.Options.Dmenu {
		t.Errorf("opened with %+v, want the mode drun", menu.Options)
	}
	s.staysOpen(t, exit, "with the menu open")
	menu.Reply(launcheripc.Cancelled())
	if code := waittest.For(t, exit, "the command to end"); code != 1 {
		t.Errorf("a cancelled menu ends with status %d, want rofi's 1", code)
	}
}

func TestADmenuSendsItsRowsStaysOpenAndPrintsWhatWasPicked(t *testing.T) {
	s := serveMenus(t)
	var out bytes.Buffer
	exit := start(t.Context(), "alpha\nbravo\n", &out, "-dmenu", "-format", "i")
	menu := waittest.For(t, s.opened, "the menu to open")
	var rows []string
	for chunk := range menu.Rows {
		rows = append(rows, chunk...)
	}
	if !slices.Equal(rows, []string{"alpha", "bravo"}) {
		t.Errorf("rows %q", rows)
	}
	s.staysOpen(t, exit, "after the last row")
	menu.Reply(launcheripc.Result(10, []launcheripc.Selected{{Index: 1, Text: "bravo"}}, "b"))
	if code := waittest.For(t, exit, "the command to end"); code != 10 || out.String() != "1\n" {
		t.Errorf("status %d with %q printed, want 10 and the index", code, out.String())
	}
}

func TestAnInterruptedCommandLeavesNoMenuOpen(t *testing.T) {
	s := serveMenus(t)
	ctx, interrupt := context.WithCancel(t.Context())
	exit := start(ctx, "", io.Discard, "-show", "drun")
	menu := waittest.For(t, s.opened, "the menu to open")
	interrupt()
	if code := waittest.For(t, exit, "the command to end"); code != 1 {
		t.Errorf("status %d, want 1", code)
	}
	if id := waittest.For(t, s.gone, "the shell to learn that its client is gone"); id != menu.ID {
		t.Errorf("client %d is gone, want %d", id, menu.ID)
	}
	menu.Release()
}

func TestWithoutAShellTheMenuFails(t *testing.T) {
	var stderr bytes.Buffer
	if code := rofi.Run(t.Context(), []string{"-show", "drun"}, strings.NewReader(""), io.Discard, &stderr); code != 1 || !strings.Contains(stderr.String(), "rofi: cannot connect to lys-shell launcher socket") {
		t.Errorf("status %d, %q", code, stderr.String())
	}
}
