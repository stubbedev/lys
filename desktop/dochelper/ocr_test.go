package dochelper

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/waittest"
)

func ocrClient(t *testing.T, timeout time.Duration) (*OCRClient, string) {
	t.Helper()
	path, err := Locate(installedFake(t))
	if err != nil {
		t.Fatal(err)
	}
	c := NewOCRClient(OCRStarter(path, OCRServing{Memory: fakeMemory}), timeout)
	t.Cleanup(func() { _ = c.Close() })
	return c, path
}

func TestAnOCRClientReadsThroughItsHelper(t *testing.T) {
	c, path := ocrClient(t, RequestTimeout)
	text, err := c.Text(context.Background(), "/image.png")
	if err != nil || text != "page text" {
		t.Fatalf("Text = %q, %v", text, err)
	}
	pids := starts(t, path)
	if len(pids) != 1 {
		t.Fatalf("the helper started %d times, want once", len(pids))
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if alive(pids[0]) {
		t.Error("the helper runs on after the close")
	}
	if _, err := c.Text(context.Background(), "/image.png"); !errors.Is(err, errOCRClosed) {
		t.Errorf("a request after the close = %v, want errOCRClosed", err)
	}
}

func TestAnOCRClientReadsWhereEachCharacterLies(t *testing.T) {
	c, _ := ocrClient(t, RequestTimeout)
	got, err := c.Read(context.Background(), "/image.png")
	if err != nil {
		t.Fatal(err)
	}
	if got.Size != fakeImageText.Size || got.Text.String() != "page text" || !reflect.DeepEqual(got.Text, fakeImageText.Text) {
		t.Fatalf("Read = %+v, want %+v", got, fakeImageText)
	}
}

func TestAnOCRClientRefusesTheTextOfAnImageOfNoSize(t *testing.T) {
	c, path := ocrClient(t, RequestTimeout)
	if _, err := c.Read(context.Background(), "/sizeless.png"); !errors.Is(err, errProtocol) {
		t.Fatalf("the text of an image of no size = %v, want errProtocol", err)
	}
	if _, err := c.Read(context.Background(), "/image.png"); err != nil {
		t.Fatalf("the request after: %v", err)
	}
	if n := len(starts(t, path)); n != 2 {
		t.Errorf("the helper started %d times, want again after the malformed answer", n)
	}
}

func TestAnOCRClientTellsTheHelpersDefinedFailures(t *testing.T) {
	c, path := ocrClient(t, RequestTimeout)
	for _, c2 := range []struct {
		path string
		want error
	}{
		{"/blank.png", ErrBlank},
		{"/junk.png", ErrNotText},
	} {
		if _, err := c.Text(context.Background(), c2.path); !errors.Is(err, c2.want) || !errors.Is(err, ErrNoText) {
			t.Errorf("%s = %v, want %v", c2.path, err, c2.want)
		}
		if _, err := c.Text(context.Background(), "/image.png"); err != nil {
			t.Fatalf("the request after %s: %v", c2.path, err)
		}
	}
	if n := len(starts(t, path)); n != 1 {
		t.Errorf("the helper started %d times, want once for per-image failures", n)
	}
}

func TestAnOCRClientPastTheDeadlineIsKilledAndRestarted(t *testing.T) {
	const timeout = 300 * time.Millisecond
	c, path := ocrClient(t, timeout)
	if _, err := c.Text(context.Background(), "/image.png"); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	_, err := c.Text(context.Background(), "/hang.png")
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("a hanging image = %v, want ErrTimeout", err)
	}
	if took := time.Since(start); took < timeout {
		t.Errorf("the request gave up after %v, before its %v", took, timeout)
	}
	pids := starts(t, path)
	if alive(pids[0]) {
		t.Error("the hanging helper was not killed")
	}
	if _, err := c.Text(context.Background(), "/image.png"); err != nil {
		t.Fatalf("the request after: %v", err)
	}
	if n := len(starts(t, path)); n != 2 {
		t.Errorf("the helper started %d times, want again after the kill", n)
	}
}

func TestAnOCRClientWhoseImageIsPastTheMemoryCapGetsTooLarge(t *testing.T) {
	c, path := ocrClient(t, RequestTimeout)
	if _, err := c.Text(context.Background(), "/grow.png"); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("an image past the memory = %v, want ErrTooLarge", err)
	}
	if _, err := c.Text(context.Background(), "/image.png"); err != nil {
		t.Fatalf("the request after: %v", err)
	}
	pids := starts(t, path)
	if len(pids) != 2 || alive(pids[0]) {
		t.Errorf("the helpers started as %v, want the first dead and a second", pids)
	}
}

func TestAnOCRClientWhoseHelperDiesGetsDefinedErrorAndRestarts(t *testing.T) {
	c, path := ocrClient(t, RequestTimeout)
	_, err := c.Text(context.Background(), "/crash.png")
	if !errors.Is(err, ErrHelperDied) || errors.Is(err, ErrTimeout) {
		t.Fatalf("a helper that died = %v, want ErrHelperDied", err)
	}
	if _, err := c.Text(context.Background(), "/image.png"); err != nil {
		t.Fatalf("the request after: %v", err)
	}
	pids := starts(t, path)
	if len(pids) != 2 || alive(pids[0]) {
		t.Errorf("the helpers started as %v, want the first dead and a second", pids)
	}
}

func TestAnOCRClientStopsWithItsContextCause(t *testing.T) {
	c, path := ocrClient(t, time.Hour)
	cause := errors.New("the user dismissed it")
	ctx, cancel := context.WithCancelCause(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := c.Text(ctx, "/hang.png")
		done <- err
	}()
	waittest.Until(t, func() bool {
		said, err := os.ReadFile(filepath.Join(filepath.Dir(path), startsFile))
		return err == nil && bytes.HasSuffix(said, []byte("\n"))
	}, "the helper to start")
	cancel(cause)
	if err := <-done; !errors.Is(err, cause) {
		t.Fatalf("a cancelled reading = %v, want %v", err, cause)
	}
	pid := starts(t, path)[0]
	if alive(pid) {
		t.Error("the cancelled helper was not killed")
	}
	if _, err := c.Text(context.Background(), "/image.png"); err != nil {
		t.Fatal(err)
	}
}

func TestOCRServingCommandLineRoundTrips(t *testing.T) {
	want := OCRServing{Memory: Memory{Hard: 1 << 20, Soft: 1 << 19}}
	got, ok, err := ParseOCRServing(want.Args())
	if !ok || err != nil || got != want {
		t.Fatalf("ParseOCRServing(%q) = %+v, %v, %v", want.Args(), got, ok, err)
	}
	for _, args := range [][]string{
		{OCRCommand, "-memory", "0", "-soft-memory", "1"},
		{OCRCommand, "-memory", "2", "-soft-memory", "3"},
		{OCRCommand, "-memory", "2", "-soft-memory", "1", "extra"},
	} {
		if _, ok, err := ParseOCRServing(args); !ok || err == nil {
			t.Errorf("%q = %v, %v, want refused", args, ok, err)
		}
	}
	if _, ok, _ := ParseOCRServing(Serving{Memory: ReadingMemory}.Args()); ok {
		t.Error("a serving command line read as an ocr one")
	}
}

func TestOCRStarterStartsTheHelperAtPath(t *testing.T) {
	path := installedFake(t)
	if got, err := Locate(path); err != nil || got != path {
		t.Fatalf("Locate = %q, %v", got, err)
	}
	if filepath.Base(path) != Program {
		t.Fatalf("the fake helper is %s", path)
	}
}
