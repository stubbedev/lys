// Package letter sends the messages of calendars through Mail, in words beside
// what a calendar reads, for people who have none.
package letter

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/calendar/meeting"
	"github.com/stubbedev/lys/calendar/service"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/memfd"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/mail/mailapi"
)

// ErrNoIdentity is a message from an address that Mail does not send from.
var ErrNoIdentity = errors.New("no mail account sends from it")

// Mail is what sends; a mailapi.Client does.
type Mail interface {
	Identities(ctx context.Context) ([]mailapi.Identity, error)
	Send(ctx context.Context, d mailapi.Draft) ([]string, error)
}

// Mailer is a service.Mailer. Zone is what the times are told in.
type Mailer struct {
	Mail Mail
	T    func() *i18n.Loader
	Zone func() (*time.Location, error)
}

// file is what a message is called as an attachment.
const file = "invite.ics"

// Send implements service.Mailer. A problem Mail has with what was sent, as
// with keeping a copy, is not one of sending.
func (m Mailer) Send(ctx context.Context, l service.Letter) error {
	identities, err := m.Mail.Identities(ctx)
	if err != nil {
		return err
	}
	from := slices.IndexFunc(identities, func(i mailapi.Identity) bool { return strings.EqualFold(i.Address, l.From.Address) })
	if from < 0 {
		return fmt.Errorf("send a message of the calendar from %s: %w", l.From.Address, ErrNoIdentity)
	}
	zone, err := m.Zone()
	if err != nil {
		return err
	}
	subject, text, err := words(m.T(), l, zone)
	if err != nil {
		return err
	}
	fd, err := memfd.Sealed(file, l.Message)
	if err != nil {
		return err
	}
	data := os.NewFile(uintptr(fd), file)
	defer func() { _ = data.Close() }()
	to := make([]mailapi.Address, len(l.To))
	for i, p := range l.To {
		to[i] = mailapi.Address{Name: p.Name, Addr: p.Address}
	}
	_, err = m.Mail.Send(ctx, mailapi.Draft{
		Account: identities[from].Account, From: identities[from].Address, To: to, Subject: subject, Text: text,
		Files: []mailapi.DraftFile{{
			Name: file, Type: mediatype.Calendar + "; method=" + string(l.Method), Data: dbus.UnixFD(intconv.Must[int32](fd)),
		}},
	})
	return err
}

// kind is what a letter is, as its messages are named by.
func kind(l service.Letter, e ical.Entry) (string, error) {
	switch {
	case l.Method == ical.Request && e.Sequence > 0:
		return "update", nil
	case l.Method == ical.Request:
		return "request", nil
	case l.Method == ical.Cancel:
		return "cancel", nil
	case l.Method == ical.Reply && l.Answer == ical.Accepted:
		return "accepted", nil
	case l.Method == ical.Reply && l.Answer == ical.Tentative:
		return "tentative", nil
	case l.Method == ical.Reply && l.Answer == ical.Declined:
		return "declined", nil
	default:
		return "", fmt.Errorf("a calendar message of %s %s has no words", l.Method, l.Answer)
	}
}

// words are the subject and the text of l.
func words(t *i18n.Loader, l service.Letter, zone *time.Location) (subject, text string, err error) {
	message, err := ical.Read(l.Message, zone)
	if err != nil {
		return "", "", fmt.Errorf("read the message to send: %w", err)
	}
	entries := message.Entries()
	if len(entries) == 0 {
		return "", "", fmt.Errorf("the message to send: %w", ical.ErrNoCalendar)
	}
	e := entries[0]
	what, err := kind(l, e)
	if err != nil {
		return "", "", err
	}
	from := l.From.Name
	if from == "" {
		from = l.From.Address
	}
	event := i18n.Str("event", l.Summary)
	parts := []string{t.Get("calendar-text-"+what, i18n.Str("from", from), event), ""}
	if l.Comment != "" {
		parts = append(parts, l.Comment, "")
	}
	parts = append(parts, t.Get("calendar-when", i18n.Str("when", when(t, e, zone)), i18n.Str("zone", zone.String())))
	if e.Location != "" {
		parts = append(parts, t.Get("calendar-where", i18n.Str("where", e.Location)))
	}
	if call := meeting.Of(e.Location, e.URL, e.Description); call.URL != "" && call.URL != e.Location {
		parts = append(parts, t.Get("calendar-online", i18n.Str("url", call.URL)))
	}
	if l.Method == ical.Request && e.Description != "" {
		parts = append(parts, "", e.Description)
	}
	return t.Get("calendar-letter-"+what, event), strings.Join(parts, "\n") + "\n", nil
}

// when is from when to when e is; the last day of whole days is one before
// they are over.
func when(t *i18n.Loader, e ical.Entry, zone *time.Location) string {
	start, end := e.Start.In(zone), e.End.In(zone)
	if e.Start.Kind == ical.Day {
		first, last := t.WeekdayDate(start), t.WeekdayDate(end.AddDate(0, 0, -1))
		if e.End.IsZero() || first == last || !end.After(start) {
			return first
		}
		return i18n.Range(first, last)
	}
	switch {
	case e.End.IsZero() || !end.After(start):
		return t.WeekdayDateTime(start)
	case t.WeekdayDate(start) == t.WeekdayDate(end):
		return i18n.Range(t.WeekdayDateTime(start), t.Time(end))
	default:
		return i18n.Range(t.WeekdayDateTime(start), t.WeekdayDateTime(end))
	}
}
