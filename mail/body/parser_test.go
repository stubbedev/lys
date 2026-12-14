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
	"github.com/stubbedev/lys/lib/testhome"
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
	return p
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
	got, err := parser(t, DefaultMemory).Excerpts(context.Background(), [][]byte{
		[]byte("\r\nfirst message"),
		[]byte("Content-Type: text/html\r\n\r\n<p>second</p>"),
		[]byte("Content-Type: image/png\r\n\r\nx"),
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
	if _, err := p.Excerpts(context.Background(), make([][]byte, MaxExcerpts+1)); err == nil {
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
	for _, path := range []string{"", "lys-mail-body", "/bin/sh", filepath.Join(t.TempDir(), Program)} {
		if _, err := NewParser(path, DefaultMemory, time.Second); err == nil {
			t.Errorf("%s was accepted", path)
		}
	}
	if _, err := NewParser(helperPath, 0, time.Second); err == nil {
		t.Error("no memory was accepted")
	}
	if got, err := Beside(filepath.Join(helperDir.Path(), "lys-mail")); err != nil || got != helperPath {
		t.Errorf("beside lys-mail: %q %v", got, err)
	}
	if _, err := Beside(filepath.Join(t.TempDir(), "bin", "lys-mail")); err == nil {
		t.Error("a helper was found where there is none")
	}
}
