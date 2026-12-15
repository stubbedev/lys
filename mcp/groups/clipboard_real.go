package groups

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/stubbedev/lys/desktop/service/clipboard"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/service/clipboardipc"
)

type RealClipboard struct {
	conn *dbus.Conn
}

func NewRealClipboard(conn *dbus.Conn) *RealClipboard {
	return &RealClipboard{conn: conn}
}

func (r *RealClipboard) History(context.Context) ([]ClipboardEntry, error) {
	dir, ok := xdg.OS.DataDir("lys-shell")
	if !ok {
		return nil, errors.New("clipboard: no data directory")
	}
	var out []ClipboardEntry
	add := func(store *clipboard.Store, pinned bool, prefix string) {
		if store == nil {
			return
		}
		for _, rec := range store.Records() {
			entry := ClipboardEntry{
				ID:     prefix + rec.Digest.String(),
				Mime:   rec.Mime,
				Pinned: pinned,
				Kind:   clipboardKind(rec.Mime),
				Size:   rec.Size,
			}
			if entry.Kind == "text" || entry.Kind == "files" {
				var b strings.Builder
				if err := store.Read(rec, &b); err == nil && b.Len() <= 64<<10 {
					entry.Text = b.String()
				}
			}
			out = append(out, entry)
		}
	}
	if pinned, err := clipboard.OpenPinnedStore(dir); err == nil {
		add(pinned, true, "p:")
	}
	if history, err := clipboard.OpenHistoryStore(dir); err == nil {
		add(history, false, "h:")
	}
	return out, nil
}

func clipboardKind(mime string) string {
	switch {
	case strings.HasPrefix(mime, "image/"):
		return "image"
	case mime == clipboard.URIListMime:
		return "files"
	case clipboard.IsTextMime(mime):
		return "text"
	}
	return "other"
}

func (r *RealClipboard) CopyText(ctx context.Context, text string) error {
	if text == "" {
		return errors.New("clipboard: no text to copy")
	}
	return r.conn.Object(clipboardipc.ServiceName, clipboardipc.ServicePath).CallWithContext(ctx, clipboardipc.ServiceName+".CopyText", 0, text).Err
}

func (r *RealClipboard) CopyEntry(ctx context.Context, id string) error {
	dir, ok := xdg.OS.DataDir("lys-shell")
	if !ok {
		return errors.New("clipboard: no data directory")
	}
	pinned := strings.HasPrefix(id, "p:")
	digest := strings.TrimPrefix(strings.TrimPrefix(id, "p:"), "h:")
	var store *clipboard.Store
	var err error
	if pinned {
		store, err = clipboard.OpenPinnedStore(dir)
	} else {
		store, err = clipboard.OpenHistoryStore(dir)
	}
	if err != nil {
		return err
	}
	for _, rec := range store.Records() {
		if rec.Digest.String() != digest {
			continue
		}
		if clipboardKind(rec.Mime) != "text" {
			return fmt.Errorf("clipboard: entry %s is %s, only text can be copied back through %s", id, clipboardKind(rec.Mime), clipboardipc.ServiceName)
		}
		var b strings.Builder
		if err := store.Read(rec, &b); err != nil {
			return err
		}
		return r.CopyText(ctx, b.String())
	}
	return fmt.Errorf("clipboard: no entry %s", id)
}
