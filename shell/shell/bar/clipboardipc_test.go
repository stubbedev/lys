package bar

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/service/clipboard"
	"github.com/stubbedev/lys/desktop/service/clipboard/historybudget"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/shell/internal/apptest"
	"github.com/stubbedev/lys/shell/service/clipboardipc"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/transfer"
)

func servedClipboard(t *testing.T, a *app.Application, stores clipboard.Stores) (*clipboard.Clipboard, *clipboardipc.Client) {
	t.Helper()
	history, err := clipboard.DefaultHistory(historybudget.DefaultBudget(), historybudget.DefaultPinnedBudget())
	if err != nil {
		t.Fatal(err)
	}
	var clip *clipboard.Clipboard
	if err := apptest.On(a, func() (err error) {
		clip, err = clipboard.Start(a, history, stores)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { apptest.On(a, func() bool { clip.Close(); return true }) })
	bus := dbustest.Start(t)
	shellbustest.Serve(t, bus.Conn(t), func(conn *dbus.Conn) (func(), error) {
		return serveClipboard(conn, copyTextOffLoop(a, clip), clip), nil
	})
	return clip, clipboardipc.NewClient(bus.Conn(t))
}

func putOnLoop(t *testing.T, a *app.Application, clip *clipboard.Clipboard, content transfer.Content) {
	t.Helper()
	if err := apptest.On(a, func() error { _, err := clip.Put(content); return err }); err != nil {
		t.Fatal(err)
	}
}

func TestTheClipboardHistoryIsServedToOtherProcesses(t *testing.T) {
	a := apptest.Run(t)
	pins, err := clipboard.OpenPinnedStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	clip, client := servedClipboard(t, a, clipboard.Stores{Pinned: pins})
	ctx := t.Context()
	png := []byte("\x89PNG not really")
	putOnLoop(t, a, clip, transfer.Bytes(mediatype.PNG, png))
	putOnLoop(t, a, clip, transfer.Files("/tmp/a b", "/tmp/c"))
	putOnLoop(t, a, clip, transfer.Bytes(mediatype.PDF, []byte("%PDF")))
	putOnLoop(t, a, clip, clipboard.SecretContent("hunter2"))
	if err := client.Copy(ctx, "two\n lines"); err != nil {
		t.Fatal(err)
	}
	if err := client.Pin(ctx, "1"); err != nil {
		t.Fatal(err)
	}

	entries, err := client.List(ctx, clipboardipc.All)
	if err != nil {
		t.Fatal(err)
	}
	var rows []string
	for _, e := range entries {
		content, err := client.Read(ctx, e.ID)
		if err != nil || uint64(len(content)) != e.Size {
			t.Errorf("entry %+v reads as %q, %v", e, content, err)
		}
		rows = append(rows, fmt.Sprintf("%s %s %t %q", e.ID, e.Kind, e.Pinned, e.Preview))
	}
	want := []string{`4 text false "two lines"`, `3 other false ""`, `2 files false "/tmp/a b, /tmp/c"`, `1 image true ""`}
	if !slices.Equal(rows, want) {
		t.Errorf("serves %q, want %q", rows, want)
	}
	waittest.Until(t, func() bool {
		n, err := client.Count(ctx)
		return err == nil && int(n) == len(want)
	}, "the count to follow the entries")

	if err := client.CopyEntry(ctx, "1"); err != nil {
		t.Fatal(err)
	}
	if got, err := pastePNG(ctx); err != nil || string(got) != string(png) {
		t.Errorf("once the entry is copied the clipboard pastes %q, %v", got, err)
	}

	if err := client.Clear(ctx); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(client.Unpin(ctx, "1"), client.Remove(ctx, "1")); err != nil {
		t.Error(err)
	}
	for what, act := range map[string]func(context.Context, string) error{"copy": client.CopyEntry, "pin": client.Pin, "unpin": client.Unpin, "remove": client.Remove} {
		for _, id := range []string{"1", "2", "nonsense"} {
			if err := act(ctx, id); !errors.Is(err, dbusx.ErrNotFound) {
				t.Errorf("%s of the gone entry %s = %v, want not found", what, id, err)
			}
		}
	}
}

func TestAServedFailureHasItsName(t *testing.T) {
	broken := errors.New("disk full")
	for _, tc := range []struct{ err, want error }{
		{nil, nil},
		{fmt.Errorf("pin: %w", clipboard.ErrEntryGone), dbusx.ErrNotFound},
		{fmt.Errorf("pin: %w", clipboard.ErrPinnedFull), dbusx.ErrRefused},
		{clipboard.ErrNoPinStore, dbusx.ErrUnavailable},
		{broken, broken},
	} {
		if got := (servedHistory{}).on("7", func(uint64) error { return tc.err }); !errors.Is(got, tc.want) {
			t.Errorf("%v is served as %v, want %v", tc.err, got, tc.want)
		}
	}
}
