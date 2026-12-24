package lockview

import (
	"testing"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/ui/widget"
)

func TestTheMediaRowShowsATrackAndHidesWithoutOne(t *testing.T) {
	m := NewMediaRow(treetest.Font(t), func() {}, func() {})
	if m.Root.Visible() {
		t.Fatal("a new media row shows before a track")
	}
	m.Set(Track{Title: "Blue in Green", Artist: "Miles Davis", Playing: true, CanPlayPause: true, CanNext: true}, true)
	if !m.Root.Visible() || m.Title.Text() != "Blue in Green" || m.Artist.Text() != "Miles Davis" || !m.Play.Visible() || !m.Next.Visible() {
		t.Errorf("a playing track shows %v, reading %q by %q, play %v, next %v", m.Root.Visible(), m.Title.Text(), m.Artist.Text(), m.Play.Visible(), m.Next.Visible())
	}
	if m.Play.AccessibleName() != shelllocale.T("lock-media-pause") || m.Play.TooltipText() != shelllocale.T("lock-media-pause") {
		t.Errorf("a playing track's button is named %q, tipped %q", m.Play.AccessibleName(), m.Play.TooltipText())
	}
	if got := m.playIcon.Name(); got != symbolic.CirclePause {
		t.Errorf("a playing track's button draws %s, want the circled pause, whose bars read as no 00", got)
	}
	if got := m.Next.Children()[0].(*widget.Icon).Name(); got != symbolic.LysCircleSkipForward {
		t.Errorf("the next button draws %s, want the circled skip of the circled play and pause (#375)", got)
	}
	if m.Next.TooltipText() != shelllocale.T("lock-media-next") {
		t.Errorf("the next button is tipped %q", m.Next.TooltipText())
	}
	m.Set(Track{Title: "So What"}, true)
	if m.Artist.Visible() || m.Play.Visible() || m.Next.Visible() || m.Play.AccessibleName() != shelllocale.T("lock-media-play") {
		t.Errorf("a paused track without artist, play or next shows artist %v, play %v, next %v, button %q", m.Artist.Visible(), m.Play.Visible(), m.Next.Visible(), m.Play.AccessibleName())
	}
	if got := m.playIcon.Name(); got != symbolic.CirclePlay {
		t.Errorf("a paused track's button draws %s, want the circled play beside the circled pause", got)
	}
	m.Set(Track{Title: "So What"}, false)
	if m.Root.Visible() {
		t.Error("the media row stays once nothing plays")
	}
}

func TestTheBatteryChipShowsTheChargeAndHidesWithoutABattery(t *testing.T) {
	b := NewBatteryChip(treetest.Font(t), symbolic.BatteryCharging)
	if b.Root.Visible() {
		t.Fatal("a new battery chip shows before a battery")
	}
	b.Set(BatteryLevel{Percent: 64}, true)
	if !b.Root.Visible() || b.Label.Text() != shelllocale.T("lock-battery", i18n.Str("percent", "64")) || b.Charging.Visible() {
		t.Errorf("a discharging battery shows %v reading %q charging %v", b.Root.Visible(), b.Label.Text(), b.Charging.Visible())
	}
	b.Set(BatteryLevel{Percent: 65, Charging: true}, true)
	if !b.Charging.Visible() {
		t.Error("a charging battery shows no charging icon")
	}
	b.Set(BatteryLevel{}, false)
	if b.Root.Visible() {
		t.Error("a machine without a battery shows the chip")
	}
}
