package dm

import (
	"fmt"
	"log"
	"os"
	"sync"
	"syscall"
	"time"

	"github.com/stubbedev/lys/lib/vtconsole"
)

const (
	takeoverPoll = 20 * time.Millisecond
	takeoverWait = 30 * time.Second

	deferralPoll = 2 * time.Millisecond
	deferralWait = time.Second
)

type framebufferConsole struct {
	// deferred reports whether the console waits for text to take over the VTs,
	// and takeOver gives it some on the VT on screen.
	deferred func() (bool, error)
	takeOver func(vt int) error
	unbind   func() ([]string, error)
	bind     func([]string) error

	mu      sync.Mutex
	unbound []string
	release uint64
}

func newFramebufferConsole(class vtconsole.Class) *framebufferConsole {
	return &framebufferConsole{deferred: class.TakeoverDeferred, takeOver: takeOverOn, unbind: class.UnbindFramebuffer, bind: class.Bind}
}

func takeOverOn(vt int) error {
	tty, err := os.OpenFile(fmt.Sprintf("/dev/tty%d", vt), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		return fmt.Errorf("open VT %d: %w", vt, err)
	}
	defer func() { _ = tty.Close() }()
	return vtconsole.TakeOver(vtconsole.Terminal{File: tty})
}

// handOff keeps the framebuffer console off the screen once the compositor on
// vt, which still holds it, lets go. A console that has yet to take over the
// VTs does so first: left waiting, it would with the first text on a VT, over
// the greeter's last frame and with a mode set on every output.
func (f *framebufferConsole) handOff(vt int, clock clock) uint64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.release++
	if err := f.endDeferral(vt, clock); err != nil {
		log.Printf("dm: have the framebuffer console take over the VTs while the greeter's compositor holds the screen: %v; text on VT %d may put the console on screen before the session's compositor takes it", err, vt)
	}
	unbound, err := f.unbind()
	f.unbound = append(f.unbound, unbound...)
	if err != nil {
		log.Printf("dm: unbind the framebuffer console before the greeter's compositor lets go of the screen: %v; logind's switch of the VT to text mode puts the console on screen until the session's compositor takes it", err)
		return f.release
	}
	if len(unbound) > 0 {
		log.Printf("dm: unbound the framebuffer console %v, so the greeter's last frame stays on screen until the session's compositor replaces it", unbound)
	}
	return f.release
}

func (f *framebufferConsole) endDeferral(vt int, clock clock) error {
	if deferred, err := f.deferred(); err != nil || !deferred {
		return err
	}
	if err := f.takeOver(vt); err != nil {
		return err
	}
	deadline := clock.after(deferralWait)
	for {
		if deferred, err := f.deferred(); err != nil || !deferred {
			return err
		}
		select {
		case <-deadline:
			return fmt.Errorf("it has not within %s", deferralWait)
		case <-clock.after(deferralPoll):
		}
	}
}

func (f *framebufferConsole) restore(why string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.bindAgain(why)
}

func (f *framebufferConsole) restoreAfter(release uint64, why string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if release != f.release {
		return
	}
	f.bindAgain(why)
}

func (f *framebufferConsole) bindAgain(why string) {
	if len(f.unbound) == 0 {
		return
	}
	entries := f.unbound
	f.unbound = nil
	if err := f.bind(entries); err != nil {
		log.Printf("dm: bind the framebuffer console %v again: %v", entries, err)
		return
	}
	log.Printf("dm: bound the framebuffer console %v again: %s", entries, why)
}

func (f *framebufferConsole) awaitTakeover(release uint64, screen screenWatch, clock clock, done <-chan struct{}) {
	if why, decided := screen.awaitReplaced("the greeter's last frame", clock, done); decided {
		f.restoreAfter(release, why)
	}
}

type screenWatch struct {
	left scanouts
	read func() (scanouts, error)
}

func (w screenWatch) awaitReplaced(frame string, clock clock, done <-chan struct{}) (why string, decided bool) {
	deadline := clock.after(takeoverWait)
	for {
		now, err := w.read()
		switch {
		case err != nil:
			return unreadableScreen(err), true
		case w.left.replacedIn(now):
			return "a compositor replaced " + frame, true
		}
		select {
		case <-done:
			return "", false
		case <-deadline:
			return "no compositor replaced " + frame + " within " + takeoverWait.String(), true
		case <-clock.after(takeoverPoll):
		}
	}
}

func unreadableScreen(err error) string {
	return "reading what the screen shows failed: " + err.Error()
}
