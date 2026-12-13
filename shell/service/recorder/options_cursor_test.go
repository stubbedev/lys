package recorder

import (
	"testing"

	"github.com/stubbedev/lys/lib/capture"
)

func TestShowCursorPaintsThePointerAndItsAbsenceHidesIt(t *testing.T) {
	if got := cursorMode(true); got != capture.CursorPainted {
		t.Errorf("show-cursor on captures %v, want the pointer painted", got)
	}
	if got := cursorMode(false); got != capture.CursorHidden {
		t.Errorf("show-cursor off captures %v, want the pointer hidden", got)
	}
}
