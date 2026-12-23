package wmclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/stubbedev/lys/lib/wmipc"
)

const captureBacklog = 4096

// Capture is an input capture on lys-wm: commands go out one at a time,
// each waiting for lys-wm to apply it, and every other event arrives on
// Events, which closes when the capture ends.
type Capture struct {
	cn      *conn
	events  chan wmipc.CaptureEvent
	applied chan struct{}
	closing chan struct{}
	ended   chan struct{}
	sending sync.Mutex
	once    sync.Once
	failure error
}

// Capture starts an input capture, which lasts until ctx is done or the
// capture is closed.
func (c *Client) Capture(ctx context.Context) (*Capture, error) {
	cn, _, err := stream[wmipc.None](ctx, c, wmipc.Request[wmipc.None]{Request: wmipc.KindCapture})
	if err != nil {
		return nil, about(wmipc.KindCapture, err)
	}
	capture := &Capture{
		cn: cn, events: make(chan wmipc.CaptureEvent, captureBacklog), applied: make(chan struct{}, 1),
		closing: make(chan struct{}), ended: make(chan struct{}),
	}
	go func() {
		defer close(capture.events)
		defer close(capture.ended)
		capture.failure = about(wmipc.KindCapture, capture.pump())
	}()
	return capture, nil
}

// OffersCapture reports whether the running lys-wm serves input
// captures.
func (c *Client) OffersCapture(ctx context.Context) (bool, error) {
	capture, err := c.Capture(ctx)
	if errors.Is(err, wmipc.ErrUnknownRequest) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, capture.Close()
}

func (c *Capture) pump() error {
	for {
		line, err := c.cn.readLine()
		if err != nil {
			return fmt.Errorf("the stream ended: %w", err)
		}
		event, known, err := wmipc.DecodeCaptureEvent(line)
		if err != nil {
			return err
		}
		if !known {
			continue
		}
		switch e := event.(type) {
		case wmipc.CaptureAppliedEvent:
			select {
			case c.applied <- struct{}{}:
			case <-c.closing:
			}
		case wmipc.CaptureErrorEvent:
			return fmt.Errorf("lys-wm refused a command: %s", e.Error)
		default:
			select {
			case c.events <- event:
			case <-c.closing:
			}
		}
	}
}

// Events are the capture's events but the acknowledgements.
func (c *Capture) Events() <-chan wmipc.CaptureEvent { return c.events }

// Err is why the capture ended, once Events is closed; it is nil before.
func (c *Capture) Err() error {
	select {
	case <-c.ended:
		return c.failure
	default:
		return nil
	}
}

func (c *Capture) command(ctx context.Context, cmd wmipc.CaptureCommand) error {
	c.sending.Lock()
	defer c.sending.Unlock()
	line, err := json.Marshal(cmd)
	if err != nil {
		return about(wmipc.KindCapture, fmt.Errorf("encode %s: %w", cmd.Command, err))
	}
	if err := c.cn.write(append(line, '\n')); err != nil {
		return about(wmipc.KindCapture, fmt.Errorf("send %s: %w", cmd.Command, err))
	}
	bound := time.NewTimer(ioTimeout)
	defer bound.Stop()
	select {
	case <-c.applied:
		return nil
	case <-c.ended:
		return fmt.Errorf("%s was not applied: %w", cmd.Command, c.failure)
	case <-ctx.Done():
		err = context.Cause(ctx)
	case <-bound.C:
		err = fmt.Errorf("%s was not applied within %v", cmd.Command, ioTimeout)
	}
	return errors.Join(about(wmipc.KindCapture, err), c.Close())
}

// SetBarriers replaces the capture's barriers and disables it.
func (c *Capture) SetBarriers(ctx context.Context, barriers []wmipc.Barrier) error {
	if barriers == nil {
		barriers = []wmipc.Barrier{}
	}
	return c.command(ctx, wmipc.CaptureCommand{Command: wmipc.CommandBarriers, Barriers: &barriers})
}

// Enable arms the barriers.
func (c *Capture) Enable(ctx context.Context) error {
	return c.command(ctx, wmipc.CaptureCommand{Command: wmipc.CommandEnable})
}

// Disable disarms the barriers and ends an active capture without an
// event.
func (c *Capture) Disable(ctx context.Context) error {
	return c.command(ctx, wmipc.CaptureCommand{Command: wmipc.CommandDisable})
}

// Release ends the active capture, moving the pointer to at first when
// it is set.
func (c *Capture) Release(ctx context.Context, at *wmipc.CapturePoint) error {
	return c.command(ctx, wmipc.CaptureCommand{Command: wmipc.CommandRelease, At: at})
}

// Close ends the capture; lys-wm releases the input it held.
func (c *Capture) Close() error {
	c.once.Do(func() { close(c.closing) })
	return c.cn.close()
}
