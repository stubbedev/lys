package wmclient

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"slices"
	"sync"
	"time"

	"github.com/stubbedev/lys/lib/wmipc"
)

const followBacklog = 4096

var reopenDelays = []time.Duration{
	50 * time.Millisecond, 100 * time.Millisecond, 200 * time.Millisecond, 400 * time.Millisecond, 800 * time.Millisecond, 1600 * time.Millisecond,
}

var errBehind = errors.New("more events came than are kept until lys-wm answers with the state they change")

// Arrival is one event as it reaches the followers of its kind, valid
// until Take returns.
type Arrival struct {
	kind  wmipc.EventKind
	line  []byte
	event wmipc.Event
	err   error
}

// Event is the event, decoded when the first follower asks for it.
func (a *Arrival) Event() (wmipc.Event, error) {
	if a.event == nil && a.err == nil {
		var known bool
		a.event, known, a.err = decodeEvent(a.kind, a.line)
		if a.err == nil && !known {
			a.err = fmt.Errorf("lys-wm: this program does not know the event %q", a.kind)
		}
	}
	return a.event, a.err
}

func (a *Arrival) kept() Arrival {
	kept := *a
	kept.line = bytes.Clone(a.line)
	return kept
}

// Follower is one party to the watch stream the followers of a client
// share. All but Seed run one at a time between the stream's events, so
// they neither wait nor call the client.
type Follower struct {
	// Kinds are the events Take is handed, every one when there are none.
	Kinds []wmipc.EventKind
	// Seed asks lys-wm for the state the events change, once the stream is
	// open and again whenever it was opened anew; apply stores the answer,
	// before Take has any event that came since the stream opened.
	// Optional.
	Seed func(ctx context.Context) (apply func(), err error)
	// Take has each event. An error ends this follower and no other.
	Take func(*Arrival) error
	// Reopened says the stream was opened anew, after apply: events may
	// have been missed in between.
	Reopened func()
	// Ended says why there are no more events, once. A Follow that fails
	// does not call it.
	Ended func(error)
}

func (f *Follower) follows(kind wmipc.EventKind) bool { return follows(f.Kinds, kind) }

// Following is a Follower that has joined the stream.
type Following struct {
	follower Follower
	feed     *feed
	release  func() bool
	reseed   func()
	started  bool
	settled  bool
	held     []Arrival
	over     bool
	why      error
}

type feed struct {
	client    *Client
	cancel    context.CancelFunc
	opened    chan struct{}
	followers []*Following
	arrival   Arrival
}

type shared struct {
	mu   sync.Mutex
	feed *feed
}

// Follow joins f to the one watch stream every follower of c shares,
// which is open while there is a follower, until ctx is done, Close or
// the end of the stream. A stream lys-wm ends is opened anew, for a few
// seconds, before its followers end with it.
func (c *Client) Follow(ctx context.Context, f Follower) (*Following, error) {
	fl := &Following{follower: f}
	fl.reseed = func() {
		if err := c.settle(ctx, fl); err != nil {
			c.end(fl, err)
		}
	}
	c.join(ctx, fl)
	if err := c.settle(ctx, fl); err != nil {
		c.end(fl, err)
		return nil, err
	}
	return fl, nil
}

// Close ends the following, and the stream with the last one.
func (fl *Following) Close() { fl.feed.client.end(fl, net.ErrClosed) }

func (c *Client) join(ctx context.Context, fl *Following) {
	c.shared.mu.Lock()
	defer c.shared.mu.Unlock()
	if c.shared.feed == nil {
		life, cancel := context.WithCancel(context.Background())
		c.shared.feed = &feed{client: c, cancel: cancel, opened: make(chan struct{})}
		go c.shared.feed.run(life)
	}
	fl.release = context.AfterFunc(ctx, func() { c.end(fl, context.Cause(ctx)) })
	fl.feed = c.shared.feed
	fl.feed.followers = append(fl.feed.followers, fl)
}

func (c *Client) end(fl *Following, why error) {
	c.shared.mu.Lock()
	defer c.shared.mu.Unlock()
	fl.end(why)
}

func (fl *Following) end(why error) {
	if fl.over {
		return
	}
	fl.over, fl.why, fl.held = true, why, nil
	fl.release()
	fl.feed.leave(fl)
	if fl.started {
		fl.follower.Ended(why)
	}
}

