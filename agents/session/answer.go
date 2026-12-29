package session

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/hook"
	"github.com/stubbedev/lys/agents/model"
	"github.com/stubbedev/lys/agents/store"
)

// flushAfter is how long what a model or a tool writes is gathered before it
// is stored and told of.
const flushAfter = 33 * time.Millisecond

// gathered calls flush once a while after something came, however much came.
type gathered struct {
	mu    sync.Mutex
	timer *time.Timer
	flush func()
}

// came says that there is something to flush. The caller holds g.mu, as
// flush will.
func (g *gathered) came() {
	if g.timer == nil {
		g.timer = time.AfterFunc(flushAfter, func() {
			g.mu.Lock()
			defer g.mu.Unlock()
			if g.timer != nil {
				g.now()
			}
		})
	}
}

// now flushes at once. The caller holds g.mu.
func (g *gathered) now() {
	if g.timer != nil {
		g.timer.Stop()
		g.timer = nil
	}
	g.flush()
}

// stream writes an answer into the session as it comes. The message begins
// with its first part, so a request that is refused leaves none.
type stream struct {
	gathered
	t       *turn
	model   agentsapi.ModelRef
	message store.Message
	// lengths are how much text each part has.
	lengths []int
	changes []agentsapi.What
	err     error
}

var _ model.Sink = (*stream)(nil)

func (t *turn) stream(ref agentsapi.ModelRef) *stream {
	s := &stream{t: t, model: ref}
	s.flush = s.write
	return s
}

func (s *stream) begin() {
	if s.message.ID != 0 || s.err != nil {
		return
	}
	m := message(agentsapi.KindAnswer)
	m.Model = s.model
	s.message, s.err = s.t.add(m)
}

// write stores and tells what came. The caller holds s.mu.
func (s *stream) write() {
	if len(s.changes) == 0 || s.err != nil {
		return
	}
	if s.err = s.t.s.deps.Store.Write(context.WithoutCancel(s.t.ctx), s.changes); s.err != nil {
		return
	}
	s.t.mu.Lock()
	for _, c := range s.changes {
		s.t.emit(c)
	}
	s.t.mu.Unlock()
	s.changes = nil
}

func streamed(p agentsapi.Part) int {
	switch p := p.(type) {
	case agentsapi.Text:
		return len(p.Text)
	case agentsapi.Reasoning:
		return len(p.Text)
	case agentsapi.Call:
		return len(p.Args)
	}
	return 0
}

// Set implements model.Sink.
func (s *stream) Set(index int, part agentsapi.Part) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.begin()
	if index == len(s.lengths) {
		s.lengths = append(s.lengths, 0)
	}
	s.lengths[index] = streamed(part)
	s.changes = append(s.changes, agentsapi.PartSet{Message: s.message.ID, Index: index, Part: part})
	s.came()
}

// Grow implements model.Sink.
func (s *stream) Grow(index int, text string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	offset := s.lengths[index]
	s.lengths[index] += len(text)
	if n := len(s.changes); n > 0 {
		if last, ok := s.changes[n-1].(agentsapi.PartGrown); ok && last.Index == index {
			last.Text += text
			s.changes[n-1] = last
			return
		}
	}
	s.changes = append(s.changes, agentsapi.PartGrown{Message: s.message.ID, Index: index, Offset: offset, Text: text})
	s.came()
}

// again drops what came of a request that is made again.
func (s *stream) again() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.message.ID == 0 || len(s.lengths) == 0 {
		return
	}
	s.changes, s.lengths = []agentsapi.What{agentsapi.MessageCleared{Message: s.message.ID}}, nil
	s.now()
}

// whole ends the stream and returns its message with the parts that came.
func (s *stream) whole() (store.Message, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.now()
	if s.err != nil || s.message.ID == 0 {
		return s.message, s.err
	}
	s.t.mu.Lock()
	defer s.t.mu.Unlock()
	messages := s.t.view.Messages
	i := slices.IndexFunc(messages, func(m agentsapi.Message) bool { return m.ID == s.message.ID })
	if i < 0 {
		return s.message, errors.New("the answer is not in the session")
	}
	s.message.Parts = slices.Clone(messages[i].Parts)
	return s.message, nil
}

// told is what is known of a model by now.
func (s *Service) told(ref agentsapi.ModelRef) (model.Info, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	info, ok := s.info[ref]
	return info, ok
}

