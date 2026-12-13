package daemon

import (
	"errors"

	"github.com/stubbedev/lys/splash/internal/console"
	"github.com/stubbedev/lys/splash/internal/theme"
)

// terminal is the VT the splash took over, nil on a kernel without VTs, with
// the queue that does its slow work off the loop, and the console captured,
// nil when it could not be, with the boot messages it wrote. graphics says
// the VT is in graphics mode; shown is what the text view last showed on it,
// nil when the next text view shows everything.
type terminal struct {
	vt       Terminal
	vtq      *vtQueue
	console  Console
	messages console.Scrollback
	graphics bool
	shown    *theme.State
	inText   theme.State
}

// output keeps the console's output b as boot messages, and writes it to the
// VT while they show.
func (t *terminal) output(b []byte, details bool) error {
	if _, err := t.messages.Write(b); err != nil {
		return err
	}
	if !details || t.vt == nil {
		return nil
	}
	_, err := t.vtq.Write(b)
	return err
}

// forget has the next text view show everything.
func (t *terminal) forget() {
	t.shown = nil
}

// clearScreen blanks the VT, as the boot messages give way to the text view.
func (t *terminal) clearScreen() error {
	_, err := t.vtq.Write([]byte(console.ClearScreen))
	return err
}

// toGraphics puts the VT in graphics mode for the screens.
func (t *terminal) toGraphics() {
	if t.vt != nil && !t.graphics {
		t.vtq.do(Terminal.Graphics)
	}
	t.graphics, t.shown = true, nil
}

// showText brings the text view on the VT to s, with the boot messages
// first while they show.
func (t *terminal) showText(s theme.State, details bool) error {
	if t.graphics {
		t.vtq.do(Terminal.Text)
		t.graphics, t.shown = false, nil
	}
	if details && t.shown == nil {
		t.showMessages()
	}
	err := console.TextView{W: t.vtq}.Show(t.shown, s)
	t.inText = s
	t.shown = &t.inText
	return err
}

// showMessages writes the end of the scrollback as it is now, once the queue
// has asked the VT how much of it fits.
func (t *terminal) showMessages() {
	lines := t.messages.Lines()
	t.vtq.do(func(vt Terminal) error {
		rows, err := vt.Rows()
		if err != nil {
			return err
		}
		_, err = vt.Write(console.Screen(lines, rows))
		return err
	})
}

// reclaim takes the VT back as the splash left it, after systemd reset the
// console in the real root or a display manager had it.
func (t *terminal) reclaim() {
	if t.vt == nil {
		return
	}
	graphics := t.graphics
	t.vtq.do(func(vt Terminal) error {
		err := vt.Reclaim()
		if graphics {
			err = errors.Join(err, vt.Graphics())
		}
		return err
	})
}

// end gives the VT and the console back as e says, once the queue's work is
// done or vtDrainWait passed.
func (t *terminal) end(e ending, clock Clock) []error {
	var errs []error
	if t.vt != nil {
		if t.vtq != nil {
			t.vtq.drain(clock.After(vtDrainWait))
		}
		errs = append(errs, e.vt(t.vt))
	}
	if t.console != nil {
		errs = append(errs, e.console(t.console))
	}
	return errs
}
