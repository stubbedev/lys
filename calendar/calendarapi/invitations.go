package calendarapi

import (
	"context"

	"github.com/stubbedev/lys/lib/ical"
)

// Invitation is what a message says, the day around it and what the calendar
// knows of it.
type Invitation struct {
	Method ical.Method
	// Event is what the message is about; its key is of none where the calendar
	// does not have it.
	Event Details
	// Comment is what the message's sender says beside it.
	Comment string
	// Outdated is a message older than what the calendar has.
	Outdated bool
	// Around are the events of the days it is on, but itself.
	Around []Occurrence
	// Clashes are those of them that take the same time.
	Clashes []Key
}

// Invitation reads a message of a calendar (text/calendar) and changes
// nothing.
func (c Client) Invitation(ctx context.Context, message []byte) (Invitation, error) {
	if err := checkFile(message); err != nil {
		return Invitation{}, err
	}
	return ask[Invitation](ctx, c, "read an invitation", "Invitation", message)
}

// Receive takes in a message that mail brought: another's answer, a change of
// what the calendar has, or its calling off. An invitation to something new
// waits for its answer.
func (c Client) Receive(ctx context.Context, message []byte) error {
	if err := checkFile(message); err != nil {
		return err
	}
	return c.tell(ctx, "take in a calendar message", "Receive", message)
}

// AnswerMessage answers an invitation, which goes to the calendar, "" for the
// usual one, saying comment to its organizer.
func (c Client) AnswerMessage(ctx context.Context, message []byte, to CalendarID, a ical.Answer, comment string) (Changed, error) {
	if err := checkFile(message); err != nil {
		return Changed{}, err
	}
	return ask[Changed](ctx, c, "answer an invitation", "AnswerMessage", message, to, a, comment)
}

// Answer answers what the calendar has: one time of it, or all.
func (c Client) Answer(ctx context.Context, k Key, s Scope, a ical.Answer, comment string) (Changed, error) {
	return ask[Changed](ctx, c, "answer an invitation", "Answer", k, s, a, comment)
}

// Unanswered are the invitations to what is not over that nobody answered yet.
func (c Client) Unanswered(ctx context.Context) ([]Occurrence, error) {
	return ask[[]Occurrence](ctx, c, "list the invitations", "Unanswered")
}
