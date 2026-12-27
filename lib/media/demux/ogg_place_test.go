package demux

import (
	"slices"
	"testing"
)

// The packets of a page end where it says, and those of the last page,
// which may cut its last packet short, start where the page before ended or
// the stream begins.
func TestOggPacketsArePlacedByTheirPage(t *testing.T) {
	const begins = -143
	for _, c := range []struct {
		name      string
		last, end int64
		eos       bool
		want      []int64
	}{
		{"the first page", oggNoGranule, 497, false, []int64{-143, 177, 497}},
		{"the first page of a recording joined late", oggNoGranule, 9640, false, []int64{9000, 9320, 9640}},
		{"a page after another", 640, 1280, false, []int64{640, 960, 1280}},
		{"the last page", 640, 1100, true, []int64{640, 960, 1100}},
		{"an only page", oggNoGranule, 497, true, []int64{-143, 177, 497}},
		{"an only page cut short", oggNoGranule, 400, true, []int64{-143, 177, 400}},
		{"the last page of a recording joined late", oggNoGranule, 9640, true, []int64{9000, 9320, 9640}},
	} {
		s := oggStream{last: c.last, begins: begins}
		queue := []oggPacket{{to: 320}, {to: 320}}
		s.place(queue, c.end, c.eos)
		if got := []int64{queue[0].from, queue[1].from, queue[1].to}; !slices.Equal(got, c.want) || queue[0].to != queue[1].from {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
