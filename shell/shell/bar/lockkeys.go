package bar

import (
	"context"

	"github.com/stubbedev/lys/desktop/compositor"
	"github.com/stubbedev/lys/desktop/service/lyswm"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
	"github.com/stubbedev/lys/shell/service/keytoggles"
	"github.com/stubbedev/lys/shell/shell/osd"
)

func lockKeySource(kind compositor.Kind, wm *wmclient.Client) osd.LockKeys {
	if kind == compositor.LysWM {
		return func(fn func(keytoggles.Event)) (func(), error) { return lysWMLockKeys(wm, fn) }
	}
	return evdevLockKeys
}

func evdevLockKeys(fn func(keytoggles.Event)) (func(), error) {
	return keytoggles.Watch(fn), nil
}

func lysWMLockKeys(wm *wmclient.Client, fn func(keytoggles.Event)) (func(), error) {
	w, err := lyswm.WatchState(context.Background(), wm, lyswm.LocksState)
	if err != nil {
		return nil, err
	}
	last := w.Value()
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range w.Ticks() {
			next := w.Value()
			for _, e := range lockChanges(last, next) {
				fn(e)
			}
			last = next
		}
	}()
	return func() {
		w.Close()
		<-done
	}, nil
}

func lockChanges(prev, next wmipc.Locks) []keytoggles.Event {
	var events []keytoggles.Event
	for _, k := range []struct {
		key        keytoggles.Key
		prev, next bool
	}{
		{keytoggles.CapsLock, prev.Caps, next.Caps},
		{keytoggles.NumLock, prev.Num, next.Num},
		{keytoggles.ScrollLock, prev.Scroll, next.Scroll},
	} {
		if k.prev != k.next {
			events = append(events, keytoggles.Event{Key: k.key, Active: k.next})
		}
	}
	return events
}
