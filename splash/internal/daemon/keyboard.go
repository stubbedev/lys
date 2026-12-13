package daemon

import (
	"log/slog"
	"time"
)

const capsLockPoll = 250 * time.Millisecond

// keymapLoad is what a keymap load read.
type keymapLoad struct {
	serial uint64
	name   string
	err    error
}

// keyboard is the console keymap the hints name, read again by serial
// loads of which only the latest counts, and the Caps Lock state polled
// while a prompt shows: capsAt is the next poll, zero while it is not
// watched.
type keyboard struct {
	keymap      string
	serial      uint64
	capsWatched bool
	capsAt      time.Time
}

// nextLoad is the serial of a keymap load starting.
func (k *keyboard) nextLoad() uint64 {
	k.serial++
	return k.serial
}

// loaded applies the keymap a load read and says whether the keymap to show
// may have changed: a load other than the latest, or one that read no keymap
// without failing, changes nothing.
func (k *keyboard) loaded(l *keymapLoad, log *slog.Logger) bool {
	if l.serial != k.serial {
		return false
	}
	if l.err != nil {
		log.Warn("showing no console keymap", "err", l.err)
	} else if l.name == "" {
		return false
	}
	if l.name != k.keymap {
		log.Info("the console keymap", "keymap", l.name)
	}
	k.keymap = l.name
	return true
}

// shown is the keymap the hints name, none without hints.
func (k *keyboard) shown(hints bool) string {
	if !hints {
		return ""
	}
	return k.keymap
}

// polling says Caps Lock has a poll due.
func (k *keyboard) polling() bool {
	return !k.capsAt.IsZero()
}

// unwatchCaps stops polling Caps Lock and says whether it was watched.
func (k *keyboard) unwatchCaps() bool {
	if !k.capsWatched {
		return false
	}
	k.capsWatched, k.capsAt = false, time.Time{}
	return true
}

// capsDue says Caps Lock is read at now: when first watched, after a key,
// and once the poll interval passed.
func (k *keyboard) capsDue(now time.Time, typed bool) bool {
	return !k.capsWatched || typed || !now.Before(k.capsAt)
}

// capsRead watches Caps Lock, read at now, for the next poll.
func (k *keyboard) capsRead(now time.Time) {
	k.capsWatched, k.capsAt = true, now.Add(capsLockPoll)
}
