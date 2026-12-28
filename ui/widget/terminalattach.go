package widget

import (
	"errors"
	"fmt"
	"io"
	"sync"
)

// terminalChunk is how much of a program's output is read at once, and
// terminalUnread how much input is held for a program that does not read
// it: past it the input is refused with the bell.
const (
	terminalChunk  = 1 << 15
	terminalUnread = 1 << 22
)

// Attach has the view show what comes out of stream, a program's
// pseudo-terminal, and write what the user types to it, besides handing
// it to TerminalConfig.Input. The stream is read and written off the
// loop; invoke runs a function on it (Application.Invoke). ended runs on
// the loop once the stream ends, with nil for its end and else what went
// wrong. The returned function lets go of the stream, which its owner
// closes, and ended does not run after it.
func (v *TerminalView) Attach(stream io.ReadWriter, invoke func(func()), ended func(error)) (detach func()) {
	in := newTerminalInput()
	over := false
	end := func(err error) {
		if over {
			return
		}
		over = true
		in.close()
		if ended != nil {
			ended(err)
		}
	}
	go func() {
		if err := in.writeTo(stream); err != nil {
			invoke(func() { end(fmt.Errorf("write to the terminal's program: %w", err)) })
		}
	}()
	go func() {
		taken := make(chan struct{})
		buf := make([]byte, terminalChunk)
		for {
			n, err := stream.Read(buf)
			if n > 0 {
				invoke(func() {
					if !over {
						_, _ = v.Write(buf[:n])
					}
					taken <- struct{}{}
				})
				<-taken
			}
			if err != nil {
				if errors.Is(err, io.EOF) {
					err = nil
				} else {
					err = fmt.Errorf("read from the terminal's program: %w", err)
				}
				invoke(func() { end(err) })
				return
			}
		}
	}()
	told := v.grid.config.Input
	v.grid.config.Input = func(b []byte) {
		if told != nil {
			told(b)
		}
		if !over && !in.add(b) {
			ErrorBell(v.grid)
		}
	}
	return func() {
		over = true
		in.close()
		v.grid.config.Input = told
	}
}

// terminalInput is what the program has yet to read.
type terminalInput struct {
	mu     sync.Mutex
	more   *sync.Cond
	held   []byte
	closed bool
}

func newTerminalInput() *terminalInput {
	in := &terminalInput{}
	in.more = sync.NewCond(&in.mu)
	return in
}

// add holds b for the program, reporting false when it reads too little
// of what it has.
func (in *terminalInput) add(b []byte) bool {
	in.mu.Lock()
	defer in.mu.Unlock()
	if len(in.held)+len(b) > terminalUnread {
		return false
	}
	in.held = append(in.held, b...)
	in.more.Signal()
	return true
}

func (in *terminalInput) close() {
	in.mu.Lock()
	defer in.mu.Unlock()
	in.closed = true
	in.more.Signal()
}

// writeTo writes the input to w as it comes, until the input is closed or
// w fails.
func (in *terminalInput) writeTo(w io.Writer) error {
	var out []byte
	for {
		in.mu.Lock()
		for len(in.held) == 0 && !in.closed {
			in.more.Wait()
		}
		if in.closed {
			in.mu.Unlock()
			return nil
		}
		out, in.held = in.held, out[:0]
		in.mu.Unlock()
		if _, err := w.Write(out); err != nil {
			return err
		}
	}
}
