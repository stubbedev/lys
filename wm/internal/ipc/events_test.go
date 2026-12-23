package ipc

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/wmipc"
)

func TestLayersGroupsAndFloatingAreEvents(t *testing.T) {
	bar := wmipc.Layer{ID: 1, Namespace: "bar", Layer: wmipc.LayerTop, Output: "DP-1", Keyboard: wmipc.KeyboardNone}
	wall := wmipc.Layer{ID: 2, Namespace: "wallpaper", Layer: wmipc.LayerBackground, Output: "DP-1"}
	tabs := &wmipc.Group{ID: 5, Layout: "tab", Index: 0}
	a := wmipc.WindowDetails{ID: 1, Group: &wmipc.Group{ID: 4, Layout: "h"}}
	prev := WatchState{Layers: []wmipc.Layer{bar}, Windows: []wmipc.WindowDetails{a}}
	a2 := a
	a2.Group, a2.Floating = tabs, true
	next := WatchState{Layers: []wmipc.Layer{wall}, Windows: []wmipc.WindowDetails{a2}}
	want := []string{
		`{"event":"mode","window":1,"floating":true,"fullscreen":false,"maximized":false,"client_fullscreen":false}`,
		`{"event":"group","window":1,"group":{"id":5,"layout":"tab","index":0}}`,
		`{"event":"layer","change":"close","id":1,"namespace":"bar","output":"DP-1","layer":"top"}`,
		`{"event":"layer","change":"open","id":2,"namespace":"wallpaper","output":"DP-1","layer":"background"}`,
	}
	if got := names(diff(prev, next)); !slices.Equal(got, want) {
		t.Fatalf("diff\n got %s\nwant %s", strings.Join(got, "\n     "), strings.Join(want, "\n     "))
	}
	a3 := a2
	a3.Group = nil
	if got := names(diff(next, WatchState{Layers: []wmipc.Layer{wall}, Windows: []wmipc.WindowDetails{a3}})); !slices.Equal(got, []string{`{"event":"group","window":1,"group":null}`}) {
		t.Fatalf("leaving the group: %v", got)
	}
}

func TestFallingAsleepAndWakingAreEvents(t *testing.T) {
	awake := wmipc.WindowDetails{ID: 4}
	sleeping := awake
	sleeping.Asleep = true
	for _, c := range []struct {
		from, to wmipc.WindowDetails
		want     []string
	}{
		{awake, sleeping, []string{`{"event":"asleep","window":4,"asleep":true}`}},
		{sleeping, awake, []string{`{"event":"asleep","window":4,"asleep":false}`}},
		{sleeping, sleeping, nil},
	} {
		if got := names(diff(WatchState{Windows: []wmipc.WindowDetails{c.from}}, WatchState{Windows: []wmipc.WindowDetails{c.to}})); !slices.Equal(got, c.want) {
			t.Fatalf("asleep %v to %v: %v, want %v", c.from.Asleep, c.to.Asleep, got, c.want)
		}
	}
}
