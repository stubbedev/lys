package jsonrpc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"sync"
)

// Handler answers what the other side asks.
type Handler interface {
	// Request answers a request. An *Error is sent as it is.
	Request(ctx context.Context, method string, params json.RawMessage) (any, error)
	// Notified hears a notification. They come one at a time, in order.
	Notified(method string, params json.RawMessage)
}

// Cancel is how a protocol says that nobody waits for the request id any
// more.
type Cancel func(id int64) (method string, params any)

// maxAsked is how many requests of the other side are answered at once.
const maxAsked = 8

// ErrClosed is a connection that has ended.
var ErrClosed = errors.New("the connection has ended")

// Declined wraps why a Framing did not write a message, but takes the next ones:
// the connection goes on.
type Declined struct{ Err error }

func (d *Declined) Error() string { return d.Err.Error() }

// Unwrap is why it was not written.
func (d *Declined) Unwrap() error { return d.Err }

// Conn is a connection over which both sides ask.
type Conn struct {
	framing Framing
	handler Handler
	cancel  Cancel
	ctx     context.Context
	end     context.CancelCauseFunc
	slots   chan struct{}

	mu      sync.Mutex
	last    int64
	waiting map[int64]chan Message
}

// Open begins to read what comes over f until it ends or ctx does. Whoever
// opened f closes it.
func Open(ctx context.Context, f Framing, h Handler, cancel Cancel) *Conn {
	c := &Conn{framing: f, handler: h, cancel: cancel, slots: make(chan struct{}, maxAsked), waiting: map[int64]chan Message{}}
	c.ctx, c.end = context.WithCancelCause(ctx)
	go c.read()
	return c
}

// Done is closed once the connection has ended, and Err then says why.
func (c *Conn) Done() <-chan struct{} { return c.ctx.Done() }

// Err is why the connection ended, nil while it has not.
func (c *Conn) Err() error { return context.Cause(c.ctx) }

func (c *Conn) read() {
	for {
		data, err := c.framing.Read()
		if err != nil {
			if errors.Is(err, io.EOF) {
				err = ErrClosed
			}
			c.end(err)
			return
		}
		var m Message
		if err := json.Unmarshal(data, &m); err != nil {
			c.end(fmt.Errorf("read a message: %w", err))
			return
		}
		switch {
		case m.Method == "":
			c.answered(m)
		case m.ID == nil:
			c.handler.Notified(m.Method, m.Params)
		default:
			select {
			case c.slots <- struct{}{}:
				go c.asked(m)
			case <-c.ctx.Done():
				return
			}
		}
	}
}

func (c *Conn) answered(m Message) {
	id, err := strconv.ParseInt(string(m.ID), 10, 64)
	if err != nil {
		return
	}
	c.mu.Lock()
	waits, ok := c.waiting[id]
	delete(c.waiting, id)
	c.mu.Unlock()
	if ok {
		waits <- m
	}
}

func (c *Conn) asked(m Message) {
	defer func() { <-c.slots }()
	if err := c.send(*Answer(c.ctx, c.handler, m)); err != nil {
		c.end(ended(err))
	}
}

// Answer is what h answers to the request m.
func Answer(ctx context.Context, h Handler, m Message) *Message {
	answer := &Message{JSONRPC: Version, ID: m.ID}
	result, err := h.Request(ctx, m.Method, m.Params)
	if err == nil {
		answer.Result, err = json.Marshal(result)
	}
	if err != nil {
		refused, ok := errors.AsType[*Error](err)
		if !ok {
			refused = &Error{Code: CodeInternalError, Message: err.Error()}
		}
		answer.Result, answer.Error = nil, refused
	}
	return answer
}

// ended is why a connection ended that did not take a message, for all but who
// sent it: theirs may have been taken.
func ended(err error) error { return fmt.Errorf("%w: %s", ErrClosed, err.Error()) }

// send writes m. A connection that takes no message is to end, unless it
// Declined this one.
func (c *Conn) send(m Message) error {
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if err := c.framing.Write(data); err != nil {
		return fmt.Errorf("send %s: %w", m.Method, err)
	}
	return nil
}

// sent sends m, and waits no longer than ctx for the other side to take it.
func (c *Conn) sent(ctx context.Context, m Message) error {
	if err := c.Err(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() {
		err := c.send(m)
		done <- err
		if _, declined := errors.AsType[*Declined](err); err != nil && !declined {
			c.end(ended(err))
		}
	}()
	select {
	case err := <-done:
		return err
	case <-c.ctx.Done():
		select {
		case err := <-done:
			if err != nil {
				return err
			}
		default:
		}
		return c.Err()
	case <-ctx.Done():
		return context.Cause(ctx)
	}
}

// Notify tells the other side something.
func (c *Conn) Notify(ctx context.Context, method string, params any) error {
	data, err := json.Marshal(params)
	if err == nil {
		err = c.sent(ctx, Message{JSONRPC: Version, Method: method, Params: data})
	}
	if err != nil {
		return fmt.Errorf("%s: %w", method, err)
	}
	return nil
}

// Call asks the other side and reads its answer into result, unless that is
// nil. An *Error is a refusal of the other side.
func (c *Conn) Call(ctx context.Context, method string, params, result any) error {
	if err := c.call(ctx, method, params, result); err != nil {
		return fmt.Errorf("%s: %w", method, err)
	}
	return nil
}

func (c *Conn) call(ctx context.Context, method string, params, result any) error {
	data, err := json.Marshal(params)
	if err != nil {
		return err
	}
	waits := make(chan Message, 1)
	c.mu.Lock()
	c.last++
	id := c.last
	c.waiting[id] = waits
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		delete(c.waiting, id)
	}()
	if err := c.sent(ctx, Message{JSONRPC: Version, ID: strconv.AppendInt(nil, id, 10), Method: method, Params: data}); err != nil {
		return err
	}
	select {
	case m := <-waits:
		return m.Into(result)
	case <-c.ctx.Done():
		return c.Err()
	case <-ctx.Done():
		go c.givenUp(id)
		return context.Cause(ctx)
	}
}

// givenUp tells the other side that nobody waits for the answer to id. That
// it could not be told changes nothing for the caller.
func (c *Conn) givenUp(id int64) {
	method, params := c.cancel(id)
	_ = c.Notify(c.ctx, method, params)
}
