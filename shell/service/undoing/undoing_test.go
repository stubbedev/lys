package undoing_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/shell/service/undoing"
)

func TestAnUndoThatFailsSaysWhy(t *testing.T) {
	for why, c := range map[string]struct {
		err  error
		says string
	}{
		"a todo's undo that is gone": {calendarapi.ErrNoUndo, "undo-late"},
		"a note's undo that is gone": {notesapi.ErrNoUndo, "undo-late"},
		"changed since":              {calendarapi.ErrChanged, "undo-changed"},
		"the service is away":        {errors.New("no such name"), "undo-failed"},
	} {
		if got, want := undoing.Failure(fmt.Errorf("undo: %w", c.err)), shelllocale.T(c.says); got != want {
			t.Errorf("%s: %q, want %q", why, got, want)
		}
	}
}

func TestAChangeIsUndoneByItsToken(t *testing.T) {
	var asked calendarapi.Token
	fails := errors.New("away")
	undo := undoing.By("7", func(_ context.Context, token calendarapi.Token) (calendarapi.Token, error) {
		asked = token
		return "8", fails
	})
	if err := undo(t.Context()); asked != "7" || !errors.Is(err, fails) {
		t.Errorf("undid %q with %v", asked, err)
	}
}
