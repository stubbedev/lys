package sleepreport_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	"github.com/stubbedev/lys/lib/desktopnotify"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/power/powerbus"
	"github.com/stubbedev/lys/power/sleep"
	"github.com/stubbedev/lys/shell/service/sleepreport"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

var slept = time.Date(2026, 11, 20, 23, 0, 0, 0, time.UTC)

func night(day int, depth sleep.Depth, drain sleep.Drain) sleep.Report {
	from := slept.Add(time.Duration(day) * 24 * time.Hour)
	return sleep.Report{Slept: from, Woke: from.Add(8 * time.Hour), Depth: depth, Drain: drain}
}

type sent struct{ summary, body string }

type notifier struct{ sent chan sent }

func (n *notifier) Send(_ context.Context, m desktopnotify.Notice) (uint32, error) {
	summary, body := m.Summary, m.Body
	n.sent <- sent{summary, body}
	return 1, nil
}

type rig struct {
	bus     *dbustest.Bus
	server  *sleep.Server
	release func()
	n       *notifier
}

func (r *rig) serve(t *testing.T, reports []sleep.Report) {
	t.Helper()
	conn := r.bus.Conn(t)
	s, unexport, err := sleep.Export(conn, reports)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(unexport)
	r.server, r.release = s, dbusxtest.Own(t, conn, powerbus.Name)
}

func (r *rig) publish(t *testing.T, reports []sleep.Report) {
	t.Helper()
	r.server.Publish(reports)
}

func start(t *testing.T, initial []sleep.Report) (*rig, *sleepreport.Monitor) {
	t.Helper()
	r := &rig{bus: dbustest.Start(t), n: &notifier{sent: make(chan sent, 8)}}
	r.serve(t, initial)
	m := sleepreport.Follow(r.bus.Conn(t), func(err error) { t.Error(err) })
	t.Cleanup(func() {
		if err := m.Close(); err != nil {
			t.Error(err)
		}
	})
	waittest.Until(t, func() bool { _, running := m.Value(); return running }, "the first reports")
	announce := sleepreport.Announcing(m)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		announce(ctx, r.n)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	return r, m
}

