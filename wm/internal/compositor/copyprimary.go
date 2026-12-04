package compositor

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/wm/internal/data"
	"github.com/stubbedev/lys/wm/internal/server"
)

const (
	selectionCopyLimit   = 64 << 20
	selectionCopyTimeout = 10 * time.Second
	selectionCopyChunk   = 64 << 10
	CopiedPrimaryToast   = "Copied the selection to the clipboard"
)

var ErrNoPrimarySelection = errors.New("nothing is selected")

func (c *Compositor) copyPrimary() error {
	if c.hooks.Notify == nil {
		return errors.New("this compositor was started without a way to show a notification")
	}
	src := c.data.Selection(data.Primary)
	if src == nil {
		return ErrNoPrimarySelection
	}
	mimes := slices.Clone(src.Mimes())
	if len(mimes) == 0 {
		return errors.New("the primary selection offers no type")
	}
	files := make([]*os.File, 0, len(mimes))
	for _, mime := range mimes {
		f, err := requestSelection(src, mime)
		if err != nil {
			return errors.Join(err, closeAll(files))
		}
		files = append(files, f)
	}
	var contents [][]byte
	c.offLoop(func() error {
		var err error
		contents, err = readSelection(mimes, files, time.Now().Add(selectionCopyTimeout))
		return err
	}, func(err error) error {
		if err != nil {
			c.report(fmt.Errorf("compositor: copyprimary: %w", err))
			return nil
		}
		if err := c.data.SetSelection(data.Clipboard, &heldSelection{c: c, mimes: mimes, contents: contents}); err != nil {
			c.report(fmt.Errorf("compositor: copyprimary: offer the copy as the clipboard: %w", err))
		}
		c.notify(CopiedPrimaryToast)
		return nil
	})
	return nil
}

func (c *Compositor) notify(summary string) {
	notify := c.hooks.Notify
	c.offLoop(func() error { return notify(summary) }, func(err error) error {
		if err != nil {
			c.report(fmt.Errorf("compositor: show %q: %w", summary, err))
		}
		return nil
	})
}

func requestSelection(src data.Source, mime string) (*os.File, error) {
	var p [2]int
	if err := unix.Pipe2(p[:], unix.O_CLOEXEC|unix.O_NONBLOCK); err != nil {
		return nil, fmt.Errorf("a pipe for %s: %w", mime, err)
	}
	r := os.NewFile(uintptr(p[0]), "selection "+mime)
	if err := errors.Join(unix.SetNonblock(p[1], false), src.Send(mime, p[1]), unix.Close(p[1])); err != nil {
		return nil, errors.Join(fmt.Errorf("ask for %s: %w", mime, err), r.Close())
	}
	return r, nil
}

func closeAll(files []*os.File) error {
	errs := make([]error, len(files))
	for i, f := range files {
		errs[i] = f.Close()
	}
	return errors.Join(errs...)
}

func readSelection(mimes []string, files []*os.File, deadline time.Time) ([][]byte, error) {
	var (
		read  sync.WaitGroup
		total atomic.Int64
	)
	contents := make([][]byte, len(files))
	errs := make([]error, len(files))
	for i, f := range files {
		read.Go(func() {
			contents[i], errs[i] = readOne(f, deadline, &total)
			if errs[i] != nil {
				errs[i] = fmt.Errorf("read %s: %w", mimes[i], errs[i])
			}
		})
	}
	read.Wait()
	return contents, errors.Join(errs...)
}

func readOne(f *os.File, deadline time.Time, total *atomic.Int64) ([]byte, error) {
	defer f.Close()
	if err := f.SetReadDeadline(deadline); err != nil {
		return nil, err
	}
	var content bytes.Buffer
	chunk := make([]byte, selectionCopyChunk)
	for {
		n, err := f.Read(chunk)
		if total.Add(int64(n)) > selectionCopyLimit {
			return nil, fmt.Errorf("the selection is larger than %d bytes", selectionCopyLimit)
		}
		content.Write(chunk[:n])
		if errors.Is(err, io.EOF) {
			return content.Bytes(), nil
		}
		if err != nil {
			return nil, err
		}
	}
}

type heldSelection struct {
	c        *Compositor
	mimes    []string
	contents [][]byte
}

func (h *heldSelection) Client() *server.Client { return nil }

func (h *heldSelection) Mimes() []string { return h.mimes }

func (h *heldSelection) Cancel() error { return nil }

func (h *heldSelection) Send(mime string, fd int) error {
	i := slices.Index(h.mimes, mime)
	if i < 0 {
		return fmt.Errorf("compositor: the copied selection holds no %s", mime)
	}
	dup, err := unix.FcntlInt(uintptr(fd), unix.F_DUPFD_CLOEXEC, 0)
	if err != nil {
		return fmt.Errorf("compositor: duplicate the fd to send the copied %s to: %w", mime, err)
	}
	if err := unix.SetNonblock(dup, true); err != nil {
		return errors.Join(fmt.Errorf("compositor: send the copied %s: %w", mime, err), unix.Close(dup))
	}
	f, content := os.NewFile(uintptr(dup), "clipboard "+mime), h.contents[i]
	h.c.offLoop(func() error { return writeSelection(f, content, time.Now().Add(selectionCopyTimeout)) }, func(err error) error {
		if err != nil {
			h.c.report(fmt.Errorf("compositor: send the copied %s: %w", mime, err))
		}
		return nil
	})
	return nil
}

func writeSelection(f *os.File, content []byte, deadline time.Time) error {
	err := f.SetWriteDeadline(deadline)
	if err == nil {
		_, err = f.Write(content)
	}
	if errors.Is(err, unix.EPIPE) {
		err = nil
	}
	return errors.Join(err, f.Close())
}
