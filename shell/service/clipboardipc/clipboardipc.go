// Package clipboardipc is dev.stubbe.lys.Clipboard1: the shell's clipboard
// and what it remembers of it, for another process (`lys-shell icons list
// -i`, lys-mcp). What is copied through it belongs to the shell, so it
// outlives the process that copied.
package clipboardipc

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Interface is the clipboard's interface.
const Interface = "dev.stubbe.lys.Clipboard1"

// Address is where the shell serves the clipboard.
var Address = dbusx.Address{Name: shellbus.Name, Path: shellbus.ClipboardPath, Interface: Interface}

// Kind is what an entry holds.
type Kind string

// The kinds. Files are what a file manager copies: a list of their URIs.
const (
	Text  Kind = "text"
	Files Kind = "files"
	Image Kind = "image"
	Other Kind = "other"
)

// Values is every kind.
func (Kind) Values() []string {
	return []string{string(Text), string(Files), string(Image), string(Other)}
}

// PreviewMax is the longest preview of an entry, in characters.
const PreviewMax = 200

// Entry is one thing the clipboard remembers.
type Entry struct {
	// ID names the entry for as long as this shell runs.
	ID string `json:"id"`
	// Mime is the one type the content is kept in, and is restored in.
	Mime   string `json:"mime"`
	Kind   Kind   `json:"kind"`
	Pinned bool   `json:"pinned"`
	Size   uint64 `json:"size"`
	// Preview is a text on one line, or the paths of files, cut to
	// PreviewMax. It is empty for any other kind.
	Preview string `json:"preview,omitempty"`
}

var count = dbusx.Plain[uint32]("Count")

// History is what the clipboard remembers. Its errors are ErrNotFound for
// an entry that is gone, ErrRefused for a pin there is no room for and
// ErrUnavailable where nothing can be pinned; none tells what an entry
// holds.
type History interface {
	// Newest is the entries, most recent first, at most limit of them.
	Newest(limit uint32) []Entry
	Count() uint32
	// Changes ticks after every change of the entries; stop ends the feed.
	Changes() (ticks <-chan struct{}, stop func())
	// Open finds an entry's content and returns what writes it, to be
	// called once.
	Open(id string) (write func(io.Writer) error, err error)
	// Copy puts an entry back on the clipboard and returns once it is there.
	Copy(ctx context.Context, id string) error
	Pin(id string) error
	Unpin(id string) error
	Remove(id string) error
	// Clear forgets every entry that is not pinned.
	Clear()
}

// patience is how long the reader of an entry may take none of it.
const patience = 10 * time.Second

// Export serves the clipboard on conn until the returned func runs:
// copyText puts a text on it, and history, nil for a shell that keeps none,
// is what it remembers.
func Export(conn *dbus.Conn, copyText func(text string) error, history History) (unexport func(), err error) {
	return export(conn, methods{copyText: copyText, history: history, patience: patience})
}

func export(conn *dbus.Conn, m methods) (unexport func(), err error) {
	if m.history == nil {
		return dbusx.Export(conn, Address.Path, dbusx.Interface{Name: Address.Interface, Methods: m})
	}
	return dbusx.ExportTracking(conn, Address, m, dbusx.Tracked[uint32, uint32]{Property: count, Current: m.history.Count, Changes: m.history.Changes})
}

type methods struct {
	copyText func(text string) error
	history  History
	patience time.Duration
}

// remembered answers with what do comes to on the history.
func (m methods) remembered(do func(History) error) *dbus.Error {
	if m.history == nil {
		return dbusx.Refuse(dbusx.ErrUnavailable.Errorf("the shell keeps no clipboard history"))
	}
	return dbusx.Refuse(do(m.history))
}

// Copy puts text on the clipboard; empty text is refused, as there is
// nothing to offer.
func (m methods) Copy(text string) *dbus.Error {
	if text == "" {
		return dbusx.InvalidArgs("no text to copy")
	}
	if err := m.copyText(text); err != nil {
		return dbusx.Refuse(fmt.Errorf("cannot copy to the clipboard: %w", err))
	}
	return nil
}

// List is the entries, most recent first, at most limit of them.
func (m methods) List(limit uint32) (entries []Entry, derr *dbus.Error) {
	derr = m.remembered(func(h History) error {
		entries = h.Newest(limit)
		return nil
	})
	return entries, derr
}

// Read is the read end of a pipe with the entry's content.
func (m methods) Read(id string) (content *os.File, derr *dbus.Error) {
	derr = m.remembered(func(h History) error {
		read, write, err := pipe()
		if err != nil {
			return err
		}
		send, err := h.Open(id)
		if err != nil {
			return errors.Join(err, read.Close(), write.Close())
		}
		go func() {
			err := errors.Join(send(patientWriter{to: write, patience: m.patience}), write.Close())
			if err != nil && !errors.Is(err, syscall.EPIPE) {
				log.Printf("clipboard: entry %s was not read to its end: %v", id, err)
			}
		}()
		content = read
		return nil
	})
	return content, derr
}

// pipe is a pipe whose write end takes deadlines. The read end blocks, as
// the process it is for expects of a pipe.
func pipe() (read, write *os.File, err error) {
	var ends [2]int
	if err := unix.Pipe2(ends[:], unix.O_CLOEXEC); err != nil {
		return nil, nil, fmt.Errorf("open a pipe for a clipboard entry: %w", err)
	}
	if err := unix.SetNonblock(ends[1], true); err != nil {
		return nil, nil, errors.Join(fmt.Errorf("make a pipe for a clipboard entry take deadlines: %w", err), unix.Close(ends[0]), unix.Close(ends[1]))
	}
	return os.NewFile(uintptr(ends[0]), "clipboard entry"), os.NewFile(uintptr(ends[1]), "clipboard entry"), nil
}

// patientWriter gives up once its reader took nothing for patience, so one
// that never reads holds nothing for good and a slow one gets it all.
type patientWriter struct {
	to       *os.File
	patience time.Duration
}

// patientChunk is what a pipe holds by default.
const patientChunk = 64 << 10

func (w patientWriter) Write(content []byte) (written int, err error) {
	for written < len(content) {
		if err := w.to.SetWriteDeadline(time.Now().Add(w.patience)); err != nil {
			return written, err
		}
		n, err := w.to.Write(content[written:min(written+patientChunk, len(content))])
		written += n
		if err != nil {
			return written, err
		}
	}
	return written, nil
}

// CopyEntry puts the entry back on the clipboard, in the type it is kept in
// or, for a text, every type of text.
func (m methods) CopyEntry(id string) *dbus.Error {
	return m.remembered(func(h History) error {
		ctx, cancel := context.WithTimeout(context.Background(), dbusx.AnswerTimeout)
		defer cancel()
		return h.Copy(ctx, id)
	})
}

// Pin keeps the entry for good.
func (m methods) Pin(id string) *dbus.Error {
	return m.remembered(func(h History) error { return h.Pin(id) })
}

// Unpin lets the entry make way for newer ones again.
func (m methods) Unpin(id string) *dbus.Error {
	return m.remembered(func(h History) error { return h.Unpin(id) })
}

// Remove forgets the entry, pinned or not.
func (m methods) Remove(id string) *dbus.Error {
	return m.remembered(func(h History) error { return h.Remove(id) })
}

// Clear forgets every entry that is not pinned.
func (m methods) Clear() *dbus.Error {
	return m.remembered(func(h History) error {
		h.Clear()
		return nil
	})
}
