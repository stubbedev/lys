package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/stubbedev/lys/lib/jsonrpc"
)

// endpointEvent is the first event of a server of the older transport: the
// address that takes the messages.
const endpointEvent = "endpoint"

// broadcast is a server of the older transport, which sends all that it says
// as events of one stream and is told of everything with a POST each.
type broadcast struct {
	*jsonrpc.Conn
	stream *stream
}

func (b broadcast) Close() error {
	b.stream.end()
	<-b.Done()
	defer b.stream.client.CloseIdleConnections()
	return b.stream.body.Close()
}

// stream is the framing of a broadcast.
type stream struct {
	door
	ctx    context.Context
	end    context.CancelFunc
	body   io.Closer
	events events
	to     *url.URL
}

// listen opens the stream of the server behind d and waits until it says where
// it takes messages.
func listen(ctx context.Context, d door, h jsonrpc.Handler) (link, error) {
	s := &stream{door: d}
	s.ctx, s.end = context.WithCancel(context.WithoutCancel(ctx))
	unless := context.AfterFunc(ctx, s.end)
	fail := func(err error) (link, error) {
		s.end()
		if ctx.Err() != nil {
			err = context.Cause(ctx)
		}
		if s.body != nil {
			err = errors.Join(err, s.body.Close())
		}
		return nil, err
	}
	resp, err := s.send(s.ctx, http.MethodGet, s.at, nil, nil) //nolint:bodyclose // the stream closes it
	if err != nil {
		return fail(err)
	}
	s.body, s.events = resp.Body, newEvents(resp.Body)
	if !isStream(resp) {
		return fail(errors.New("the server answers with no stream of events; it may want the type " + string(overHTTP)))
	}
	first, err := s.events.next()
	if err != nil {
		return fail(fmt.Errorf("read where the server takes messages: %w", err))
	}
	if s.to, err = s.endpoint(first); err != nil {
		return fail(err)
	}
	if !unless() {
		return fail(context.Cause(ctx))
	}
	return broadcast{jsonrpc.Open(s.ctx, s, h, cancelled), s}, nil
}

// endpoint is the address that the event e names. One of another host would
// get what is meant for this server alone.
func (s *stream) endpoint(e event) (*url.URL, error) {
	if e.name != endpointEvent {
		return nil, fmt.Errorf("the server begins with the event %q and not with %q", e.name, endpointEvent)
	}
	to, err := s.at.Parse(string(e.data))
	if err != nil {
		return nil, errors.New("the server names no address for messages")
	}
	if !sameOrigin(s.at, to) {
		return nil, fmt.Errorf("the server wants its messages sent to another host, %s", to.Host)
	}
	return to, nil
}

func sameOrigin(a, b *url.URL) bool { return a.Scheme == b.Scheme && a.Host == b.Host && b.User == nil }

// Read implements jsonrpc.Framing.
func (s *stream) Read() ([]byte, error) {
	for {
		e, err := s.events.next()
		if err != nil {
			return nil, err
		}
		if e.name == usualEvent && len(e.data) > 0 {
			return e.data, nil
		}
	}
}

// Write implements jsonrpc.Framing.
func (s *stream) Write(message []byte) error {
	resp, err := s.send(s.ctx, http.MethodPost, s.to, message, nil)
	if _, ok := errors.AsType[*unsigned](err); ok {
		return &jsonrpc.Declined{Err: err}
	}
	if err != nil {
		return err
	}
	return resp.Body.Close()
}