// open is the client of a model with what the provider tells of it, asked
// once.
func (s *Service) open(ctx context.Context, ref agentsapi.ModelRef) (model.Client, model.Info, error) {
	client, err := s.deps.Models.Open(ref)
	if err != nil {
		return nil, model.Info{}, err
	}
	if info, ok := s.told(ref); ok {
		return client, info, nil
	}
	info, err := client.Info(ctx)
	if refused, ok := errors.AsType[*model.Error](err); ok && refused.Status == http.StatusNotFound {
		s.deps.Logf("agents: the provider of %s tells nothing of it: %v", ref, err)
		info, err = model.Info{}, nil
	}
	if err != nil {
		return nil, info, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.info[ref] = info
	return client, info, nil
}

// answer asks the model for its next answer and stores it, as far as it
// came. It has no id when nothing came of it.
func (t *turn) answer(ctx context.Context) (store.Message, error) {
	session := t.session()
	s := t.stream(session.Model)
	began := t.s.now()
	reply, info, err := t.ask(ctx, session, s)
	if model.TooLarge(err) && s.message.ID == 0 {
		if folded := t.fold(ctx, t.cutAll(), hook.Auto); folded != nil {
			return store.Message{}, errors.Join(err, folded)
		}
		reply, info, err = t.ask(ctx, session, s)
	}
	if err == nil {
		s.mu.Lock()
		s.begin()
		s.mu.Unlock()
	}
	m, writing := s.whole()
	if writing != nil || m.ID == 0 {
		return store.Message{}, errors.Join(err, writing)
	}
	m.Finish = &agentsapi.Finish{Reason: reply.Stop, Usage: reply.Usage, Cost: info.Price.Of(reply.Usage), Took: t.since(began)}
	m.Sent = reply.Sent
	if err == nil && reply.Stop == agentsapi.StopTools && len(m.Calls()) == 0 {
		m.Finish.Reason = agentsapi.StopDone
	}
	if err != nil {
		m.Finish.Reason = agentsapi.StopError
		switch cause := context.Cause(ctx); {
		case errors.Is(cause, errCancelled):
			m.Finish.Reason = agentsapi.StopCancelled
		case cause != nil:
			m.Finish.Reason = agentsapi.StopInterrupted
		}
	}
	return t.finish(m, err)
}

// ask makes the request, again when it failed in a way that passes.
func (t *turn) ask(ctx context.Context, session agentsapi.Session, s *stream) (reply model.Reply, info model.Info, err error) {
	err = model.Retry(ctx, model.DefaultRetries, func() error {
		client, told, err := t.s.open(ctx, session.Model)
		if err != nil {
			return err
		}
		info = told
		if err := t.setWindow(info); err != nil {
			return err
		}
		t.phase(agentsapi.PhaseAnswering, nil)
		reply, err = client.Stream(ctx, t.request(session, info), s)
		return err
	}, func(r agentsapi.Retry) {
		s.again()
		t.phase(agentsapi.PhaseRetrying, &r)
	})
	return reply, info, err
}

// finish stores the end of an answer, with the results of calls that will
// never run.
func (t *turn) finish(m store.Message, failed error) (store.Message, error) {
	ran := m.Finish.Reason == agentsapi.StopTools
	if !ran {
		if err := t.markIncomplete(&m); err != nil {
			return m, errors.Join(failed, err)
		}
	}
	t.mu.Lock()
	next := t.view.Session
	next.Usage, next.Cost = next.Usage.Plus(m.Finish.Usage), next.Cost+m.Finish.Cost
	if used := m.Finish.Usage.Context(); used > 0 {
		next.Context = used
	}
	next.Updated = t.s.now()
	err := t.s.deps.Store.Finish(context.WithoutCancel(t.ctx), next, m)
	if err == nil {
		t.emit(agentsapi.MessageFinished{Message: m.ID, Finish: *m.Finish})
		t.emit(agentsapi.SessionChanged{Session: next})
	}
	t.mu.Unlock()
	if err != nil {
		return m, errors.Join(failed, err)
	}
	t.charge(m.Finish.Usage, m.Finish.Cost)
	i := slices.IndexFunc(t.history, func(h store.Message) bool { return h.ID == m.ID })
	t.history[i] = m
	t.outcome.Usage, t.outcome.Cost = t.outcome.Usage.Plus(m.Finish.Usage), t.outcome.Cost+m.Finish.Cost
	if calls := m.Calls(); !ran && len(calls) > 0 {
		results := make(agentsapi.Parts, len(calls))
		for i, c := range calls {
			results[i] = neverRan(c.ID, m.Finish.Reason)
		}
		if _, err := t.add(message(agentsapi.KindResults, results...)); err != nil {
			return m, errors.Join(failed, err)
		}
		return m, errors.Join(failed, t.s.deps.Store.CloseCalls(context.WithoutCancel(t.ctx), m.ID))
	}
	return m, failed
}

// markIncomplete marks the calls of an answer that did not stop for them.
func (t *turn) markIncomplete(m *store.Message) error {
	var changes []agentsapi.What
	for i, p := range m.Parts {
		if c, ok := p.(agentsapi.Call); ok && !c.Incomplete {
			c.Incomplete = true
			m.Parts[i] = c
			changes = append(changes, agentsapi.PartSet{Message: m.ID, Index: i, Part: c})
		}
	}
	if len(changes) == 0 {
		return nil
	}
	if err := t.s.deps.Store.Write(context.WithoutCancel(t.ctx), changes); err != nil {
		return err
	}
	for _, c := range changes {
		t.tell(c)
	}
	return nil
}
