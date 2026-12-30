// Package undoing is the Undo that the launcher and the bar offer after a
// change to the notes, the calendars or the mail.
package undoing

import (
	"context"
	"errors"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/notes/notesapi"
)

// Undo takes a change back.
type Undo func(ctx context.Context) error

// Offer says what was done, and offers to undo it.
type Offer func(done string, undo Undo)

// By is the undo of the change that gave token.
func By[Token ~string](token Token, undo func(ctx context.Context, token Token) (Token, error)) Undo {
	return func(ctx context.Context) error {
		_, err := undo(ctx, token)
		return err
	}
}

// Failure says why an undo failed.
func Failure(err error) string {
	switch {
	case errors.Is(err, calendarapi.ErrNoUndo), errors.Is(err, notesapi.ErrNoUndo):
		return shelllocale.T("undo-late")
	case errors.Is(err, calendarapi.ErrChanged):
		return shelllocale.T("undo-changed")
	}
	return shelllocale.T("undo-failed")
}
