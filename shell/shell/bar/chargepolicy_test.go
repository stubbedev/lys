package bar

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/feed"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/power/charge"
	"github.com/stubbedev/lys/ui/widget"
)

type fakeCharge struct {
	changes feed.Feed[struct{}]

	mu      sync.Mutex
	state   charge.State
	running bool
	full    int
	limits  []charge.Limit
	err     error
}

func (f *fakeCharge) set(st charge.State, running bool) {
	f.mu.Lock()
	f.state, f.running = st, running
	f.mu.Unlock()
	f.changes.Publish(struct{}{})
}

func (f *fakeCharge) Value() (charge.State, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.state, f.running
}

func (f *fakeCharge) Subscribe() (<-chan struct{}, func()) { return f.changes.Subscribe() }

func (f *fakeCharge) ChargeFull(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.full++
	return f.err
}

func (f *fakeCharge) SetLimit(_ context.Context, l charge.Limit) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.limits = append(f.limits, l)
	return f.err
}

func (f *fakeCharge) requests() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.full
}

func clock0830(time.Time) string { return "08:30" }

func TestTheExplanationSaysWhyTheBatteryHoldsOrFills(t *testing.T) {
	at := time.Date(2026, 11, 23, 8, 30, 0, 0, time.UTC)
	cases := map[charge.State]string{
		{Limit: charge.Limit80, Reason: charge.ReasonHolding}:             shelllocale.T("dropdown-battery-hold", i18n.Str("limit", "80")),
		{Limit: charge.Limit85, Reason: charge.ReasonHolding, FullBy: at}: shelllocale.T("dropdown-battery-hold-until", i18n.Str("limit", "85"), i18n.Str("time", "08:30")),
		{Limit: charge.Limit100, Reason: charge.ReasonUnlimited}:          shelllocale.T("dropdown-battery-hold-off"),
		{Limit: charge.Limit80, Reason: charge.ReasonRequested}:           shelllocale.T("dropdown-battery-full-requested"),
		{Limit: charge.Limit80, Reason: charge.ReasonUnplug, FullBy: at}:  shelllocale.T("dropdown-battery-full-unplug", i18n.Str("time", "08:30")),
		{Limit: charge.Limit80, Reason: charge.ReasonEvent, FullBy: at}:   shelllocale.T("dropdown-battery-full-event", i18n.Str("time", "08:30")),
		{Limit: charge.Limit80, Reason: charge.ReasonUnmanaged}:           "",
	}
	for st, want := range cases {
		if got := chargeExplanation(st, clock0830); got != want {
			t.Errorf("%v: %q, want %q", st.Reason, got, want)
		}
	}
	if got := chargeExplanation(charge.State{Limit: charge.Limit80, Reason: charge.ReasonHolding, FullBy: at}, clock0830); !strings.Contains(got, "80") || !strings.Contains(got, "08:30") {
		t.Errorf("the hold reads %q, want the limit and the time", got)
	}
}

func TestHealthHidesWithoutADesignAndNamesItsCycles(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	v := openView(t, ctx, batteryDropdown).(*batteryView)
	dev := presentBattery()
	dev.ChargeCycles = 104
	doOnLoopOf(ctx, func() { v.applyDevice(&dev) })
	if !widget.IsVisible(v.health) || v.healthLabel.Text() != shelllocale.T("dropdown-battery-health-cycles", i18n.Int("cycles", 104)) {
		t.Errorf("health visible %v, caption %q", widget.IsVisible(v.health), v.healthLabel.Text())
	}
	dev.ChargeCycles, dev.Capacity = 0, 0
	doOnLoopOf(ctx, func() { v.applyDevice(&dev) })
	if widget.IsVisible(v.health) {
		t.Error("health shows without a design capacity")
	}
	if v.healthLabel.Text() != shelllocale.T("dropdown-battery-health") {
		t.Errorf("caption without cycles %q", v.healthLabel.Text())
	}
}

func TestTheChargeCardShowsLysPowersPolicyOnly(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	src := &fakeCharge{}
	ctx.Charge = src
	ctx.Battery = newFakeBattery(presentBattery())
	v := openView(t, ctx, batteryDropdown).(*batteryView)
	waitHeadless(t, v.ctx.loop, "the battery page", func() bool { return v.body.Visible() == "battery" })
	onHeadlessLoop(v.ctx.loop, func() bool {
		if widget.IsVisible(v.chargeCard) || !widget.IsVisible(v.chargeUnsupported) {
			t.Error("without lys-power the charge card shows, or the note does not")
		}
		return true
	})

	src.set(charge.State{Limit: charge.Limit90, Reason: charge.ReasonHolding, Dock: charge.DockDocked}, true)
	waitHeadless(t, v.ctx.loop, "the policy shown", func() bool { return widget.IsVisible(v.chargeFull) })
	onHeadlessLoop(v.ctx.loop, func() bool {
		if widget.IsVisible(v.chargeUnsupported) {
			t.Error("the unsupported note shows beside lys-power's policy")
		}
		if want := shelllocale.T("dropdown-battery-hold", i18n.Str("limit", "90")); !slices.Contains(treetest.Labels(v.charge), want) {
			t.Errorf("the card reads %q, want %q", treetest.Labels(v.charge), want)
		}
		v.chargeFull.OnClick()
		return true
	})
	waitHeadless(t, ctx.loop, "the full charge asked for", func() bool { return src.requests() == 1 })

	src.set(charge.State{Limit: charge.Limit90, Reason: charge.ReasonRequested, Dock: charge.DockDocked}, true)
	waitHeadless(t, v.ctx.loop, "the button hidden while charging to full", func() bool { return !widget.IsVisible(v.chargeFull) })

	src.set(charge.State{Limit: charge.Limit90, Reason: charge.ReasonUnmanaged, Dock: charge.DockDocked}, true)
	waitHeadless(t, v.ctx.loop, "the note back for an unmanaged battery", func() bool {
		return !widget.IsVisible(v.chargeCard) && widget.IsVisible(v.chargeUnsupported)
	})
}

func TestAFailedFullChargeSaysWhy(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	src := &fakeCharge{err: errors.New("dev.stubbe.lys.Charge1.Error.NotAuthorized: no")}
	src.set(charge.State{Limit: charge.Limit80, Reason: charge.ReasonHolding, Dock: charge.DockUnknown}, true)
	ctx.Charge = src
	ctx.Battery = newFakeBattery(presentBattery())
	v := openView(t, ctx, batteryDropdown).(*batteryView)
	waitHeadless(t, v.ctx.loop, "the button", func() bool { return widget.IsVisible(v.chargeFull) })
	onHeadlessLoop(v.ctx.loop, func() bool { v.chargeFull.OnClick(); return true })
	waitHeadless(t, v.ctx.loop, "the failure shown", func() bool { return v.chargeFailed.Visible() })
	onHeadlessLoop(v.ctx.loop, func() bool {
		if v.chargeFailed.Title() != shelllocale.T("dropdown-battery-charge-full-failed") || !v.chargeFull.Enabled() {
			t.Errorf("alert %q, button enabled %v", v.chargeFailed.Title(), v.chargeFull.Enabled())
		}
		return true
	})
}
