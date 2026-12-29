package letter

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/calendar/internal/locale"
	"github.com/stubbedev/lys/calendar/service"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/mail/mailapi"
)

type mail struct {
	sent    mailapi.Draft
	message string
	fails   error
}

func (*mail) Identities(context.Context) ([]mailapi.Identity, error) {
	return []mailapi.Identity{{Account: "other", Address: "other@example.com"}, {Account: "work", Address: "Me@example.com"}}, nil
}

func (m *mail) Send(_ context.Context, d mailapi.Draft) ([]string, error) {
	m.sent = d
	f := os.NewFile(uintptr(d.Files[0].Data), "sent")
	b, err := io.ReadAll(io.NewSectionReader(f, 0, 1<<20))
	if err != nil {
		return nil, err
	}
	m.message = string(b)
	return []string{"no copy was kept"}, m.fails
}

func loader(t *testing.T, lang string) func() *i18n.Loader {
	t.Helper()
	l, err := i18n.Select(locale.Assets(), []i18n.LangID{i18n.MustLangID(lang)})
	if err != nil {
		t.Fatal(err)
	}
	return func() *i18n.Loader { return l }
}

func message(t *testing.T, change func(*ical.Entry)) []byte {
	t.Helper()
	start := time.Date(2026, 6, 5, 12, 30, 0, 0, time.UTC)
	e := ical.Entry{
		UID: "1", Summary: "Lunch", Location: "Noma", Description: "https://meet.jit.si/Lunch", Start: ical.At(start), End: ical.At(start.Add(time.Hour)),
		Organizer: &ical.Person{Address: "me@example.com"},
	}
	change(&e)
	c, err := ical.New("p", time.UTC, e)
	if err != nil {
		t.Fatal(err)
	}
	return c.Encode()
}

func TestALetterSaysWhatItsMessageDoes(t *testing.T) {
	for _, tt := range []struct {
		lang    string
		letter  service.Letter
		change  func(*ical.Entry)
		subject string
		text    string
	}{
		{
			"en-US",
			service.Letter{Method: ical.Request},
			func(*ical.Entry) {}, "Invitation: Lunch",
			"Ada invites you to “Lunch”.\n\nWhen: Friday, Jun 5, 2026, 12:30\u202fPM – 1:30\u202fPM (UTC)\nWhere: Noma\nJoin: https://meet.jit.si/Lunch\n\nhttps://meet.jit.si/Lunch\n",
		},
		{
			"de",
			service.Letter{Method: ical.Request},
			func(e *ical.Entry) { e.Sequence, e.Location, e.Description = 2, "", "" }, "Geändert: Lunch",
			"Ada hat „Lunch“ geändert.\n\nWann: Freitag, 05.06.2026, 12:30 – 13:30 (UTC)\n",
		},
		{
			"fr",
			service.Letter{Method: ical.Reply, Answer: ical.Declined, Comment: "malade"},
			func(e *ical.Entry) {
				e.Start, e.End, e.Location, e.Description = ical.DayOf(e.Start.In(time.UTC)), ical.Moment{}, "", ""
			}, "Refusé : Lunch",
			"Ada ne participera pas à « Lunch ».\n\nmalade\n\nQuand : vendredi 5 juin 2026 (UTC)\n",
		},
		{
			"en-US",
			service.Letter{Method: ical.Cancel},
			func(e *ical.Entry) {
				day := e.Start.In(time.UTC)
				e.Start, e.End, e.Location, e.Description = ical.DayOf(day), ical.DayOf(day.AddDate(0, 0, 3)), "", ""
			}, "Cancelled: Lunch",
			"Ada cancelled “Lunch”.\n\nWhen: Friday, Jun 5, 2026 – Sunday, Jun 7, 2026 (UTC)\n",
		},
	} {
		l := tt.letter
		l.From, l.To = ical.Person{Name: "Ada", Address: "me@example.com"}, []ical.Person{{Name: "Bea", Address: "bea@example.com"}}
		l.Summary, l.Message = "Lunch", message(t, tt.change)
		var m mail
		if err := (Mailer{&m, loader(t, tt.lang), func() (*time.Location, error) { return time.UTC, nil }}).Send(t.Context(), l); err != nil {
			t.Errorf("%s: %v", tt.subject, err)
			continue
		}
		if got := i18n.Unisolated(m.sent.Subject); got != tt.subject {
			t.Errorf("the subject is %q, want %q", got, tt.subject)
		}
		if got := i18n.Unisolated(m.sent.Text); got != tt.text {
			t.Errorf("the text is\n%s\nwant\n%s", got, tt.text)
		}
		if m.sent.Account != "work" || m.sent.To[0].Addr != "bea@example.com" || m.message != string(l.Message) || !strings.HasSuffix(m.sent.Files[0].Type, "method="+string(l.Method)) {
			t.Errorf("%s went as %+v", tt.subject, m.sent)
		}
	}
}

func TestALetterThatCannotGoSaysWhy(t *testing.T) {
	zone := func() (*time.Location, error) { return time.UTC, nil }
	l := service.Letter{From: ical.Person{Address: "me@example.com"}, Method: ical.Request, Message: message(t, func(*ical.Entry) {})}
	offline := errors.New("offline")
	if err := (Mailer{&mail{fails: offline}, loader(t, "en-US"), zone}).Send(t.Context(), l); !errors.Is(err, offline) {
		t.Errorf("offline: %v", err)
	}
	l.From.Address = "nobody@example.com"
	if err := (Mailer{&mail{}, loader(t, "en-US"), zone}).Send(t.Context(), l); !errors.Is(err, ErrNoIdentity) {
		t.Errorf("from another: %v", err)
	}
}
