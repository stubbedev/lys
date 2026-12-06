package recorder

// doubleBuffer runs a capture that waits for its source to change into
// one of two buffers while the other holds the latest frame. A copy runs
// on a goroutine of its own, as it may wait for as long as the source
// stays still; advance takes the frame it brought once it landed.
type doubleBuffer[B any] struct {
	bufs    [2]B
	front   int
	capture func(B) error
	copying bool
	landed  chan error
}

// newDoubleBuffer starts with front holding the latest frame and back
// free for the next copy.
func newDoubleBuffer[B any](front, back B, capture func(B) error) *doubleBuffer[B] {
	return &doubleBuffer[B]{bufs: [2]B{front, back}, capture: capture, landed: make(chan error, 1)}
}

// advance makes the buffer a copy landed in, if one did since the last
// call, the front, starts the next copy into the other one unless one
// runs, and returns the front. A copy that failed leaves the front as it
// was and is returned with it.
func (d *doubleBuffer[B]) advance() (B, error) {
	var err error
	select {
	case err = <-d.landed:
		d.copying = false
		if err == nil {
			d.front = 1 - d.front
		}
	default:
	}
	if !d.copying {
		d.copying = true
		back := d.bufs[1-d.front]
		go func() { d.landed <- d.capture(back) }()
	}
	return d.bufs[d.front], err
}

// close waits for a running copy, which the caller must have woken by
// ending its capture, and hands back both buffers and the copy's error.
func (d *doubleBuffer[B]) close() ([2]B, error) {
	var err error
	if d.copying {
		err = <-d.landed
		d.copying = false
	}
	return d.bufs, err
}