func (c *Client) settle(ctx context.Context, fl *Following) error {
	for {
		opened, err := c.opening(fl)
		if err != nil {
			return err
		}
		select {
		case <-opened:
		case <-ctx.Done():
			return about(wmipc.KindWatch, context.Cause(ctx))
		}
		apply := func() {}
		if fl.follower.Seed != nil {
			apply, err = fl.follower.Seed(ctx)
		}
		if settled, err := c.settleOn(fl, opened, apply, err); settled || err != nil {
			return err
		}
	}
}

func (c *Client) opening(fl *Following) (<-chan struct{}, error) {
	c.shared.mu.Lock()
	defer c.shared.mu.Unlock()
	if fl.over {
		return nil, fl.why
	}
	return fl.feed.opened, nil
}

func (c *Client) settleOn(fl *Following, opened <-chan struct{}, apply func(), seedErr error) (settled bool, err error) {
	c.shared.mu.Lock()
	defer c.shared.mu.Unlock()
	if fl.over {
		return false, fl.why
	}
	if fl.feed.opened != opened {
		return false, nil
	}
	if seedErr != nil {
		return false, about(wmipc.KindWatch, seedErr)
	}
	apply()
	for i := range fl.held {
		if err := fl.follower.Take(&fl.held[i]); err != nil {
			return false, err
		}
	}
	fl.held, fl.settled = nil, true
	if fl.started {
		fl.follower.Reopened()
	}
	fl.started = true
	return true, nil
}

func (f *feed) run(ctx context.Context) {
	delays := f.client.reopen
	stream, err := f.client.Watch(ctx)
	for err == nil {
		f.open()
		heard, lost := f.pump(stream)
		if heard {
			delays = f.client.reopen
		}
		if !errors.Is(lost, errStreamEnded) {
			err = lost
			break
		}
		f.lose()
		stream, delays, err = f.client.watchAgain(ctx, delays, lost)
	}
	f.end(err)
}

func (c *Client) watchAgain(ctx context.Context, delays []time.Duration, lost error) (*Stream, []time.Duration, error) {
	err := lost
	for len(delays) > 0 && !answered(err) {
		select {
		case <-ctx.Done():
			return nil, nil, context.Cause(ctx)
		case <-time.After(delays[0]):
		}
		delays = delays[1:]
		var stream *Stream
		if stream, err = c.Watch(ctx); err == nil {
			return stream, delays, nil
		}
	}
	return nil, nil, err
}

func answered(err error) bool {
	_, refused := errors.AsType[*wmipc.Error](err)
	_, other := errors.AsType[*VersionError](err)
	return refused || other
}

func (f *feed) pump(stream *Stream) (heard bool, err error) {
	defer func() { err = errors.Join(err, stream.Close()) }()
	for {
		kind, line, err := stream.next()
		if err != nil {
			return heard, err
		}
		heard = true
		f.deliver(kind, line)
	}
}

func (f *feed) deliver(kind wmipc.EventKind, line []byte) {
	f.client.shared.mu.Lock()
	defer f.client.shared.mu.Unlock()
	f.arrival = Arrival{kind: kind, line: line}
	for _, fl := range slices.Backward(f.followers) {
		if fl.follower.follows(kind) {
			if err := fl.take(&f.arrival); err != nil {
				fl.end(err)
			}
		}
	}
}

func (fl *Following) take(a *Arrival) error {
	if fl.settled {
		return fl.follower.Take(a)
	}
	if len(fl.held) == followBacklog {
		return about(wmipc.KindWatch, errBehind)
	}
	fl.held = append(fl.held, a.kept())
	return nil
}

func (f *feed) open() {
	f.client.shared.mu.Lock()
	defer f.client.shared.mu.Unlock()
	close(f.opened)
}

func (f *feed) lose() {
	f.client.shared.mu.Lock()
	defer f.client.shared.mu.Unlock()
	f.opened = make(chan struct{})
	for _, fl := range f.followers {
		fl.held = nil
		if fl.settled {
			fl.settled = false
			go fl.reseed()
		}
	}
}

func (f *feed) end(why error) {
	f.client.shared.mu.Lock()
	defer f.client.shared.mu.Unlock()
	for _, fl := range slices.Backward(f.followers) {
		fl.end(why)
	}
	select {
	case <-f.opened:
	default:
		close(f.opened)
	}
}

func (f *feed) leave(fl *Following) {
	i := slices.Index(f.followers, fl)
	f.followers = slices.Delete(f.followers, i, i+1)
	if len(f.followers) > 0 {
		return
	}
	f.cancel()
	if f.client.shared.feed == f {
		f.client.shared.feed = nil
	}
}
