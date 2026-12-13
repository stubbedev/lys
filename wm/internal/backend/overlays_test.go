package backend

import (
	"slices"
	"testing"
)

type overlayLog []string

func (l *overlayLog) release(name *string) error {
	*l = append(*l, *name)
	return nil
}

func TestAnOverlayFlightReleasesEachBufferOnceWhenNothingShowsItAnyMore(t *testing.T) {
	a, b, c := new("a"), new("b"), new("c")
	var f OverlayFlight[*string]
	var log overlayLog
	f.Next[0] = a
	f.Queued, f.Next = f.Next, OverlayLayers[*string]{b}
	if err := f.DropUnsent(log.release); err != nil || !slices.Equal(log, overlayLog{"b"}) || f.Next != f.Shown {
		t.Fatalf("dropping the unsent b released %v (%v), next %v", log, err, f.Next)
	}
	log = nil
	f.Next = f.Queued
	if err := f.DropUnsent(log.release); err != nil || len(log) != 0 {
		t.Fatalf("dropping a next layer that is queued released %v (%v), want nothing", log, err)
	}
	if err := f.Flipped(log.release); err != nil || len(log) != 0 || f.Shown[0] != a {
		t.Fatalf("flipping a onto an empty plane released %v (%v), shows %v", log, err, f.Shown)
	}
	f.Queued = OverlayLayers[*string]{a, c}
	if err := f.Flipped(log.release); err != nil || len(log) != 0 {
		t.Fatalf("flipping a plane that keeps a released %v (%v), want nothing", log, err)
	}
	f.Queued = OverlayLayers[*string]{b, c}
	if err := f.Flipped(log.release); err != nil || !slices.Equal(log, overlayLog{"a"}) {
		t.Fatalf("flipping b over a released %v (%v), want a", log, err)
	}
	log = nil
	f.Queued = OverlayLayers[*string]{b, a}
	if err := f.DropSent(log.release); err != nil || !slices.Equal(log, overlayLog{"b", "c", "a"}) || f != (OverlayFlight[*string]{}) {
		t.Fatalf("dropping shown b, c and queued a released %v (%v), left %+v", log, err, f)
	}
}
