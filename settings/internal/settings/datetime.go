package settings

import (
	"context"
	"fmt"
	"log"
	"slices"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/daytime"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/strftime"
	"github.com/stubbedev/lys/lib/glibclocale"
	"github.com/stubbedev/lys/lib/posixlocale"
	"github.com/stubbedev/lys/lib/render"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	dateTimeID      = "date-time"
	timedateName    = "org.freedesktop.timedate1"
	timedatePath    = dbus.ObjectPath("/org/freedesktop/timedate1")
	clockFormatPath = "modules.clock.format"
)

func dateTimePage(*config.Config) pageSpec {
	return pageSpec{
		id: dateTimeID, navKey: "settings-nav-date-time", icon: symbolic.Clock,
		header: "settings-page-date-time",
		lead:   dateTimeLead,
		sections: []sectionSpec{
			{title: "settings-section-date-calendar", rows: []rowSpec{field("modules.clock.calendar-weekday-start", weekStartRow, weekFollowsRegion)}},
		},
		related: linksTo(dateTimeLinks...),
		panel: []panelSetting{
			{"date-time.automatic", "settings-date-ntp", "settings-section-date-system"},
			{"date-time.manual", "settings-date-manual", "settings-section-date-system"},
			{"date-time.time-zone", "settings-date-zone", "settings-section-date-system"},
			{"date-time.24-hour", "settings-date-24h", "settings-section-date-clock"},
		},
	}
}

var commonWeekStarts = []string{string(config.WeekStartAuto), string(config.WeekStartMonday), string(config.WeekStartSunday), string(config.WeekStartSaturday)}

const (
	weekDays      = 7
	weekRows      = 3
	weekCellGap   = 2
	weekendDayMin = 5
)

// weekStartRow picks the week's first day from pictures of a month, set
// under the row's text across the card as every picture choice is.
var weekStartRow rowOpt = func(r *rowSpec) {
	r.fullWidth = true
	r.editor = weekStartPictures
}

func weekStartPictures(k *kit, s valuePlace, meta config.FieldMeta) control {
	values := slices.Clone(commonWeekStarts)
	start := slotOf[string](s)
	if current := start.shown(); !slices.Contains(values, current) && slices.Contains(meta.Variants, current) {
		values = append(values, current)
	}
	all := enumLabels(meta)
	regional, err := k.region()
	labels := make([]string, len(values))
	pictures := make(map[string]picture, len(values))
	for i, v := range values {
		labels[i] = all[slices.Index(meta.Variants, v)]
		if v == string(config.WeekStartAuto) && err != nil {
			continue
		}
		day := mondayFirst(config.WeekStart(v).Weekday(regional.WeekStart))
		pictures[v] = drawn(func(cv *render.Canvas, r render.Rect) { weekGrid(cv, r, day) })
	}
	return newCards(k, start, cardChoices{values: values, labels: labels, pictures: pictures})
}

func mondayFirst(d time.Weekday) int { return (int(d) + weekDays - 1) % weekDays }

func weekGrid(cv *render.Canvas, r render.Rect, firstDay int) {
	th := widget.Current()
	cellW := (r.W - (weekDays-1)*weekCellGap) / weekDays
	cellH := (r.H - (weekRows-1)*weekCellGap) / weekRows
	for col := range weekDays {
		fill := th.Border
		switch {
		case col == 0:
			fill = th.Accent
		case (firstDay+col)%weekDays >= weekendDayMin:
			fill = th.TextMuted
		}
		for row := range weekRows {
			cell := render.Rect{X: r.X + col*(cellW+weekCellGap), Y: r.Y + row*(cellH+weekCellGap), W: cellW, H: cellH}
			cv.RoundedRect(cell, weekCellGap, fill)
		}
	}
}

var dateTimeLinks = []pageLink{{string(config.ModuleWorldClock), "settings-date-link-world-clock-detail"}}

func hourCycleRow(k *kit, fail func(error), changed func()) *settingRow {
	t := locale.T()
	preview := k.label("", css.Caption, css.DimLabel)
	h24 := widget.NewSwitch(false)
	h24.SetAccessibleName(t.Get("settings-date-24h"))
	showing := false
	layout := func() (*strftime.Layout, error) { return clockLayout(k.store) }
	show := func() {
		l, err := layout()
		if err != nil {
			h24.SetEnabled(false)
			preview.SetText("")
			return
		}
		c := l.HourCycle()
		showing = true
		h24.SetOn(c == strftime.Hour24)
		showing = false
		h24.SetEnabled(c == strftime.Hour12 || c == strftime.Hour24)
		preview.SetText(l.Format(formatSampleTime))
	}
	h24.OnChanged = func(on bool) {
		if showing {
			return
		}
		l, err := layout()
		if err != nil {
			fail(err)
			return
		}
		to := strftime.Hour12
		if on {
			to = strftime.Hour24
		}
		if err := k.store.set(clockFormatPath, l.WithHourCycle(to).String()); err != nil {
			fail(err)
		}
		show()
		changed()
	}
	show()
	return k.keyRow("settings-date-24h").withActions(preview).withControl(h24)
}

