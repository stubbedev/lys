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
	Kinds wmipc.Kinds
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

// feed is the shared stream. All but changing, which holds back a change of
// the stream's kinds until the one before is answered, is under the
// client's shared.mu.
type feed struct {
	client    *Client
	life      context.Context
	cancel    context.CancelFunc
	opened    chan struct{}
	followers []*Following
	arrival   Arrival

	changing sync.Mutex
	// stream is "" for a stream that carries every event and stays so.
	stream wmipc.StreamID
	// asked is nil from when lys-wm is asked for other kinds until it did.
	asked *wmipc.Kinds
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
		c.shared.feed = &feed{client: c, life: life, cancel: cancel, opened: make(chan struct{})}
		go c.shared.feed.run()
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
		if err = fl.feed.carry(ctx); err == nil && fl.follower.Seed != nil {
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

// carry has lys-wm write the events that the followers of f follow now,
// and no others, to the stream.
func (f *feed) carry(ctx context.Context) error {
	f.changing.Lock()
	defer f.changing.Unlock()
	stream, kinds, changed := f.change()
	if !changed {
		return nil
	}
	err := offer(kinds, func(kinds wmipc.Kinds) error {
		return command(ctx, f.client, wmipc.KindSetWatchKinds, wmipc.SetWatchKindsParams{Stream: stream, Kinds: kinds})
	})
	if errors.Is(err, wmipc.ErrNotFound) || errors.Is(err, wmipc.ErrUnknownRequest) {
		f.changedOn(stream, func() { f.stream = "" })
		return nil
	}
	if err != nil {
		return err
	}
	f.changedOn(stream, func() { f.asked = &kinds })
	return nil
}

func (f *feed) change() (stream wmipc.StreamID, kinds wmipc.Kinds, changed bool) {
	f.client.shared.mu.Lock()
	defer f.client.shared.mu.Unlock()
	if !f.outdated() {
		return "", nil, false
	}
	f.asked = nil
	return f.stream, f.wanted(), true
}

func (f *feed) changedOn(stream wmipc.StreamID, store func()) {
	f.client.shared.mu.Lock()
	defer f.client.shared.mu.Unlock()
	if f.stream == stream {
		store()
	}
}

func (f *feed) outdated() bool {
	return f.stream != "" && (f.asked == nil || !slices.Equal(*f.asked, f.wanted()))
}

func (f *feed) wanted() wmipc.Kinds {
	return wmipc.Union(func(yield func(wmipc.Kinds) bool) {
		for _, fl := range f.followers {
			if !yield(fl.follower.Kinds) {
				return
			}
		}
	})
}

func (f *feed) run() {
	delays := f.client.reopen
	stream, err := f.watch()
	for err == nil {
		heard, lost := f.pump(stream)
		if heard {
			delays = f.client.reopen
		}
		if !errors.Is(lost, errStreamEnded) {
			err = lost
			break
		}
		f.lose()
		stream, delays, err = f.watchAgain(delays, lost)
	}
	f.end(err)
}

// watch opens the stream for the followers there are, and says so.
func (f *feed) watch() (*Stream, error) {
	f.client.shared.mu.Lock()
	kinds := f.wanted()
	f.client.shared.mu.Unlock()
	cn, id, err := f.client.openWatch(f.life, wmipc.WatchParams{Kinds: kinds})
	if err != nil {
		return nil, err
	}
	f.client.shared.mu.Lock()
	defer f.client.shared.mu.Unlock()
	f.stream, f.asked = id, &kinds
	close(f.opened)
	return &Stream{cn: cn}, nil
}

func (f *feed) watchAgain(delays []time.Duration, lost error) (*Stream, []time.Duration, error) {
	err := lost
	for len(delays) > 0 && !answered(err) {
		select {
		case <-f.life.Done():
			return nil, nil, context.Cause(f.life)
		case <-time.After(delays[0]):
		}
		delays = delays[1:]
		var stream *Stream
		if stream, err = f.watch(); err == nil {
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
		if fl.follower.Kinds.Include(kind) {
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

func (f *feed) lose() {
	f.client.shared.mu.Lock()
	defer f.client.shared.mu.Unlock()
	f.opened, f.stream = make(chan struct{}), ""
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
		if f.outdated() {
			go func() { _ = f.carry(f.life) }()
		}
		return
	}
	f.cancel()
	if f.client.shared.feed == f {
		f.client.shared.feed = nil
	}
}
