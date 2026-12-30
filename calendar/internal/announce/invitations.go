package announce

import (
	"cmp"
	"context"
	"errors"
	"strings"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/service"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/service/notifications/notifymodel"
	"github.com/stubbedev/lys/lib/desktopnotify"
	"github.com/stubbedev/lys/lib/ical"
)

// maxAsked is how many invitations that come together each have their own
// notification.
const maxAsked = 3

// Invited implements service.Invites.
func (a *Announcer) Invited(all []service.Invite) {
	if len(all) <= maxAsked {
		for _, one := range all {
			a.show(&a.invitations, []int64{one.Key.Entry}, func(ctx context.Context) error { return a.askAnswer(ctx, one) })
		}
		return
	}
	ids := make([]int64, len(all))
	for i, one := range all {
		ids[i] = one.Key.Entry
	}
	a.show(&a.invitations, ids, func(ctx context.Context) error { return a.tellInvited(ctx, all) })
}

// Answered implements service.Invites.
func (a *Announcer) Answered(entries []int64) { a.invitations.settle(entries) }

func (a *Announcer) askAnswer(ctx context.Context, one service.Invite) error {
	when, err := a.when(one.Start, one.End)
	if err != nil {
		return err
	}
	name, body := a.named(one.Summary), i18n.Detail(when, one.Location)
	if who := cmp.Or(one.From.Name, one.From.Address); who != "" {
		body = i18n.Unisolated(a.T().Get("calendar-invited-by", i18n.Str("who", who))) + "\n" + body
	}
	answer, err := a.Ask.AskWhile(ctx, a.question(name, strings.TrimSpace(body), string(ical.Accepted), string(ical.Tentative), string(ical.Declined)))
	if err != nil || !answer.Pressed {
		return err
	}
	if answer.Key == notifymodel.DefaultActionID {
		return a.Window.OpenEvent(a.Life, one.Key, answer.Token)
	}
	if _, err := a.Does.Answer(a.Life, one.Key, one.Scope, ical.Answer(answer.Key), ""); err != nil {
		return errors.Join(err, a.Tell.Send(a.Life, desktopnotify.Notice{
			AppName: calendarapi.Program, Icon: icon, Summary: i18n.Unisolated(a.T().Get("calendar-answer-failed", i18n.Str("event", name))),
		}))
	}
	return nil
}

// tellInvited tells of several invitations at once, which are answered in the
// window.
func (a *Announcer) tellInvited(ctx context.Context, all []service.Invite) error {
	lines := make([]string, len(all))
	for i, one := range all {
		when, err := a.when(one.Start, one.End)
		if err != nil {
			return err
		}
		lines[i] = i18n.Detail(a.named(one.Summary), when)
	}
	answer, err := a.Ask.AskWhile(ctx, a.question(a.T().Get("calendar-invitations", i18n.Int("count", int64(len(all)))), a.lines(lines), listKey))
	if err != nil || !answer.Pressed {
		return err
	}
	return a.Window.OpenDay(a.Life, all[0].Start, answer.Token)
}