func noSend(t *testing.T, n *notifier) {
	t.Helper()
	select {
	case s := <-n.sent:
		t.Errorf("told of %+v", s)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestAShallowSleepThatDrainedTheBatteryIsToldOfOnce(t *testing.T) {
	old := night(0, sleep.Measured(0.4), sleep.Drew(2000))
	r, m := start(t, []sleep.Report{old})
	bad := night(1, sleep.Measured(0.4), sleep.Drew(1400))
	bad.Blockers, bad.Wake = []string{"USB2PLL_OFF_STS"}, sleep.Woken("PNP0C0D:00", "rtc0")
	r.publish(t, []sleep.Report{old, bad})
	got := waittest.For(t, r.n.sent, "the notification")
	if got.summary != shelllocale.T("battery-sleep-drained") {
		t.Errorf("summary %q", got.summary)
	}
	want := shelllocale.T("battery-sleep-drained-body", i18n.Str("watts", "1.4"), i18n.Str("hours", "8.0"), i18n.Str("percent", "40")) + "\n" +
		shelllocale.T("battery-sleep-blocked", i18n.Str("sources", "USB2PLL_OFF_STS")) + "\n" +
		shelllocale.T("battery-sleep-woken", i18n.Str("sources", "PNP0C0D:00, rtc0"))
	if got.body != want {
		t.Errorf("body %q, want %q", got.body, want)
	}
	r.publish(t, []sleep.Report{old, bad})
	r.release()
	waittest.Until(t, func() bool { _, running := m.Value(); return running == false }, "lys-power gone")
	r.serve(t, []sleep.Report{old, bad})
	waittest.Until(t, func() bool { v, running := m.Value(); return running && len(v) == 2 }, "lys-power back")
	noSend(t, r.n)
}

func TestAGoodOrUnjudgedSleepRaisesNothing(t *testing.T) {
	r, _ := start(t, nil)
	deep := night(0, sleep.Measured(1), sleep.Drew(90))
	onAC := night(1, sleep.Measured(0.4), sleep.Drain{})
	unmeasured := night(2, sleep.Unmeasured(), sleep.Drew(3000))
	r.publish(t, []sleep.Report{deep})
	r.publish(t, []sleep.Report{deep, onAC})
	r.publish(t, []sleep.Report{deep, onAC, unmeasured})
	noSend(t, r.n)
}

func TestTheFirstReportsAreNotNews(t *testing.T) {
	var seen sleepreport.Seen
	bad := night(0, sleep.Measured(0.4), sleep.Drew(1400))
	seen, told := seen.Step([]sleep.Report{bad})
	if len(told) != 0 {
		t.Fatalf("a sleep from before the shell started was told of: %+v", told)
	}
	if _, told := seen.Step([]sleep.Report{bad}); len(told) != 0 {
		t.Errorf("the same sleep was told of again: %+v", told)
	}
	later := night(1, sleep.Measured(0.4), sleep.Drew(1400))
	if _, told := seen.Step([]sleep.Report{bad, later}); len(told) != 1 || !told[0].Slept.Equal(later.Slept) {
		t.Errorf("a new sleep that drained is told alone: %+v", told)
	}
	var empty sleepreport.Seen
	empty, _ = empty.Step(nil)
	if _, told := empty.Step([]sleep.Report{later}); len(told) != 1 {
		t.Errorf("the first sleep after an empty list was told as %+v", told)
	}
}

func split(day int, first, second sleep.Report) (sleep.Report, sleep.Report) {
	from := slept.Add(time.Duration(day) * 24 * time.Hour)
	first.Slept, first.Woke = from, from.Add(6*time.Hour)
	second.Slept, second.Woke = from.Add(6*time.Hour+time.Minute), from.Add(8*time.Hour)
	return first, second
}

func TestEveryReportPublishedTogetherIsJudgedOnItsOwn(t *testing.T) {
	old := night(0, sleep.Measured(1), sleep.Drew(90))
	var seen sleepreport.Seen
	seen, _ = seen.Step([]sleep.Report{old})
	cases := []struct {
		name          string
		first, second sleep.Report
		want          int
	}{
		{"the long first stretch drained", night(0, sleep.Measured(0.4), sleep.Drew(1400)), night(0, sleep.Measured(1), sleep.Drew(90)), 1},
		{"both drained", night(0, sleep.Measured(0.4), sleep.Drew(1400)), night(0, sleep.Measured(0.4), sleep.Drew(1200)), 2},
		{"neither drained", night(0, sleep.Measured(1), sleep.Drew(90)), night(0, sleep.Measured(0.4), sleep.Drain{}), 0},
	}
	for _, c := range cases {
		first, second := split(1, c.first, c.second)
		next, told := seen.Step([]sleep.Report{old, first, second})
		if len(told) != c.want {
			t.Errorf("%s: told %d, want %d: %+v", c.name, len(told), c.want, told)
		}
		if len(told) > 0 && !told[0].Slept.Equal(first.Slept) {
			t.Errorf("%s: first told %+v, want the first stretch", c.name, told[0])
		}
		if _, again := next.Step([]sleep.Report{old, first, second}); len(again) != 0 {
			t.Errorf("%s: told again %+v", c.name, again)
		}
	}
}

func TestAFailedHibernationsTwoReportsAreBothToldOfOnce(t *testing.T) {
	old := night(0, sleep.Measured(1), sleep.Drew(90))
	r, m := start(t, []sleep.Report{old})
	first, second := split(1, night(0, sleep.Measured(0.4), sleep.Drew(1400)), night(0, sleep.Measured(0.4), sleep.Drew(1200)))
	r.publish(t, []sleep.Report{old, first, second})
	for _, want := range []sleep.Report{first, second} {
		got := waittest.For(t, r.n.sent, "a notification")
		_, body := sleepreport.Message(want)
		if got.body != body {
			t.Errorf("body %q, want %q", got.body, body)
		}
	}
	r.release()
	waittest.Until(t, func() bool { _, running := m.Value(); return !running }, "lys-power gone")
	r.serve(t, []sleep.Report{old, first, second})
	waittest.Until(t, func() bool { v, running := m.Value(); return running && len(v) == 3 }, "lys-power back")
	noSend(t, r.n)
}

func TestASleepThePlatformNeverEnteredDeepInSaysSo(t *testing.T) {
	r := night(0, sleep.Measured(0), sleep.Drew(1400))
	_, body := sleepreport.Message(r)
	want := shelllocale.T("battery-sleep-never-deep-body", i18n.Str("watts", "1.4"), i18n.Str("hours", "8.0"))
	if body != want {
		t.Errorf("body %q, want %q: a platform that never entered a deep state was measured, not unmeasured", body, want)
	}
}

func TestASleepOnAMachineWithNoIdleDriverSaysWhyItCouldNotGoDeep(t *testing.T) {
	r := night(0, sleep.NoIdleDriver(), sleep.Drew(1400))
	_, body := sleepreport.Message(r)
	want := shelllocale.T("battery-sleep-no-idle-body", i18n.Str("watts", "1.4"), i18n.Str("hours", "8.0"))
	if body != want {
		t.Errorf("body %q, want %q: a machine whose CPUs have no idle driver did not fail to go deep", body, want)
	}
	if body == shelllocale.T("battery-sleep-never-deep-body", i18n.Str("watts", "1.4"), i18n.Str("hours", "8.0")) {
		t.Error("a machine with no idle driver is reported as one that tried and failed")
	}
}

func TestASleepOnAMachineWithoutAnIdleDriverIsToldOf(t *testing.T) {
	old := night(0, sleep.Measured(1), sleep.Drew(90))
	r, _ := start(t, []sleep.Report{old})
	bad := night(1, sleep.NoIdleDriver(), sleep.Drew(1400))
	r.publish(t, []sleep.Report{old, bad})
	got := waittest.For(t, r.n.sent, "the notification")
	if _, body := sleepreport.Message(bad); got.body != body {
		t.Errorf("body %q, want %q: a machine that cannot go deep still drains the battery", got.body, body)
	}
	onAC := night(2, sleep.NoIdleDriver(), sleep.Drain{})
	r.publish(t, []sleep.Report{old, bad, onAC})
	noSend(t, r.n)
}

func TestABlockerIsNamedOnlyWhenThePlatformCouldHaveGoneDeep(t *testing.T) {
	triedAndFailed := night(0, sleep.NeverDeep("S0i2.0"), sleep.Drew(1400))
	triedAndFailed.Blockers = []string{"XHCI_D3_STS", "PSF0"}
	if _, body := sleepreport.Message(triedAndFailed); !strings.Contains(body, shelllocale.T("battery-sleep-blocked", i18n.Str("sources", "XHCI_D3_STS, PSF0"))) {
		t.Errorf("a sleep that tried and failed reads %q, want the elements that kept it shallow", body)
	}
	for _, depth := range []sleep.Depth{sleep.NoIdleDriver(), sleep.Unmeasured()} {
		r := night(0, depth, sleep.Drew(1400))
		r.Blockers = []string{"XHCI_D3_STS", "PSF0"}
		_, body := sleepreport.Message(r)
		if strings.Contains(body, "XHCI_D3_STS") || strings.Contains(body, "PSF0") {
			t.Errorf("a %s sleep names blockers it cannot have been kept by: %q", depth, body)
		}
	}
}

func TestASleepThatHibernatedSaysHowLongBesideThePhaseJudged(t *testing.T) {
	r := night(0, sleep.Measured(0.4), sleep.Drew(1400))
	r.Woke = r.Slept.Add(time.Hour)
	r.Hibernated = 160 * time.Minute
	_, body := sleepreport.Message(r)
	want := shelllocale.T("battery-sleep-drained-body", i18n.Str("watts", "1.4"), i18n.Str("hours", "1.0"), i18n.Str("percent", "40")) + "\n" +
		shelllocale.T("battery-sleep-hibernated", i18n.Str("hours", "2.7"))
	if body != want {
		t.Errorf("body %q, want %q: the s2idle hour judged, then the hibernation beside it", body, want)
	}
	if strings.Contains(body, "3.7") || strings.Contains(body, "0.7") {
		t.Errorf("body %q averages the hibernation into the phase judged", body)
	}
	fresh := night(1, sleep.Measured(0.4), sleep.Drew(1400))
	if _, body := sleepreport.Message(fresh); strings.Contains(body, shelllocale.T("battery-sleep-hibernated", i18n.Str("hours", "0.0"))) {
		t.Errorf("a sleep that did not hibernate reads %q", body)
	}
}

func TestAWakeNoSourceAccountsForIsToldOf(t *testing.T) {
	named := night(0, sleep.Measured(0.4), sleep.Drew(1400))
	named.Wake = sleep.Woken("PNP0C0D:00")
	if _, body := sleepreport.Message(named); !strings.HasSuffix(body, shelllocale.T("battery-sleep-woken", i18n.Str("sources", "PNP0C0D:00"))) {
		t.Errorf("a sleep the lid woke reads %q, want it to name the lid", body)
	}
	unaccounted := night(1, sleep.Measured(0), sleep.Drew(1400))
	unaccounted.Wake = sleep.Unaccounted()
	if _, body := sleepreport.Message(unaccounted); !strings.HasSuffix(body, shelllocale.T("battery-sleep-woken-unaccounted")) {
		t.Errorf("a sleep no counted source woke reads %q, want it to say so", body)
	}
	unnamed := night(2, sleep.Measured(0.4), sleep.Drew(1400))
	unnamed.Wake = sleep.Unnamed()
	if _, body := sleepreport.Message(unnamed); body != shelllocale.T("battery-sleep-drained-body",
		i18n.Str("watts", "1.4"), i18n.Str("hours", "8.0"), i18n.Str("percent", "40")) {
		t.Errorf("a sleep no source names itself reads %q, want only its drain", body)
	}
}

func TestManyBlockersAreBoundedAndCounted(t *testing.T) {
	r := night(0, sleep.Measured(0.4), sleep.Drew(1400))
	r.Blockers = []string{"XHCI_D3_STS", "USB3_PLL_OFF_STS", "CSE_PGD0_PG_STS", "AON3_OFF_STS", "PSF0"}
	_, body := sleepreport.Message(r)
	want := shelllocale.T("battery-sleep-blocked-more", i18n.Str("sources", "XHCI_D3_STS, USB3_PLL_OFF_STS, CSE_PGD0_PG_STS"), i18n.Int("count", 2))
	if !strings.HasSuffix(body, want) || strings.Contains(body, "AON3_OFF_STS") {
		t.Errorf("body %q, want it to end with %q and name no blocker past the third", body, want)
	}
	r.Blockers = r.Blockers[:4]
	singular := shelllocale.T("battery-sleep-blocked-more", i18n.Str("sources", "XHCI_D3_STS, USB3_PLL_OFF_STS, CSE_PGD0_PG_STS"), i18n.Int("count", 1))
	if _, body := sleepreport.Message(r); !strings.HasSuffix(body, singular) || singular == want {
		t.Errorf("one blocker left out reads %q, want its own plural %q", body, singular)
	}
	r.Blockers = r.Blockers[:3]
	if _, body := sleepreport.Message(r); !strings.HasSuffix(body, shelllocale.T("battery-sleep-blocked", i18n.Str("sources", "XHCI_D3_STS, USB3_PLL_OFF_STS, CSE_PGD0_PG_STS"))) {
		t.Errorf("three blockers read %q, want all named with no count", body)
	}
}

func TestAnySleepIsDescribedAndOnlyADrainedOneTitledSo(t *testing.T) {
	deep := night(0, sleep.Measured(0.95), sleep.Drew(90))
	deep.Wake = sleep.Woken("PNP0C0D:00")
	if got := sleepreport.Title(deep); got != shelllocale.T("battery-sleep-report") {
		t.Errorf("a deep sleep is titled %q", got)
	}
	want := shelllocale.T("battery-sleep-slept-deep", i18n.Str("hours", "8.0"), i18n.Str("percent", "95")) + "\n" +
		shelllocale.T("battery-sleep-woken", i18n.Str("sources", "PNP0C0D:00"))
	if got := sleepreport.Describe(deep); got != want {
		t.Errorf("a deep sleep reads %q, want %q", got, want)
	}
	if got, want := sleepreport.Describe(night(1, sleep.Unmeasured(), sleep.Drain{})), shelllocale.T("battery-sleep-slept", i18n.Str("hours", "8.0")); got != want {
		t.Errorf("an unmeasured sleep reads %q, want %q", got, want)
	}
	shallow := night(2, sleep.Measured(0.4), sleep.Drew(1400))
	if got := sleepreport.Title(shallow); got != shelllocale.T("battery-sleep-drained") {
		t.Errorf("a drained sleep is titled %q", got)
	}
	if summary, body := sleepreport.Message(shallow); summary != sleepreport.Title(shallow) || body != sleepreport.Describe(shallow) {
		t.Errorf("the notification %q %q is not the report's own", summary, body)
	}
}

func TestTheLastReportIsTheNewestAndNoneBeforeAny(t *testing.T) {
	r, m := start(t, nil)
	if _, ok := m.Last(); ok {
		t.Fatal("a report with none published")
	}
	first, second := night(0, sleep.Measured(1), sleep.Drew(90)), night(1, sleep.Measured(0.4), sleep.Drew(1400))
	r.publish(t, []sleep.Report{first, second})
	waittest.Until(t, func() bool { last, ok := m.Last(); return ok && last.Woke.Equal(second.Woke) }, "the newest report")
	r.release()
	waittest.Until(t, func() bool { _, ok := m.Last(); return !ok }, "no report once lys-power left")
}