func timezoneChoices(zones []string, now time.Time) []choice {
	out := make([]choice, 0, len(zones))
	for _, z := range zones {
		label := z
		if loc, err := time.LoadLocation(z); err == nil {
			label = z + " (" + utcOffset(now.In(loc)) + ")"
		}
		out = append(out, choice{value: z, label: label})
	}
	return out
}

func dateTimeLead(k *kit) widget.Widget {
	t := locale.T()
	p := newSysPanel(k, timedateName, timedatePath, symbolic.Clock)
	card := newClockCard(k)
	clock := gapBox(widget.Column)
	clockRows := widget.NewItemGroup()
	clockRows.Append(hourCycleRow(k, p.fail, card.retick))
	clock.Append(clockRows, false)
	now := k.clock.Now()
	openSysPanel(p, func(ctx context.Context, svc sysService) (zoneCatalog, error) {
		var zones []string
		if err := svc.store(ctx, "ListTimezones", &zones); err != nil {
			return zoneCatalog{}, err
		}
		return k.host.zoneCatalog(zones, now)
	}, func(catalog zoneCatalog) {
		ntp := widget.NewSwitch(sysProp[bool](p, "NTP"))
		ntp.SetAccessibleName(t.Get("settings-date-ntp"))
		syncing := false
		ntp.OnChanged = func(on bool) {
			if !syncing {
				p.do("SetNTP", on, interactive)
			}
		}
		manual := newManualTime(k, k.clock.Now())
		manual.set.OnClick = func() {
			at, err := manual.at(sysProp[string](p, "Timezone"))
			if err != nil {
				p.fail(err)
				return
			}
			p.do("SetTime", at.UnixMicro(), false, interactive)
		}
		zone := newZoneChooser(k, catalog, func(name string) { p.do("SetTimezone", name, interactive) })
		rows := widget.NewItemGroup()
		rows.Append(k.keyRow("settings-date-ntp").withControl(ntp))
		rows.Append(k.keyRow("settings-date-manual").withControl(manual.clock.widget()).withTrailing(manual.set))
		rows.Append(newInsetRow(manual.calendar).widget())
		rows.Append(k.keyRow("settings-date-zone").withControl(zone.button))
		rows.Append(zone.mapRow.widget())
		rows.Append(zone.noteRow.widget())
		refresh := func() {
			syncing = true
			defer func() { syncing = false }()
			ntp.SetEnabled(sysProp[bool](p, "CanNTP"))
			if ntp.On() != sysProp[bool](p, "NTP") {
				ntp.SetOn(sysProp[bool](p, "NTP"))
			}
			manual.setEnabled(!sysProp[bool](p, "NTP"))
			zone.show(sysProp[string](p, "Timezone"))
			card.showSystem(sysProp[string](p, "Timezone"), sysProp[bool](p, "NTP"), sysProp[bool](p, "NTPSynchronized"))
		}
		p.refresh = refresh
		refresh()
		p.body.Append(rows, false)
	})
	content := sectionStack()
	content.Append(card.widget(), false)
	content.Append(newSection(k, "settings-section-date-system", p.widget()), false)
	content.Append(newSection(k, "settings-section-date-clock", clock), false)
	return closingOver(content, func() { card.close(); p.close() }).widget()
}

type clockCard struct {
	onBox
	k     *kit
	date  *widget.Label
	clock *widget.Label
	zone  *widget.Label
	sync  *widget.Label
	// problem says why the clock cannot be shown, zoneProblem why the
	// zone cannot.
	problem     *inlineState
	zoneProblem *inlineState
	names       *glibclocale.Time
	stop        func() bool
	closed      bool
}

