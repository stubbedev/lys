package bar

import (
	"log"
	"path/filepath"
	"time"

	"github.com/stubbedev/lys/desktop/colorformat"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/lib/xdg"

	timeclock "github.com/stubbedev/lys/shell/internal/clock"
	"github.com/stubbedev/lys/shell/internal/desktopnotify"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/shell/service/notes"
	"github.com/stubbedev/lys/shell/service/timers"
)

// desktopNotifier posts the timers' notifications on the session bus,
// as the shell's other notices are.
type desktopNotifier struct{}

// timerNotice is a timer's notification saying summary and body.
func timerNotice(summary, body string) desktopnotify.Notice {
	return desktopnotify.Notice{AppName: identity.Name, Summary: summary, Body: body, Icon: "ld-timer-symbolic"}
}

// Notify implements timers.Notifier.
func (desktopNotifier) Notify(summary, body string) { desktopnotify.Notify(timerNotice(summary, body)) }

// The keys of a reminder's buttons, and how long it waits for one.
const (
	reminderDone       = "done"
	reminderSnooze     = "snooze"
	reminderNoticeWait = time.Hour
)

// Remind implements timers.Notifier: Done and Snooze, off the caller's
// goroutine.
func (desktopNotifier) Remind(summary, body string, snooze func()) {
	go func() {
		key, ok, err := desktopnotify.AskOnce(desktopnotify.Question{
			Notice: timerNotice(summary, body),
			Actions: []desktopnotify.Action{
				{Key: reminderDone, Label: i18n.T("timers-action-done")},
				{Key: reminderSnooze, Label: i18n.T("timers-action-snooze")},
			},
			Timeout: reminderNoticeWait,
		})
		if err != nil {
			log.Printf("timers: reminder notification: %v", err)
			return
		}
		if ok && key == reminderSnooze {
			snooze()
		}
	}()
}

// newLauncherTimers are the launcher's timers for the shell's lifetime,
// timed by clock, the reminders kept in the data directory env names
// (none past the shell's lifetime without one).
func newLauncherTimers(env xdg.Env, clock timeclock.Clock) *timers.Service {
	dir, ok := env.DataDir(identity.Name)
	if !ok {
		log.Print("launcher: no data directory: reminders end with the shell")
		return timers.New(clock, desktopNotifier{}, nil)
	}
	return timers.New(clock, desktopNotifier{}, timers.NewFileStore(filepath.Join(dir, timers.RemindersFileName)))
}

// newNotes keeps the launcher's notes in the data directory env names;
// without one the launcher keeps none.
func newNotes(env xdg.Env, now func() time.Time) search.NoteStore {
	dir, ok := env.DataDir(identity.Name)
	if !ok {
		log.Print("launcher: no data directory: notes are unavailable")
		return nil
	}
	return notes.New(filepath.Join(dir, notes.DirName), now)
}

// newCalculations keeps the calculator's answers in the state directory
// env names; without one the launcher keeps none.
func newCalculations(env xdg.Env, now func() time.Time) search.CalculatorHistory {
	path, ok := search.CalcHistoryPath(env)
	if !ok {
		log.Print("launcher: no state directory: the calculator history is unavailable")
		return nil
	}
	return search.NewCalcHistory(path, now)
}

// themeBackground is the palette's background style draws with, nil
// without a style.
func themeBackground(style *barStyle) search.ThemeBackground {
	if style == nil || style.palette == nil {
		return nil
	}
	bg := style.palette.Bg
	return func() (colorformat.RGB, bool) { return colorformat.RGB{R: bg.R(), G: bg.G(), B: bg.B()}, true }
}
