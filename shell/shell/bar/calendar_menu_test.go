package bar

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/ui/menutest"
	"github.com/stubbedev/lys/ui/widget"
)

const calendarCallLink = "https://meet.jit.si/Team"

type calendarCommandsView struct {
	*calendarView
	dir                    string
	opened, copied, toasts []string
}

func openCalendarCommands(t *testing.T, openErr, copyErr error) *calendarCommandsView {
	t.Helper()
	dir, store := calendarOf(t, map[string]string{
		"standup.ics": icsEventAt("standup", "Standup", calendarCallLink, "20270310T090000", "20270310T091500"),
		"review.ics":  icsEvent("review", "Review", "20270310T140000", "20270310T150000"),
	})
	c := &calendarCommandsView{dir: dir}
	ctx := calendarContext(t, store)
	ctx.OpenTarget = func(target, _ string) error {
		c.opened = append(c.opened, target)
		return openErr
	}
	ctx.CopyText = func(text string) error {
		c.copied = append(c.copied, text)
		return copyErr
	}
	ctx.Toast = func(label, _ string) { c.toasts = append(c.toasts, label) }
	c.calendarView = openView(t, ctx, calendarDropdown).(*calendarView)
	c.pick(widget.Date{Year: 2027, Month: time.March, Day: 10})
	return c
}

func (c *calendarCommandsView) pick(d widget.Date) {
	doOnLoopOf(c.ctx, func() { c.cal.Select(d) })
}

var calendarMenuSize = widget.Size{W: 420, H: 900}

func (c *calendarCommandsView) eventButtons() []*widget.Button {
	return onHeadlessLoop(c.ctx.loop, func() []*widget.Button {
		var out []*widget.Button
		for _, w := range treetest.WithClass(c.agenda, calEventButtonClass) {
			out = append(out, w.(*widget.Button))
		}
		return out
	})
}

func (c *calendarCommandsView) rightClick(t *testing.T, target widget.Boundser) []widget.MenuItem {
	t.Helper()
	return onHeadlessLoop(c.ctx.loop, func() []widget.MenuItem { return menutest.RightClick(t, c, target, calendarMenuSize) })
}

func (c *calendarCommandsView) menuKey(t *testing.T, target widget.Widget) []widget.MenuItem {
	t.Helper()
	return onHeadlessLoop(c.ctx.loop, func() []widget.MenuItem { return menutest.MenuKey(t, c, target, calendarMenuSize) })
}

func (c *calendarCommandsView) choose(t *testing.T, items []widget.MenuItem, label string) {
	t.Helper()
	doOnLoopOf(c.ctx, func() { menutest.Choose(t, items, label) })
}

func TestAnEventsContextMenuOffersWhatAppliesToIt(t *testing.T) {
	c := openCalendarCommands(t, nil, nil)
	join, copyLink, open := shelllocale.T("calendar-event-join", i18n.Str("service", "Jitsi Meet")), shelllocale.T("calendar-event-copy-link"), shelllocale.T("calendar-event-open-in-app")
	rows := c.eventButtons()
	if len(rows) != 2 {
		t.Fatalf("%d event rows, want the call and the review", len(rows))
	}
	for name, tc := range map[string]struct {
		open func(t *testing.T) []widget.MenuItem
		want []string
	}{
		"a right click on the call":   {func(t *testing.T) []widget.MenuItem { return c.rightClick(t, rows[0]) }, []string{join, copyLink, open}},
		"the Menu key on the call":    {func(t *testing.T) []widget.MenuItem { return c.menuKey(t, rows[0]) }, []string{join, copyLink, open}},
		"a right click on the review": {func(t *testing.T) []widget.MenuItem { return c.rightClick(t, rows[1]) }, []string{open}},
		"the Menu key on the review":  {func(t *testing.T) []widget.MenuItem { return c.menuKey(t, rows[1]) }, []string{open}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := menutest.Labels(tc.open(t)); !slices.Equal(got, tc.want) {
				t.Errorf("the menu offers %q, want %q", got, tc.want)
			}
		})
	}
	if len(c.opened) != 0 || len(c.copied) != 0 {
		t.Errorf("opening the menus opened %q and copied %q", c.opened, c.copied)
	}
}

func TestAnEventsMenuEntriesRunTheirCommands(t *testing.T) {
	c := openCalendarCommands(t, nil, nil)
	rows := c.eventButtons()
	call := c.rightClick(t, rows[0])
	c.choose(t, call, shelllocale.T("calendar-event-copy-link"))
	c.choose(t, call, shelllocale.T("calendar-event-join", i18n.Str("service", "Jitsi Meet")))
	c.choose(t, c.rightClick(t, rows[1]), shelllocale.T("calendar-event-open-in-app"))
	if !slices.Equal(c.copied, []string{calendarCallLink}) {
		t.Errorf("copied %q, want the call's link", c.copied)
	}
	if want := []string{calendarCallLink, filepath.Join(c.dir, "review.ics")}; !slices.Equal(c.opened, want) {
		t.Errorf("opened %q, want %q", c.opened, want)
	}
	if len(c.toasts) != 0 {
		t.Errorf("commands that ran toasted %q", c.toasts)
	}
}

func TestClickingAnEventOpensItInTheCalendarApp(t *testing.T) {
	c := openCalendarCommands(t, nil, nil)
	rows := c.eventButtons()
	c.rightClick(t, rows[0])
	doOnLoopOf(c.ctx, func() { clickCenter(&widget.Router{Root: c}, rows[0], evdev.BTNLeft) })
	if want := []string{filepath.Join(c.dir, "standup.ics")}; !slices.Equal(c.opened, want) {
		t.Errorf("a click opened %q, want %q", c.opened, want)
	}
}

func TestAnEventCommandThatFailsSaysWhy(t *testing.T) {
	c := openCalendarCommands(t, errors.New("no handler"), errors.New("no clipboard"))
	call := c.rightClick(t, c.eventButtons()[0])
	c.choose(t, call, shelllocale.T("calendar-event-copy-link"))
	c.choose(t, call, shelllocale.T("calendar-event-open-in-app"))
	if want := []string{shelllocale.T("dropdown-calendar-copy-failed"), shelllocale.T("dropdown-calendar-open-failed")}; !slices.Equal(c.toasts, want) {
		t.Errorf("toasts %q, want %q", c.toasts, want)
	}
}

func TestARightClickOnAnEmptyDayOpensNothing(t *testing.T) {
	c := openCalendarCommands(t, nil, nil)
	c.pick(widget.Date{Year: 2027, Month: time.March, Day: 11})
	if rows := c.eventButtons(); len(rows) != 0 {
		t.Fatalf("an empty day lists %d events", len(rows))
	}
	empty := onHeadlessLoop(c.ctx.loop, func() widget.Boundser { return treetest.WithClass(c.agenda, "cal-agenda-empty")[0].(widget.Boundser) })
	if items := c.rightClick(t, empty); items != nil {
		t.Errorf("the empty day opened %q", menutest.Labels(items))
	}
	if items := c.rightClick(t, c.agenda); items != nil {
		t.Errorf("the empty agenda opened %q", menutest.Labels(items))
	}
}
