package bar

import (
	"context"
	"errors"
	"io"
	"log"
	"strconv"

	"github.com/stubbedev/lys/desktop/service/clipboard"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/intconv"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/service/clipboardipc"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/transfer"
)

// copyTextOffLoop copies text from any goroutine but the loop's, through
// the clipboard history when the shell keeps one, else the plain device.
func copyTextOffLoop(application *app.Application, clip *clipboard.Clipboard) func(text string) error {
	put := awaitLoop(application, func(content transfer.Content) (func(), error) {
		return putOnClipboard(application, clip, content)
	})
	return func(text string) error {
		_, err := put(transfer.Text(text))
		return err
	}
}

// serveClipboard exports dev.stubbe.lys.Clipboard1 on the session bus,
// copying through copyText and serving what clip remembers, nil without a
// history; the returned func stops serving.
func serveClipboard(conn *dbus.Conn, copyText func(text string) error, clip *clipboard.Clipboard) func() {
	if conn == nil {
		log.Print("clipboard: no session bus; other processes cannot copy through the shell")
		return func() {}
	}
	var history clipboardipc.History
	if clip != nil {
		history = servedHistory{clip}
	}
	var down teardown
	down.export(conn, "clipboard", func(conn *dbus.Conn) (func(), error) {
		return clipboardipc.Export(conn, copyText, history)
	})
	return down.run
}

// servedHistory is the clipboard history as other processes are shown it.
type servedHistory struct{ clip *clipboard.Clipboard }

var servedKinds = [...]clipboardipc.Kind{
	clipboard.KindText: clipboardipc.Text, clipboard.KindFiles: clipboardipc.Files,
	clipboard.KindImage: clipboardipc.Image, clipboard.KindOther: clipboardipc.Other,
}

const servedIDBase = 10

// Newest implements clipboardipc.History.
func (s servedHistory) Newest(limit uint32) []clipboardipc.Entry {
	snap := s.clip.Newest(int(limit))
	defer snap.Release()
	entries := make([]clipboardipc.Entry, len(snap.Entries()))
	for i, e := range snap.Entries() {
		entries[i] = clipboardipc.Entry{
			ID: strconv.FormatUint(e.ID, servedIDBase), Mime: e.Mime, Kind: servedKinds[e.Kind()], Pinned: e.Pinned,
			Size: intconv.Clamp[uint64](e.Size()), Preview: e.Preview(clipboardipc.PreviewMax),
		}
	}
	return entries
}

// Count implements clipboardipc.History.
func (s servedHistory) Count() uint32 { return intconv.Clamp[uint32](s.clip.Len()) }

// Changes implements clipboardipc.History.
func (s servedHistory) Changes() (<-chan struct{}, func()) { return s.clip.Changes() }

// on has do act on the entry served as id and names what it fails with.
func (servedHistory) on(id string, do func(id uint64) error) error {
	entry, err := strconv.ParseUint(id, servedIDBase, 64)
	if err != nil {
		return dbusx.ErrNotFound.Errorf("no clipboard entry is called %q", id)
	}
	err = do(entry)
	switch {
	case errors.Is(err, clipboard.ErrEntryGone):
		return dbusx.ErrNotFound.Errorf("%v", err)
	case errors.Is(err, clipboard.ErrPinnedFull):
		return dbusx.ErrRefused.Errorf("%v", err)
	case errors.Is(err, clipboard.ErrNoPinStore):
		return dbusx.ErrUnavailable.Errorf("%v", err)
	}
	return err
}

// Open implements clipboardipc.History.
func (s servedHistory) Open(id string) (write func(io.Writer) error, err error) {
	err = s.on(id, func(id uint64) (err error) {
		write, err = s.clip.Open(id)
		return err
	})
	return write, err
}

// Copy implements clipboardipc.History.
func (s servedHistory) Copy(ctx context.Context, id string) error {
	return s.on(id, func(id uint64) error { return s.clip.Claim(ctx, id) })
}

// Pin implements clipboardipc.History.
func (s servedHistory) Pin(id string) error { return s.on(id, s.clip.Pin) }

// Unpin implements clipboardipc.History.
func (s servedHistory) Unpin(id string) error { return s.on(id, s.clip.Unpin) }

// Remove implements clipboardipc.History.
func (s servedHistory) Remove(id string) error {
	return s.on(id, func(id uint64) error {
		if !s.clip.Forget(id) {
			return clipboard.ErrEntryGone
		}
		return nil
	})
}

// Clear implements clipboardipc.History.
func (s servedHistory) Clear() { s.clip.ClearUnpinned() }
