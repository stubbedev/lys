package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/store"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/sqlstore"
)

// maxProblems is how many problems are listed.
const maxProblems = 200

// letterID is the letter that a problem is of, false for one of an item: the
// letters have the numbers below zero.
func letterID(problem int64) (id int64, ok bool) { return -problem, problem < 0 }

// Problems are the changes that did not go as they were made.
func (s *Service) Problems(ctx context.Context) ([]calendarapi.Problem, error) {
	kept, err := s.store.Problems().Last(ctx, maxProblems)
	if err != nil {
		return nil, err
	}
	first, err := s.firstOf(ctx, kept)
	if err != nil {
		return nil, err
	}
	var out []calendarapi.Problem
	for _, p := range kept {
		in := calendarapi.CalendarID(p.Collection)
		if _, shown := s.keeper.Standing(in); !shown {
			continue
		}
		of := calendarapi.Problem{ID: p.ID, Kind: p.Kind, Calendar: in, Summary: p.Title, Text: p.Said, At: p.At.Unix()}
		if e, ok := first[itemOf{in, p.Item}]; ok {
			s.about(&of, e)
		}
		out = append(out, of)
	}
	unsent, err := s.unsent(ctx)
	return append(out, unsent...), err
}

// about has a problem name the entry it is of.
func (s *Service) about(p *calendarapi.Problem, e store.Entry) {
	p.Calendar, p.Entry, p.Todo = e.Calendar, keyAt(e, e.Series.Entry.Start, s.reader()), e.Series.Todo
}

type itemOf struct {
	in   calendarapi.CalendarID
	item itemsync.ID
}

// firstOf are the first entries of the items of problems.
func (s *Service) firstOf(ctx context.Context, problems []sqlstore.Problem) (map[itemOf]store.Entry, error) {
	items := map[calendarapi.CalendarID][]itemsync.ID{}
	for _, p := range problems {
		in := calendarapi.CalendarID(p.Collection)
		items[in] = append(items[in], p.Item)
	}
	first := map[itemOf]store.Entry{}
	for in, names := range items {
		entries, err := s.store.InItems(ctx, in, names)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			at := itemOf{in, e.Item}
			if held, ok := first[at]; !ok || e.ID < held.ID {
				first[at] = e
			}
		}
	}
	return first, nil
}

// unsent are the letters that could not be sent, as problems.
func (s *Service) unsent(ctx context.Context) ([]calendarapi.Problem, error) {
	failed, err := s.store.FailedLetters(ctx, maxProblems)
	if err != nil || len(failed) == 0 {
		return nil, err
	}
	out, uids, accounts := make([]calendarapi.Problem, len(failed)), make([]string, len(failed)), make([]string, len(failed))
	for i, f := range failed {
		var l Letter
		if err := json.Unmarshal(f.Data, &l); err != nil {
			return nil, fmt.Errorf("read a message to send: %w", err)
		}
		message, err := ical.Read(l.Message, s.reader().Zone)
		if err != nil {
			return nil, fmt.Errorf("read a message to send: %w", err)
		}
		if of := message.Entries(); len(of) > 0 {
			uids[i] = of[0].UID
		}
		accounts[i] = l.Account
		out[i] = calendarapi.Problem{ID: -f.ID, Kind: calendarapi.Unsent, Summary: l.Summary, Text: f.Failure, At: f.Due.Unix()}
	}
	entries, err := s.store.ByUIDs(ctx, uids)
	if err != nil {
		return nil, err
	}
	for i := range out {
		at := slices.IndexFunc(entries, func(e store.Entry) bool {
			return e.Series.UID == uids[i] && s.keeper.Account(e.Calendar) == accounts[i]
		})
		if at >= 0 {
			s.about(&out[i], entries[at])
		}
	}
	return out, nil
}

// Settle is done with a problem. The token brings a Refused change back, to be
// sent again; for others it is "".
func (s *Service) Settle(ctx context.Context, id int64) (calendarapi.Token, error) {
	release, err := s.turns.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer release()
	defer s.tellCalendars()
	if letter, ok := letterID(id); ok {
		return "", s.store.DropLetter(ctx, letter)
	}
	p, err := s.store.Problems().Get(ctx, id)
	if errors.Is(err, sqlstore.ErrSettled) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var token calendarapi.Token
	if p.Kind == calendarapi.Refused {
		if token, err = s.giveUp(ctx, calendarapi.CalendarID(p.Collection), p.Item); err != nil {
			return "", refusal(err)
		}
	}
	return token, s.store.Problems().Settle(ctx, id)
}

// giveUp has an item whose change was refused be as the server has it.
func (s *Service) giveUp(ctx context.Context, in calendarapi.CalendarID, item itemsync.ID) (calendarapi.Token, error) {
	st, refused, err := s.keeper.GivingUp(ctx, in, item)
	if err != nil || !refused {
		return "", err
	}
	_, back, err := s.commit(ctx, change{steps: []step{st}})
	if err != nil {
		return "", err
	}
	return s.undoing.Add(back), nil
}

// Retry sends a Refused change or an Unsent message again. It is a problem
// again if that fails too.
func (s *Service) Retry(ctx context.Context, id int64) error {
	defer s.tellCalendars()
	if letter, ok := letterID(id); ok {
		defer s.send()
		return s.store.RetryLetter(ctx, letter, s.clock.Now())
	}
	p, err := s.store.Problems().Get(ctx, id)
	if errors.Is(err, sqlstore.ErrSettled) {
		return nil
	}
	if err != nil {
		return err
	}
	if p.Kind != calendarapi.Refused {
		return dbusx.ErrInvalidArgs.Errorf("there is nothing to send again")
	}
	if err := s.store.Problems().Settle(ctx, id); err != nil {
		return err
	}
	return refusal(s.keeper.RetryOne(ctx, calendarapi.CalendarID(p.Collection), p.Item))
}
