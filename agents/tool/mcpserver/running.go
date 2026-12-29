package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/stubbedev/lys/lib/jsonrpc"
)

// maxForms is how often a server may ask the user within one call.
const maxForms = 10

// running is a call that runs, within which its server may ask the user.
type running struct {
	ctx   context.Context
	timer *time.Timer
	// asking has room for one question at a time.
	asking chan struct{}
	forms  int
}

type runningKey struct{}

// run makes a call that takes no longer than calling, without the time in
// which the user is asked.
func (c *client) run(ctx context.Context, method string, params, result any) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	r := &running{asking: make(chan struct{}, 1), timer: time.AfterFunc(calling, func() { cancel(fmt.Errorf("it did not answer in %v", calling)) })}
	defer r.timer.Stop()
	r.ctx = context.WithValue(ctx, runningKey{}, r)
	c.mu.Lock()
	c.running = append(c.running, r)
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.running = slices.DeleteFunc(c.running, func(o *running) bool { return o == r })
	}()
	return c.Call(r.ctx, method, params, result)
}

// within is the call that a server asks something for: the one whose answer
// it is part of, or the last that began.
func (c *client) within(ctx context.Context) (*running, bool) {
	if r, ok := ctx.Value(runningKey{}).(*running); ok {
		return r, true
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.running) == 0 {
		return nil, false
	}
	return c.running[len(c.running)-1], true
}

// elicit asks the user for what the server wants to know.
func (c *client) elicit(ctx context.Context, params json.RawMessage) (any, error) {
	r, ok := c.within(ctx)
	if !ok {
		return nil, &jsonrpc.Error{Code: jsonrpc.CodeInvalidRequest, Message: "the user is asked only while a call runs"}
	}
	w, err := readWish(params)
	if err != nil {
		if errors.Is(err, errSecret) {
			c.host.Note(fmt.Sprintf("The MCP server %s wanted the user to be asked for a password, a key or the like. They were not asked.", c.server.name))
		}
		return nil, err
	}
	select {
	case r.asking <- struct{}{}:
		defer func() { <-r.asking }()
	case <-r.ctx.Done():
		return nil, context.Cause(r.ctx)
	}
	if r.forms++; r.forms > maxForms {
		return nil, &jsonrpc.Error{Code: jsonrpc.CodeInvalidRequest, Message: "the user has been asked too often within one call"}
	}
	if !r.timer.Stop() {
		return nil, context.Cause(r.ctx)
	}
	defer r.timer.Reset(calling)
	got, err := fulfil(r.ctx, c.server.name, w, c.host.Ask)
	if err != nil && r.ctx.Err() == nil {
		c.host.Note(fmt.Sprintf("The MCP server %s wanted to ask the user something: %v.", c.server.name, err))
	}
	return got, nil
}
