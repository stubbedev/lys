package bar

import (
	"context"
	"errors"

	"github.com/stubbedev/lys/lib/dbusx"
)

// nightlightControl is the shell's night light for Nightlight1: it asks
// the current generation's on the loop, and waits for the display off it.
type nightlightControl struct {
	loop    eventLoop
	current func() *nightlightService
}

func (c nightlightControl) SetEnabled(on bool) error {
	err := c.settled("switch the night light", func(s *nightlightService) error { return s.setEnabled(on) })
	if !on && errors.Is(err, dbusx.ErrRefused) {
		// A display that refuses the tint shows none.
		return nil
	}
	return err
}

func (c nightlightControl) Preview(kelvin uint32) error {
	return c.settled("preview a temperature", func(s *nightlightService) error { return s.preview(kelvin) })
}

func (c nightlightControl) settled(what string, change func(*nightlightService) error) error {
	var settled <-chan error
	err := answerOnLoop(c.loop, what, func() error {
		s := c.current()
		if err := change(s); err != nil {
			return err
		}
		settled = s.settled()
		return nil
	})
	if err != nil {
		return err
	}
	err = <-settled
	if errors.Is(err, context.Canceled) {
		return dbusx.ErrCancelled.Errorf("%s: the shell reloaded or quit before the display took it", what)
	}
	return err
}
