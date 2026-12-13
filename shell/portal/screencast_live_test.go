package portal

import (
	"fmt"
	"hash/fnv"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/capture"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/shell/internal/apptest"
)

// windowShareSource is the shared-memory source a window share streams
// from, on a connection of its own.
func windowShareSource(t *testing.T, id string) *extSource {
	t.Helper()
	s, err := capture.OpenToplevelStream(id, capture.CursorHidden)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return &extSource{stream: s, now: time.Now}
}

func frameHash(src *extSource) (uint64, bool) {
	_, height, stride := src.Size()
	dst := make([]byte, int(stride)*int(height))
	if _, ok := src.Fill(dst); !ok {
		return 0, false
	}
	h := fnv.New64a()
	_, _ = h.Write(dst)
	return h.Sum64(), true
}

func nextFrame(t *testing.T, src *extSource, unlike uint64) uint64 {
	t.Helper()
	var h uint64
	waittest.UntilSlow(t, func() bool {
		next, ok := frameHash(src)
		h = next
		return ok && next != unlike
	}, "the share to stream a new frame")
	return h
}

func TestWindowShareFollowsTheWindowFromTheStart(t *testing.T) {
	a := apptest.Run(t)
	label := widget.NewLabel(widget.TextFace{Font: treetest.Font(t), Px: 14}, "shared", render.RGBA(255, 255, 255, 255))
	id := sharedWindow(t, a, label)

	still := windowShareSource(t, id)
	first := nextFrame(t, still, 0)
	for range 15 {
		if h, ok := frameHash(still); ok && h != first {
			t.Fatal("a still window streamed a changed frame")
		}
	}

	src := windowShareSource(t, id)
	last := nextFrame(t, src, 0)
	if last != first {
		t.Fatal("a second share of the still window streamed another frame than the first share")
	}
	seen := map[uint64]bool{last: true}
	for i := range 5 {
		a.Invoke(func() { label.SetText(fmt.Sprintf("frame %d", i)) })
		last = nextFrame(t, src, last)
		seen[last] = true
	}
	if len(seen) < 6 {
		t.Errorf("five redraws streamed %d distinct frames, want each of them and the first", len(seen))
	}
}
