package harness

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/compositor"
	"github.com/stubbedev/lys/wm/internal/data"
	"github.com/stubbedev/lys/wm/internal/testclient"
	"github.com/stubbedev/lys/wm/internal/wm"
)

var primaryContent = map[string]string{mediatype.UTF8Text: "middle", mediatype.HTML: "<b>middle</b>", "image/x-test": "\x00\x01\xff"}

func toasting(toasts chan string) func(*compositor.Config) {
	return func(cfg *compositor.Config) {
		cfg.Hooks.Notify = func(summary string) error {
			toasts <- summary
			return nil
		}
	}
}

func paste(t *testing.T, p *party, mime string) string {
	t.Helper()
	var fds [2]int
	if err := unix.Pipe2(fds[:], unix.O_CLOEXEC); err != nil {
		t.Fatal(err)
	}
	r := os.NewFile(uintptr(fds[0]), "paste")
	defer r.Close()
	if err := errors.Join(p.cb.Selection.Data.Receive(mime, fds[1]), unix.Close(fds[1]), p.c.Display.Flush()); err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(got)
}

func sent(src *testclient.Source) int {
	n := 0
	for _, line := range src.Log {
		if strings.HasPrefix(line, "send ") {
			n++
		}
	}
	return n
}

func TestCopyPrimaryPutsEveryTypeOfTheSelectionOnTheClipboard(t *testing.T) {
	t.Parallel()
	toasts := make(chan string, 4)
	h := StartWith(t, toasting(toasts), small)
	a := join(t, h, "a")
	a.seen(t, "a focused", func() bool { return slices.Contains(a.in.Log, "kb_enter a") })
	old := a.c.DataSource(map[string]string{mediatype.Text: "old"})
	selected := a.c.PrimarySource(primaryContent)
	if err := errors.Join(a.cb.Device.SetSelection(old.Data, a.in.Serial), a.cb.Primaries.SetSelection(selected.Primary, a.in.Serial), a.c.Display.Flush()); err != nil {
		t.Fatal(err)
	}
	a.seen(t, "a's own selections", func() bool { return a.cb.Selection != nil && a.cb.Primary != nil })

	h.dispatch("copyprimary")
	a.seen(t, "every type of the primary selection asked for", func() bool { return sent(selected) == len(primaryContent) })
	a.seen(t, "the clipboard it held replaced", func() bool { return slices.Contains(old.Log, "cancelled") })
	if got := waittest.For(t, toasts, "the toast"); got != compositor.CopiedPrimaryToast {
		t.Fatalf("toasted %q, want %q", got, compositor.CopiedPrimaryToast)
	}
	h.Do(func(_ *headless.Backend, c *compositor.Compositor) error {
		if !c.Selection(data.Primary) {
			return errors.New("the copy took the primary selection with it")
		}
		return nil
	})
	if err := errors.Join(selected.Primary.Destroy(), a.c.Display.Flush()); err != nil {
		t.Fatal(err)
	}

	b := join(t, h, "b")
	b.seen(t, "the copied selection offered to b", func() bool { return b.cb.Selection != nil })
	want := slices.Sorted(maps.Keys(primaryContent))
	if got := slices.Sorted(slices.Values(b.cb.Selection.Mimes)); !slices.Equal(got, want) {
		t.Fatalf("the clipboard offers %v, want every type of the selection %v", got, want)
	}
	for mime, content := range primaryContent {
		if got := paste(t, b, mime); got != content {
			t.Errorf("pasted %q as %s, want %q", got, mime, content)
		}
	}
}

func TestCopyPrimaryWithNothingSelectedFailsAndLeavesTheClipboard(t *testing.T) {
	t.Parallel()
	toasts := make(chan string, 1)
	h := StartWith(t, toasting(toasts), small)
	a := join(t, h, "a")
	a.seen(t, "a focused", func() bool { return slices.Contains(a.in.Log, "kb_enter a") })
	kept := a.c.DataSource(map[string]string{mediatype.Text: "kept"})
	if err := errors.Join(a.cb.Device.SetSelection(kept.Data, a.in.Serial), a.c.Display.Flush()); err != nil {
		t.Fatal(err)
	}
	a.seen(t, "a's clipboard", func() bool { return a.cb.Selection != nil })
	h.Do(func(_ *headless.Backend, c *compositor.Compositor) error {
		if err := c.Dispatch(wm.CopyPrimaryAction{}); !errors.Is(err, compositor.ErrNoPrimarySelection) {
			return fmt.Errorf("copyprimary with nothing selected returned %w, want %w", err, compositor.ErrNoPrimarySelection)
		}
		return nil
	})
	h.Do(func(*headless.Backend, *compositor.Compositor) error { return nil })
	if err := a.c.Display.Roundtrip(); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(kept.Log, "cancelled") {
		t.Fatal("a failed copy replaced the clipboard")
	}
	select {
	case got := <-toasts:
		t.Fatalf("a failed copy toasted %q", got)
	default:
	}
}

func TestAToastThatCannotBeShownIsReported(t *testing.T) {
	t.Parallel()
	r := &reports{}
	h := StartWith(t, func(cfg *compositor.Config) {
		cfg.Report = r.report
		cfg.Hooks.Notify = func(string) error { return errors.New("no notification daemon") }
	}, small)
	a := join(t, h, "a")
	a.seen(t, "a focused", func() bool { return slices.Contains(a.in.Log, "kb_enter a") })
	selected := a.c.PrimarySource(map[string]string{mediatype.Text: "middle"})
	if err := errors.Join(a.cb.Primaries.SetSelection(selected.Primary, a.in.Serial), a.c.Display.Flush()); err != nil {
		t.Fatal(err)
	}
	a.seen(t, "a's primary selection", func() bool { return a.cb.Primary != nil })
	h.dispatch("copyprimary")
	a.seen(t, "the selection asked for", func() bool { return sent(selected) == 1 })
	var got []string
	h.Eventually("the toast's failure reported", func(*headless.Backend, *compositor.Compositor) bool {
		for _, err := range r.take() {
			got = append(got, err.Error())
		}
		return len(got) > 0
	})
	want := `compositor: show "` + compositor.CopiedPrimaryToast + `": no notification daemon`
	if !slices.Equal(got, []string{want}) {
		t.Fatalf("reports %q, want %q", got, want)
	}
	a.seen(t, "the copy on the clipboard", func() bool { return a.cb.Selection != nil })
}
