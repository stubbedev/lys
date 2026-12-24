// Package vtconsole binds and unbinds the kernel's console drivers from the
// virtual terminals through /sys/class/vtconsole. With the framebuffer
// console unbound, a switch of the active VT to text mode draws nothing and
// leaves the frame a DRM master left on screen.
//
// A kernel with CONFIG_FRAMEBUFFER_CONSOLE_DEFERRED_TAKEOVER lists no
// framebuffer console until a VT in text mode has text to show. Then the
// console takes over the VTs and sets a mode on every output, whatever frame
// they show, and there is nothing to unbind before. TakeOver has that happen
// while a DRM master holds the outputs, which keeps their modes from it.
package vtconsole

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/stubbedev/lys/lib/kernfs"
)

// Class is where the kernel lists its consoles and framebuffers.
type Class struct {
	Consoles     string
	Framebuffers string
}

// System is the running kernel's.
var System = Class{Consoles: kernfs.Classes + "/" + kernfs.VTConsole, Framebuffers: kernfs.Classes + "/" + kernfs.Graphics}

const framebufferConsole = "frame buffer device"

// UnbindFramebuffer unbinds every bound framebuffer console and returns the
// entries it unbound, for Bind. A kernel without VT consoles has nothing to
// unbind.
func (c Class) UnbindFramebuffer() ([]string, error) {
	entries, listErr := c.framebufferConsoles()
	var unbound []string
	for _, e := range entries {
		bind := c.bind(e)
		bound, err := os.ReadFile(bind) //nolint:gosec // the kernel's sysfs class
		if err != nil {
			return unbound, fmt.Errorf("vtconsole: read whether %s is bound: %w", filepath.Dir(bind), err)
		}
		if strings.TrimSpace(string(bound)) == "0" {
			continue
		}
		if err := os.WriteFile(bind, []byte("0"), 0o200); err != nil {
			return unbound, fmt.Errorf("vtconsole: unbind %s from the VTs: %w", filepath.Dir(bind), err)
		}
		unbound = append(unbound, e)
	}
	return unbound, listErr
}

// Bind binds the consoles that UnbindFramebuffer returned.
func (c Class) Bind(entries []string) error {
	var errs []error
	for _, e := range entries {
		bind := c.bind(e)
		if err := os.WriteFile(bind, []byte("1"), 0o200); err != nil {
			errs = append(errs, fmt.Errorf("vtconsole: bind %s to the VTs: %w", filepath.Dir(bind), err))
		}
	}
	return errors.Join(errs...)
}

func (c Class) bind(entry string) string { return filepath.Join(c.Consoles, entry, "bind") }

// framebufferConsoles are the entries of the framebuffer consoles, with an
// error those read before it.
func (c Class) framebufferConsoles() ([]string, error) {
	entries, err := os.ReadDir(c.Consoles)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("vtconsole: list the VT consoles in %s: %w", c.Consoles, err)
	}
	var found []string
	for _, e := range entries {
		con := filepath.Join(c.Consoles, e.Name())
		name, err := os.ReadFile(filepath.Join(con, "name")) //nolint:gosec // the kernel's sysfs class
		if err != nil {
			return found, fmt.Errorf("vtconsole: read the name of %s: %w", con, err)
		}
		if strings.HasSuffix(strings.TrimSpace(string(name)), framebufferConsole) {
			found = append(found, e.Name())
		}
	}
	return found, nil
}
