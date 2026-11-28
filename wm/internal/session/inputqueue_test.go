package session

import (
	"testing"

	"github.com/stubbedev/lys/wm/internal/backend"
)

func TestBatchesReadWhileTheCompositorIsBusyWakeItOnce(t *testing.T) {
	var q inputQueue
	filling, wakes := &inputBatch{}, 0
	for range 8 {
		for range 16 {
			filling.input(nil, &backend.PointerMotion{DX: 1})
		}
		var wake bool
		filling, wake = q.push(filling)
		if wake {
			wakes++
		}
	}
	if wakes != 1 {
		t.Fatalf("8 batches of 16 motions read before the compositor took any woke it %d times, want once", wakes)
	}
	taken := q.take(nil)
	if len(taken) != 8 {
		t.Fatalf("the compositor took %d batches, want all 8 in one hand-off", len(taken))
	}
	if _, wake := q.push(filling); !wake {
		t.Error("a batch read after the compositor took the queue did not wake it")
	}
}
