package body

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/buildtest"
	"github.com/stubbedev/lys/lib/posixsh"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/mail/mailapi"
)

var (
	helperDir  *buildtest.Dir
	helperPath string
)

func TestMain(m *testing.M) {
	os.Exit(testhome.Main(func() int {
		var err error
		if helperDir, err = buildtest.Hold(Program + "-test"); err == nil {
			err = helperDir.Build("./mail/cmd/" + Program)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		helperPath = filepath.Join(helperDir.Path(), Program)
		return m.Run()
	}))
}

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func parser(t *testing.T, memory int64) *Parser {
	t.Helper()
	p, err := NewParser(helperPath, memory, DefaultTimeout)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p
}

func (p *Parser) warm(t *testing.T) int {
	t.Helper()
	select {
	case w := <-p.idle:
		p.idle <- w
		return w.cmd.Process.Pid
	default:
		return 0
	}
}

func TestOneWarmWorkerServesRequestUntilItsShare(t *testing.T) {
	p, ctx := parser(t, DefaultMemory), context.Background()
	if _, err := p.Body(ctx, []byte(alternative)); err != nil {
		t.Fatal(err)
	}
	first := p.warm(t)
	if first == 0 {
		t.Fatal("no worker was kept warm")
	}
	for range WorkerRequests - 2 {
		if _, err := p.Excerpts(ctx, []Message{{[]byte("\r\nx")}}); err != nil {
			t.Fatal(err)
		}
		if got := p.warm(t); got != first {
			t.Fatalf("worker %d answered, want the warm %d", got, first)
		}
	}
	if _, err := p.Body(ctx, []byte(alternative)); err != nil {
		t.Fatal(err)
	}
	if got := p.warm(t); got != 0 {
		t.Fatalf("worker %d is kept past its %d requests", got, WorkerRequests)
	}
	if _, err := p.Body(ctx, []byte(alternative)); err != nil {
		t.Fatal(err)
	}
	if got := p.warm(t); got == 0 || got == first {
		t.Fatalf("after its share the worker is %d, want a new one", got)
	}
}

func TestAFailedRequestRestartsTheWorker(t *testing.T) {
	p, ctx := parser(t, DefaultMemory), context.Background()
	if _, err := p.Body(ctx, []byte(alternative)); err != nil {
		t.Fatal(err)
	}
	first := p.warm(t)
	if _, err := p.Body(ctx, []byte("Content-Type: multipart/mixed\r\n\r\nx")); !errors.Is(err, ErrDamaged) {
		t.Fatalf("a damaged message: %v", err)
	}
	if got := p.warm(t); got != 0 {
		t.Fatalf("the worker %d that failed is kept", got)
	}
	b, err := p.Body(ctx, []byte(alternative))
	if err != nil || b.Text != "café au lait, bitte" {
		t.Fatalf("after a failure: %+v %v", b, err)
	}
	if got := p.warm(t); got == 0 || got == first {
		t.Fatalf("after a failure the worker is %d, want a new one", got)
	}
}

func TestConcurrentRequestsEachGetAWorker(t *testing.T) {
	p, ctx := parser(t, DefaultMemory), context.Background()
	errs := make(chan error, 8)
	for range cap(errs) {
		go func() {
			b, err := p.Body(ctx, []byte(alternative))
			if err == nil && b.Text != "café au lait, bitte" {
				err = fmt.Errorf("body %+v", b)
			}
			errs <- err
		}()
	}
	for range cap(errs) {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
}

func TestTheHelperParsesABodyInItsOwnProcess(t *testing.T) {
	b, err := parser(t, DefaultMemory).Body(context.Background(), []byte(alternative))
	if err != nil {
		t.Fatal(err)
	}
	if b.Text != "café au lait, bitte" || b.HTML != "<p>café</p>" || len(b.Attachments) != 2 {
		t.Fatalf("body %+v", b)
	}
}

func TestTheHelperAnswersABatchOfExcerpts(t *testing.T) {
	got, err := parser(t, DefaultMemory).Excerpts(context.Background(), []Message{
		{[]byte("\r\nfirst message")},
		{[]byte("Content-Type: text/html\r\n"), []byte("\r\n"), []byte("<p>second</p>")},
		{[]byte("Content-Type: image/png\r\n\r\nx")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, "|") != "first message|second|" {
		t.Fatalf("excerpts %q", got)
	}
	if got, err := parser(t, DefaultMemory).Excerpts(context.Background(), nil); err != nil || got != nil {
		t.Fatalf("no messages: %q %v", got, err)
	}
}

func TestTheHelpersFailuresAreTold(t *testing.T) {
	p := parser(t, DefaultMemory)
	_, err := p.Body(context.Background(), []byte("Content-Type: multipart/mixed\r\n\r\nx"))
	if !errors.Is(err, ErrDamaged) {
		t.Errorf("a damaged message: %v", err)
	}
	if want := Program + ": " + ErrDamaged.Error() + ": "; !strings.HasPrefix(err.Error(), want) || strings.Count(err.Error(), ErrDamaged.Error()) != 1 || strings.Count(err.Error(), Program) != 1 {
		t.Errorf("a damaged message says %q, want %q once", err, want)
	}
	if _, err := p.Body(context.Background(), make([]byte, MaxMessage+1)); !errors.Is(err, ErrTooLarge) {
		t.Errorf("an oversized message: %v", err)
	}
	if _, err := p.Excerpts(context.Background(), make([]Message, MaxExcerpts+1)); err == nil {
		t.Error("an oversized batch was sent")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := p.Body(ctx, []byte("\r\nx")); !errors.Is(err, context.Canceled) {
		t.Errorf("a cancelled parse: %v", err)
	}
}

func TestTheHelperDiesPastItsMemory(t *testing.T) {
	big := "\r\n" + strings.Repeat("x", 32<<20)
	if _, err := parser(t, 4<<20).Body(context.Background(), []byte(big)); err == nil || !strings.Contains(err.Error(), Program) {
		t.Fatalf("a parse past the memory limit: %v", err)
	}
	if _, err := parser(t, DefaultMemory).Body(context.Background(), []byte(big)); err != nil {
		t.Fatalf("the same parse within the default memory: %v", err)
	}
}

func TestNewParserRunsOnlyTheHelper(t *testing.T) {
	for _, path := range []string{"", "lys-mail-body", posixsh.Path, filepath.Join(t.TempDir(), Program)} {
		if _, err := NewParser(path, DefaultMemory, time.Second); err == nil {
			t.Errorf("%s was accepted", path)
		}
	}
	if _, err := NewParser(helperPath, 0, time.Second); err == nil {
		t.Error("no memory was accepted")
	}
	if got, err := Beside(filepath.Join(helperDir.Path(), mailapi.Program)); err != nil || got != helperPath {
		t.Errorf("beside lys-mail: %q %v", got, err)
	}
	if _, err := Beside(filepath.Join(t.TempDir(), "bin", mailapi.Program)); err == nil {
		t.Error("a helper was found where there is none")
	}
}
