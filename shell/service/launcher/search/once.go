package search

import (
	"context"
	"slices"
	"sync"
)

// Once is the list root shows for query, but for the rows of the Concealed:
// once every provider has answered, or what there is of it when ctx ends,
// waiting for none that goes on after that. It uses root up.
func Once(ctx context.Context, root *Level, learned *Frecency, query string) []Row {
	e := newEngine()
	e.load = list
	e.learn(learned)
	st := &levelState{level: root}
	st.setQuery(query)
	root.Providers = slices.DeleteFunc(root.Providers, func(p Provider) bool {
		_, concealed := providerAs[Concealed](p)
		return concealed || st.scope != nil && !slices.Contains(st.scope.Providers, p)
	})
	st.corpora = corporaOf(root.Providers)
	ctx, st.cancel = context.WithCancel(ctx)
	defer st.leave()
	var asked sync.WaitGroup
	st.start(ctx, e, &asked)
	e.ask(st, &asked)
	answered := make(chan struct{})
	go func() {
		asked.Wait()
		close(answered)
	}()
	select {
	case <-answered:
	case <-ctx.Done():
	}
	e.fill()
	return e.compute(st, false, nil)
}

// fill gives each corpus the last rows published for it so far.
func (e *Engine) fill() {
	e.mu.Lock()
	published := e.queue
	e.queue = nil
	e.mu.Unlock()
	for i := range published {
		if c := &published[i]; !overtaken(c, published[i+1:]) {
			c.corpus.set(c.entries)
		}
	}
}