func newClockCard(k *kit) *clockCard {
	c := &clockCard{k: k}
	c.root = rootBox{widget.NewBox(widget.Column, widget.Current().Spacing/2, 0), owned{c}}
	c.root.AddClass(css.Card, "clock-card")
	c.root.SetPadding(cardInsets())
	c.clock = k.label("", "clock-card-time", css.Title1, css.Numeric)
	c.date = k.label("", "clock-card-date", css.H4)
	c.zone = k.label("", css.Caption, css.DimLabel)
	c.sync = k.label("", css.Caption, css.DimLabel)
	c.zone.SetVisible(false)
	c.sync.SetVisible(false)
	c.problem, c.zoneProblem = k.inlineState(), k.inlineState()
	for _, w := range []widget.Widget{c.clock, c.date, c.problem.widget(), c.zone, c.zoneProblem.widget(), c.sync} {
		c.root.Append(w, false)
	}
	c.names = k.host.timeLocale()
	c.tick()
	return c
}

// timeLocale is the LC_TIME of the session's time locale, C's as glibc
// falls back to when it cannot be read, which is logged.
func (h host) timeLocale() *glibclocale.Time {
	name := glibclocale.CategoryLocale(h.env, posixlocale.Time)
	names, err := h.locales.Time(name)
	if err != nil {
		log.Printf("settings: the time locale %s, using C's as glibc does: %v", name, err)
		if names, err = h.locales.Time("C"); err != nil {
			log.Panicf("settings: the time locale built in: %v", err)
		}
	}
	return names
}

const clockDateFormat = "%A, %x"

func clockTimeFormat(cycle strftime.HourCycle) string {
	if cycle == strftime.Hour12 {
		return "%-I:%M %p"
	}
	return "%H:%M"
}

func clockLayout(s store) (*strftime.Layout, error) {
	f := s.svc.Config().Clock.Format.String()
	l, err := strftime.Compile(f)
	if err != nil {
		return nil, fmt.Errorf("read the clock format %q: %w", f, err)
	}
	return l, nil
}

func formatClock(names *glibclocale.Time, s store, now time.Time) (date, clock string, err error) {
	l, err := clockLayout(s)
	if err != nil {
		return "", "", err
	}
	if date, err = names.Format(clockDateFormat, now); err != nil {
		return "", "", err
	}
	if clock, err = names.Format(clockTimeFormat(l.HourCycle()), now); err != nil {
		return "", "", err
	}
	return date, clock, nil
}

func timeOfDayText(names *glibclocale.Time, s store, at, now time.Time) (string, error) {
	l, err := clockLayout(s)
	if err != nil {
		return "", err
	}
	format := clockTimeFormat(l.HourCycle())
	if !dayOf(at).Equal(dayOf(now.In(at.Location()))) {
		format = "%a " + format
	}
	return names.Format(format, at)
}

// shownTimeOfDay is at as the clock shows it, or, with the error why it
// cannot, as a 24-hour time.
func shownTimeOfDay(names *glibclocale.Time, s store, at, now time.Time) (string, error) {
	text, err := timeOfDayText(names, s, at, now)
	if err != nil {
		return daytime.Of(at).String(), err
	}
	return text, nil
}

func dayOf(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

func (c *clockCard) tick() {
	if c.closed {
		return
	}
	now := c.k.clock.Now()
	date, clock, err := formatClock(c.names, c.k.store, now)
	c.date.SetText(date)
	c.clock.SetText(clock)
	c.date.SetVisible(err == nil)
	c.clock.SetVisible(err == nil)
	c.problem.Result(locale.T().Get("settings-date-clock-unformattable"), err)
	next := now.Truncate(time.Minute).Add(time.Minute).Sub(now)
	c.stop = c.k.clock.AfterFunc(next, func() { c.k.invoke(c.tick) })
}

func zoneLine(zone string, now time.Time) (string, error) {
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return "", fmt.Errorf("read the time zone %q: %w", zone, err)
	}
	return i18n.Detail(zone, utcOffset(now.In(loc))), nil
}

func syncKey(ntp, synchronized bool) string {
	switch {
	case !ntp:
		return "settings-date-sync-manual"
	case synchronized:
		return "settings-date-sync-done"
	default:
		return "settings-date-sync-waiting"
	}
}

func (c *clockCard) showSystem(zone string, ntp, synchronized bool) {
	t := locale.T()
	line, err := zoneLine(zone, c.k.clock.Now())
	c.zone.SetText(line)
	c.zone.SetVisible(zone != "" && err == nil)
	c.zoneProblem.Result(t.Get("settings-date-zone-unknown", i18n.Str("zone", zone)), err)
	c.sync.SetText(t.Get(syncKey(ntp, synchronized)))
	c.sync.SetVisible(true)
}

func (c *clockCard) retick() {
	if c.stop != nil {
		c.stop()
	}
	c.tick()
}

func (c *clockCard) close() {
	c.closed = true
	if c.stop != nil {
		c.stop()
	}
}
