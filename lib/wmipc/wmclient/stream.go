package wmclient

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/stubbedev/lys/lib/wmipc"
)

var errStreamEnded = errors.New("the event stream ended")

// Stream is a watch of lys-wm's events. One goroutine reads it, and any
// may close it.
type Stream struct {
	cn    *conn
	kinds wmipc.Kinds
}

// Watch follows the events of the given kinds from now on, or every
// event when none is given, until ctx is done or the stream is closed.
func (c *Client) Watch(ctx context.Context, kinds ...wmipc.EventKind) (*Stream, error) {
	return c.watch(ctx, wmipc.WatchParams{Kinds: kinds})
}

// WatchSnapshot is Watch with the events that build the state of now
// ahead of those that change it.
func (c *Client) WatchSnapshot(ctx context.Context, kinds ...wmipc.EventKind) (*Stream, error) {
	return c.watch(ctx, wmipc.WatchParams{Snapshot: true, Kinds: kinds})
}

func (c *Client) watch(ctx context.Context, params wmipc.WatchParams) (*Stream, error) {
	kinds := slices.Clone(params.Kinds)
	cn, _, err := c.openWatch(ctx, params)
	if err != nil {
		return nil, err
	}
	return &Stream{cn: cn, kinds: kinds}, nil
}

// openWatch opens a watch stream. Its ID is "" where lys-wm cannot change
// what the stream carries, which then is every event.
func (c *Client) openWatch(ctx context.Context, params wmipc.WatchParams) (*conn, wmipc.StreamID, error) {
	var (
		cn     *conn
		result *wmipc.WatchResult
	)
	if err := offer(params.Kinds, func(kinds wmipc.Kinds) (err error) {
		params.Kinds = kinds
		cn, result, err = stream[wmipc.WatchResult](ctx, c, wmipc.Request[wmipc.WatchParams]{Request: wmipc.KindWatch, Params: params})
		return err
	}); err != nil {
		return nil, "", about(wmipc.KindWatch, err)
	}
	if result == nil {
		return cn, "", nil
	}
	return cn, result.Stream, nil
}

// offer asks for a stream of kinds, and once more for one of every event
// where lys-wm refuses to read that: an older one takes no kinds, or does
// not have one of them.
func offer(kinds wmipc.Kinds, ask func(wmipc.Kinds) error) error {
	err := ask(kinds)
	if len(kinds) > 0 && errors.Is(err, wmipc.ErrInvalid) {
		return ask(nil)
	}
	return err
}

func unread(err error) error { return fmt.Errorf("lys-wm: read the event stream: %w", err) }

func decodeEvent(kind wmipc.EventKind, line []byte) (wmipc.Event, bool, error) {
	e, known, err := wmipc.DecodeEvent(kind, line)
	if err != nil {
		return nil, known, unread(err)
	}
	return e, known, nil
}

func (s *Stream) next() (wmipc.EventKind, []byte, error) {
	for {
		line, err := s.cn.readLine()
		if err != nil {
			return "", nil, fmt.Errorf("lys-wm: %w: %w", errStreamEnded, err)
		}
		kind, err := wmipc.EventKindOf(line)
		if err != nil {
			return "", nil, unread(err)
		}
		if s.kinds.Include(kind) {
			return kind, line, nil
		}
	}
}

// Next waits for the next event the stream follows. An event of a kind
// wmipc does not declare is left out.
func (s *Stream) Next() (wmipc.Event, error) {
	for {
		kind, line, err := s.next()
		if err != nil {
			return nil, err
		}
		e, known, err := decodeEvent(kind, line)
		if err != nil {
			return nil, err
		}
		if known {
			return e, nil
		}
	}
}

// NextLine waits for the next event the stream follows and is its line
// as lys-wm sent it, newline included, valid until the next read.
func (s *Stream) NextLine() ([]byte, error) {
	_, line, err := s.next()
	return line, err
}

// Close ends the stream; a read that waits fails.
func (s *Stream) Close() error { return s.cn.close() }
