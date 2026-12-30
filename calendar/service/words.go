package service

import (
	"context"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/reminding"
	"github.com/stubbedev/lys/calendar/quickadd"
	"github.com/stubbedev/lys/lib/dbusx"
)

// usualLength is how long an event lasts that nobody said the end of.
const usualLength = time.Hour

// understand is what words, in the language of a locale, say.
func (s *Service) understand(words, locale string) (quickadd.Entry, time.Time, error) {
	now := s.clock.Now().In(s.reader().Zone)
	e := quickadd.For(locale).Read(words, now)
	if e.Summary == "" {
		return quickadd.Entry{}, time.Time{}, dbusx.ErrInvalidArgs.Errorf("%q does not say what it is", words)
	}
	return e, now, nil
}

// QuickEvent adds the event that words say.
func (s *Service) QuickEvent(ctx context.Context, to calendarapi.CalendarID, words, locale string) (calendarapi.Changed, error) {
	e, now, err := s.understand(words, locale)
	if err != nil {
		return calendarapi.Changed{}, err
	}
	settings, err := s.cfg.Settings()
	if err != nil {
		return calendarapi.Changed{}, err
	}
	event := e.Event(now, usualLength)
	event.Alarms = reminding.For(settings.EventReminder, event.Start)
	return s.AddEvent(ctx, to, event, false)
}

// QuickTodo adds the todo that words say.
func (s *Service) QuickTodo(ctx context.Context, to calendarapi.Place, words, locale string) (calendarapi.Changed, error) {
	e, _, err := s.understand(words, locale)
	if err != nil {
		return calendarapi.Changed{}, err
	}
	settings, err := s.cfg.Settings()
	if err != nil {
		return calendarapi.Changed{}, err
	}
	todo := e.Todo()
	todo.Alarms = reminding.For(settings.TodoReminder, todo.Due)
	return s.AddTodo(ctx, to, todo)
}
