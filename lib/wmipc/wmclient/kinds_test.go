package wmclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wmipc"
)

const noKinds = `{"version":2,"error":{"code":"invalid","message":"bad request: watch: the params: unknown field \"kinds\""}}`

const streamID = "the-stream"

// server is an lys-wm whose streams have an ID. It records what they are asked
// to carry, "all" for every event, and answers a change with refusal when
// that is set.
type server struct {
	streams chan *peer

	mu      sync.Mutex
	carried []string
	refusal string
}

func (s *server) asked() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.carried)
}

func (s *server) refuse(answer string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refusal = answer
}

func (s *server) take(p *peer) {
	var req wmipc.Request[wmipc.SetWatchKindsParams]
	if err := json.Unmarshal([]byte(p.read()), &req); err != nil {
		p.t.Errorf("read the request: %v", err)
		return
	}
	s.mu.Lock()
	kinds := "all"
	if len(req.Params.Kinds) > 0 {
		kinds = fmt.Sprint(req.Params.Kinds)
	}
	s.carried = append(s.carried, kinds)
	answer := s.refusal
	s.mu.Unlock()
	if req.Request == wmipc.KindSetWatchKinds {
		if req.Params.Stream != streamID {
			p.t.Errorf("changes the stream %q", req.Params.Stream)
		}
		if answer == "" {
			answer = acknowledged
		}
		p.send(answer)
		return
	}
	p.send(`{"version":2,"result":{"stream":"` + streamID + `"}}`)
	s.streams <- p
	<-waitClosed(p)
}

func serve(t *testing.T) (*Client, *server) {
	t.Helper()
	s := &server{streams: make(chan *peer, 8)}
	return listen(t, s.take), s
}

func asks(t *testing.T, s *server, want ...string) {
	t.Helper()
	waittest.Until(t, func() bool { return len(s.asked()) >= len(want) }, fmt.Sprintf("the requests %q", want))
	if got := s.asked(); !slices.Equal(got, want) {
		t.Fatalf("asked for %q, want %q", got, want)
	}
}

func TestTheStreamCarriesWhatItsFollowersFollow(t *testing.T) {
	c, s := serve(t)
	_, first := follow(t, c, nil, wmipc.EventTitle)
	p := waittest.For(t, s.streams, "the stream")
	seeded := false
	_, second := follow(t, c, func(context.Context) (func(), error) {
		asks(t, s, "[title]", "[rect title]")
		p.send(`{"event":"rect","window":7,"output":"DP-1","rect":{}}`)
		return func() { seeded = true }, nil
	}, wmipc.EventRect)
	if !seeded {
		t.Error("the follower of a new event was not seeded")
	}
	waittest.For(t, second.events, "the event of the new kind, sent during the seed")
	covered, _ := follow(t, c, nil, wmipc.EventTitle)
	covered.Close()
	every, _ := follow(t, c, nil)
	asks(t, s, "[title]", "[rect title]", "all")
	every.Close()
	asks(t, s, "[title]", "[rect title]", "all", "[rect title]")
	p.send(title)
	waittest.For(t, first.events, "an event after the changes")
	if len(first.reopened)+len(second.reopened) != 0 || len(s.streams) != 0 {
		t.Errorf("a change of the events opened %d streams, and told %d followers so", len(s.streams), len(first.reopened)+len(second.reopened))
	}
}

func TestAStreamThatCannotBeChangedCarriesEveryEvent(t *testing.T) {
	refused := func(code wmipc.ErrorCode) string {
		return fmt.Sprintf(`{"version":2,"error":{"code":%q,"message":"no"}}`, code)
	}
	for _, code := range []wmipc.ErrorCode{wmipc.CodeNotFound, wmipc.CodeUnknownRequest} {
		c, s := serve(t)
		follow(t, c, nil, wmipc.EventTitle)
		p := waittest.For(t, s.streams, "the stream")
		s.refuse(refused(code))
		_, h := follow(t, c, nil, wmipc.EventFocus)
		_, late := follow(t, c, nil, wmipc.EventRect)
		p.send(`{"event":"focus","window":null}`, `{"event":"rect","window":7,"output":"","rect":{}}`)
		waittest.For(t, h.events, "the focus")
		waittest.For(t, late.events, "the rect")
		asks(t, s, "[title]", "[focus title]")
	}

	c, s := serve(t)
	follow(t, c, nil, wmipc.EventTitle)
	s.refuse(refused(wmipc.CodeRefused))
	if _, err := c.Follow(t.Context(), Follower{Kinds: wmipc.Kinds{wmipc.EventFocus}, Take: func(*Arrival) error { return nil }}); !errors.Is(err, wmipc.ErrRefused) {
		t.Errorf("a follower whose events are refused: %v", err)
	}
	s.refuse("")
	follow(t, c, nil, wmipc.EventTitle)
	if got := s.asked(); got[len(got)-1] != "[title]" {
		t.Errorf("after a refused change it asked for %q, want the last to be what is followed", got)
	}
}

func TestFollowersOfAnLysWMWithoutKindsShareItsStreamOfEveryEvent(t *testing.T) {
	c, s := serveStreams(t, func(stream int) string {
		if stream == 0 {
			return noKinds
		}
		return acknowledged
	})
	first, one := follow(t, c, nil, wmipc.EventTitle)
	waittest.For(t, s.opened, "the refused stream")
	p := waittest.For(t, s.opened, "the stream")
	_, two := follow(t, c, nil, wmipc.EventFocus)
	p.send(title, `{"event":"focus","window":null}`)
	waittest.For(t, one.events, "the title")
	waittest.For(t, two.events, "the focus")
	first.Close()
	if len(s.opened) != 0 {
		t.Errorf("%d more requests, want none for a stream that carries every event", len(s.opened))
	}
}
