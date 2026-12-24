package vtconsole

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"time"
)

// fbcon is the framebuffer console's own entry beside the framebuffers.
const fbcon = "fbcon"

var framebuffer = regexp.MustCompile(`^fb[0-9]+$`)

// TakeoverDeferred reports whether the framebuffer console has a framebuffer
// and still waits for text to take over the VTs with.
func (c Class) TakeoverDeferred() (bool, error) {
	entries, err := os.ReadDir(c.Framebuffers)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("vtconsole: list the framebuffers in %s: %w", c.Framebuffers, err)
	}
	named := func(is func(string) bool) bool {
		return slices.ContainsFunc(entries, func(e os.DirEntry) bool { return is(e.Name()) })
	}
	if !named(func(name string) bool { return name == fbcon }) || !named(framebuffer.MatchString) {
		return false, nil
	}
	consoles, err := c.framebufferConsoles()
	return err == nil && len(consoles) == 0, err
}

// DeferralWait bounds how long EndDeferral waits for the kernel to take over,
// which it does on a worker of its own, looked for every deferralPoll.
const (
	DeferralWait = time.Second
	deferralPoll = 2 * time.Millisecond
)

// EndDeferral has a console whose takeover is deferred take over, for which
// takeOver calls TakeOver on the VT on screen, and returns once it has, so
// that UnbindFramebuffer finds it. It is for whoever is about to give up the
// DRM master, before that. Without a deferred takeover it does nothing.
func (c Class) EndDeferral(takeOver func() error, after func(time.Duration) <-chan time.Time) error {
	if deferred, err := c.TakeoverDeferred(); err != nil || !deferred {
		return err
	}
	if err := takeOver(); err != nil {
		return err
	}
	deadline := after(DeferralWait)
	for {
		if deferred, err := c.TakeoverDeferred(); err != nil || !deferred {
			return err
		}
		select {
		case <-deadline:
			return fmt.Errorf("vtconsole: the framebuffer console has not taken over the VTs within %s", DeferralWait)
		case <-after(deferralPoll):
		}
	}
}

// VT is a virtual terminal to write on.
type VT interface {
	io.Writer
	Mode() (Mode, error)
	SetMode(mode Mode) error
}

// EraseLine is what a terminal clears the line of its cursor on.
const EraseLine = "\r\x1b[K"

const takeoverText = "."

// TakeOver ends a deferred takeover: it shows a character on vt, which has to
// be the VT on screen, for as long as the kernel needs to notice, and leaves
// vt in the mode it had. The kernel takes over on its own time after that;
// EndDeferral waits for it. The character is not seen while a DRM
// master holds the outputs.
func TakeOver(vt VT) error {
	mode, err := vt.Mode()
	if err != nil {
		return fmt.Errorf("vtconsole: read the mode of the VT: %w", err)
	}
	if _, err := io.WriteString(vt, takeoverText); err != nil {
		return fmt.Errorf("vtconsole: write on the VT: %w", err)
	}
	var errs []error
	if err := vt.SetMode(TextMode); err != nil {
		errs = append(errs, fmt.Errorf("vtconsole: show the VT's text: %w", err))
	}
	if err := vt.SetMode(mode); err != nil {
		errs = append(errs, fmt.Errorf("vtconsole: give the VT its mode %d back: %w", mode, err))
	}
	if _, err := io.WriteString(vt, EraseLine); err != nil {
		errs = append(errs, fmt.Errorf("vtconsole: erase what was written on the VT: %w", err))
	}
	return errors.Join(errs...)
}
