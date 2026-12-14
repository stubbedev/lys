package client

import (
	"testing"

	"github.com/stubbedev/lys/mail/mailapi"
)

func shownAt(id int64) opened { return opened{envelope: mailapi.Envelope{ID: id}} }

func TestTheLastFewDisplaysAreKeptAndTheOldestLeave(t *testing.T) {
	var d displays
	for id := range int64(keptDisplays) {
		d.put(id, shownAt(id))
	}
	if o, ok := d.get(0); !ok || o.envelope.ID != 0 {
		t.Fatal("a kept display was not found")
	}
	d.put(keptDisplays, shownAt(keptDisplays))
	if _, ok := d.get(1); ok {
		t.Fatal("past the limit the least recently shown display is still served")
	}
	for _, id := range []int64{0, 2, keptDisplays} {
		if _, ok := d.get(id); !ok {
			t.Errorf("display %d left", id)
		}
	}
}

func TestShowingAMessageAgainReplacesItsDisplay(t *testing.T) {
	var d displays
	d.put(1, opened{remote: []string{"https://x.example/a.png"}})
	d.put(1, opened{})
	if o, ok := d.get(1); !ok || len(o.remote) != 0 {
		t.Fatalf("message 1 is served as %+v, want the display put last", o)
	}
	if len(d.recent) != 1 {
		t.Errorf("%d displays kept of one message", len(d.recent))
	}
}
