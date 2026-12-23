package wm

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"iter"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/wmipc"
)

// Event is an event of lys-wm, in JSON as lys-wm writes it.
type Event struct{ wmipc.Event }

// MarshalJSON is the event's line on the wire.
func (e Event) MarshalJSON() ([]byte, error) {
	line, err := wmipc.AppendEvent(nil, e.Event)
	return bytes.TrimSpace(line), err
}

func (e Event) view() op.Document {
	fields, err := json.Marshal(e.Event)
	if err != nil {
		return op.Answer(op.Text(wmipc.KindOf(e.Event)), op.Text(err.Error()).In(op.Bad))
	}
	return op.Answer(op.Text(wmipc.KindOf(e.Event)), op.Text(string(fields)).In(op.Muted))
}

// kind is a kind of event.
type kind wmipc.EventKind

func (kind) Values() []string {
	kinds := wmipc.EventKinds()
	values := make([]string, len(kinds))
	for i, k := range kinds {
		values[i] = string(k)
	}
	return values
}

type watchParams struct {
	Events   []kind
	Snapshot bool
}

func watch(on op.Service[compositor]) op.Operation {
	return op.Watch(on, op.WatchSpec[compositor, watchParams, Event]{
		Verb:    "watch",
		Summary: "Print what happens until lys-wm exits",
		Help:    "https://stubbedev.github.io/lys/wm/ipc describes the events.",
		Examples: []op.Example{
			{Args: "--json", Does: "print every event, one JSON object on a line"},
			{Args: "submap --snapshot", Does: "print the submap now and whenever it changes"},
		},
		Params: func(p *watchParams) []op.Param {
			return []op.Param{
				op.OptionalArg("event", &p.Events, "The events to print, every one when left out"),
				op.Flag("snapshot", &p.Snapshot, "Print the events that build the current state first").Short('s'),
			}
		},
		Run:  follow,
		View: Event.view,
	})
}

func follow(ctx context.Context, s compositor, p watchParams) iter.Seq2[Event, error] {
	kinds := make([]wmipc.EventKind, len(p.Events))
	for i, k := range p.Events {
		kinds[i] = wmipc.EventKind(k)
	}
	source := s.Changes
	if p.Snapshot {
		source = s.State
	}
	return func(yield func(Event, error) bool) {
		for event, err := range source(ctx, kinds) {
			if !yield(Event{Event: event}, err) {
				return
			}
		}
	}
}
