package service

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/itemsync/keeper"
)

// Letter is a message of a calendar to people.
type Letter struct {
	// Account is that of the calendar, "" for none.
	Account string
	From    ical.Person
	To      []ical.Person
	Method  ical.Method
	// Answer is what a Reply answers.
	Answer ical.Answer
	// Summary is what the event is called.
	Summary string
	// Comment is what From says beside it.
	Comment string
	// Message is the message, an .ics file.
	Message []byte
}

// letters are what tells people that the entries of a UID, which user
// organizes, were as in from and are as in to, either nil for none. There are
// none where user does not organize them, or invites nobody.
func letters(account string, user func(ical.Person) bool, m ical.Matter, from, to *ical.Calendar) ([]Letter, error) {
	was, is := invitees(user, m.UID, from), invitees(user, m.UID, to)
	gone := slices.DeleteFunc(slices.Clone(was.people), func(p ical.Person) bool { return slices.ContainsFunc(is.people, p.Is) })
	var out []Letter
	if len(gone) > 0 {
		message, err := from.Cancellation(ical.Matter{UID: m.UID, Now: m.Now}, gone...)
		if err != nil {
			return nil, err
		}
		out = append(out, was.letter(account, gone, message))
	}
	if len(is.people) > 0 {
		message, err := to.Invitation(ical.Matter{UID: m.UID, Now: m.Now})
		if err != nil {
			return nil, err
		}
		out = append(out, is.letter(account, is.people, message))
	}
	return out, nil
}

// invited is an event and those a user invites to it.
type invited struct {
	summary   string
	organizer ical.Person
	people    []ical.Person
}

func invitees(user func(ical.Person) bool, uid string, c *ical.Calendar) invited {
	var out invited
	if c == nil {
		return out
	}
	for _, e := range c.Entries() {
		if e.UID != uid || e.Organizer == nil || !user(*e.Organizer) {
			continue
		}
		if out.summary == "" {
			out.summary, out.organizer = e.Summary, *e.Organizer
		}
		for _, a := range e.Attendees {
			if a.Address != "" && !user(a.Person) && !slices.ContainsFunc(out.people, a.Is) {
				out.people = append(out.people, a.Person)
			}
		}
	}
	return out
}

func (i invited) letter(account string, to []ical.Person, message *ical.Calendar) Letter {
	return Letter{Account: account, From: i.organizer, To: to, Method: message.Method(), Summary: i.summary, Message: message.Encode()}
}

// undoFor is how long letters wait, for what they tell of to be undone.
const undoFor = 10 * time.Second

// queue has letters be sent, and gives what takes them back.
func (s *Service) queue(ctx context.Context, letters []Letter) ([]int64, error) {
	if len(letters) == 0 {
		return nil, nil
	}
	data := make([][]byte, len(letters))
	for i, l := range letters {
		var err error
		if data[i], err = json.Marshal(l); err != nil {
			return nil, fmt.Errorf("write a message: %w", err)
		}
	}
	ids, err := s.store.AddLetters(ctx, s.clock.Now().Add(undoFor), data...)
	s.send()
	return ids, err
}

// send has the letters that are due be sent now.
func (s *Service) send() {
	select {
	case s.posts <- struct{}{}:
	default:
	}
}

// post sends the letters as they are due. It sleeps while there are none.
func (s *Service) post() {
	for {
		wait, err := s.postNext(s.life)
		if s.life.Err() != nil {
			return
		}
		if err != nil {
			s.log(err)
			wait = keeper.Retry().Initial
		}
		if wait == 0 {
			continue
		}
		select {
		case <-s.life.Done():
			return
		case <-s.posts:
		case <-s.cfg.After(wait):
		}
	}
}

// postNext sends the letter that is due, and tells how long there is none.
func (s *Service) postNext(ctx context.Context) (time.Duration, error) {
	next, ok, err := s.store.NextLetter(ctx)
	if err != nil {
		return 0, err
	}
	if !ok {
		return keeper.Never, nil
	}
	if wait := next.Due.Sub(s.clock.Now()); wait > 0 {
		return min(wait, keeper.Retry().Max), nil
	}
	if ok, err := s.store.TryLetter(ctx, next.ID); err != nil || !ok {
		return 0, err
	}
	var l Letter
	if err := json.Unmarshal(next.Data, &l); err != nil {
		return 0, fmt.Errorf("read a message to send: %w", err)
	}
	err = s.deliver(ctx, l)
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	if err != nil {
		s.tellCalendars()
		return 0, s.store.LetterFailed(ctx, next.ID, s.clock.Now().Add(keeper.Retry().Delay(next.Attempts+1)), err.Error())
	}
	if next.Failure != "" {
		s.tellCalendars()
	}
	return 0, s.store.DropLetter(ctx, next.ID)
}

// deliver sends a letter, unless the server that the event is on does.
func (s *Service) deliver(ctx context.Context, l Letter) error {
	if l.Account != "" {
		a, err := s.account(l.Account)
		if err != nil {
			return err
		}
		for _, server := range a.Servers {
			if does, err := server.Schedules(ctx); err != nil || does {
				return err
			}
		}
	}
	return s.cfg.Mailer.Send(ctx, l)
}

// unsent are the letters that could not be sent, as problems.
func (s *Service) unsent(ctx context.Context) ([]calendarapi.Problem, error) {
	failed, err := s.store.FailedLetters(ctx, maxProblems)
	if err != nil {
		return nil, err
	}
	out := make([]calendarapi.Problem, len(failed))
	for i, f := range failed {
		var l Letter
		if err := json.Unmarshal(f.Data, &l); err != nil {
			return nil, fmt.Errorf("read a message to send: %w", err)
		}
		out[i] = calendarapi.Problem{ID: -f.ID, Kind: calendarapi.Unsent, Summary: l.Summary, Text: f.Failure, At: f.Due.Unix()}
	}
	return out, nil
}
