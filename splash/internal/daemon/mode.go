package daemon

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/stubbedev/lys/lib/intconv"
)

// Mode is what the splash is shown for.
type Mode uint8

// The modes plymouthd's --mode takes.
const (
	Boot Mode = iota
	Shutdown
	Reboot
	Kexec
	Updates
)

type modeTraits struct {
	name     string
	boots    bool
	stopping bool
	updates  bool
}

var modes = [...]modeTraits{
	Boot:     {name: "boot", boots: true},
	Shutdown: {name: "shutdown", stopping: true},
	Reboot:   {name: "reboot", stopping: true},
	Kexec:    {name: "kexec", stopping: true},
	Updates:  {name: "updates", updates: true},
}

func modeNames() []string {
	names := make([]string, len(modes))
	for i, m := range modes {
		names[i] = m.name
	}
	return names
}

// ParseMode reads a --mode value.
func ParseMode(s string) (Mode, error) {
	m := slices.IndexFunc(modes[:], func(t modeTraits) bool { return t.name == s })
	if m < 0 {
		return 0, fmt.Errorf("daemon: mode %q is none of %s", s, strings.Join(modeNames(), ", "))
	}
	return intconv.Must[Mode](m), nil
}

func (m Mode) String() string {
	if int(m) < len(modes) {
		return modes[m].name
	}
	return fmt.Sprintf("Mode(%d)", m)
}

// Stopping reports whether the machine goes down in m, so the splash stays
// until the power goes rather than waiting for a quit.
func (m Mode) Stopping() bool {
	return modes[m].stopping
}

// boots says m shows a boot, from the initrd through the switch to the real
// root, whose duration the next boot's progress is measured by.
func (m Mode) boots() bool {
	return modes[m].boots
}

// updates says m shows offline updates, the status group's bar from the
// start.
func (m Mode) updates() bool {
	return modes[m].updates
}

// InitrdRelease is the file whose presence marks the initrd.
const InitrdRelease = "/etc/initrd-release"

// RootStorageMarker is the first byte of argv[0] that makes systemd spare a
// process when it switches out of the initrd.
const RootStorageMarker = '@'

// NeedsReexec reports whether the splash, about to run in mode with argv0,
// must first re-execute itself with RootStorageMarker leading argv[0], once.
// In boot mode inside the initrd the marker lets it survive the switch to
// the real root. In the shutdown, reboot and kexec modes it keeps
// systemd-shutdown from killing it, so its card stays open until the power
// goes: the kernel puts fbdev's console back on the screen when the last
// file on a card closes, CLOSEFB or not. With closeBeforeRemoval it goes
// unmarked in those modes, so systemd-shutdown ends it while the driver can
// still take the close.
func NeedsReexec(mode Mode, argv0 string, initrd, closeBeforeRemoval bool) bool {
	if strings.HasPrefix(argv0, string(RootStorageMarker)) {
		return false
	}
	if mode.Stopping() {
		return !closeBeforeRemoval
	}
	return mode.boots() && initrd
}

// InInitrd reports whether this process runs in the initrd.
func InInitrd() (bool, error) {
	_, err := os.Stat(InitrdRelease)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("daemon: check for %s: %w", InitrdRelease, err)
	}
	return true, nil
}
