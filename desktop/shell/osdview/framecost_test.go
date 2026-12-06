package osdview

import (
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/treetest"
)

// A volume step repaints the value and the bar alone, at the owner's
// scale through the GPU path's recording, and the frame shows what
// painting the card whole would: the card's own backdrop-filter widened
// every change to the whole card and its blur's reach (75,360 device px
// for a step), where the compositor already blurs behind the surface
// (#777). It counts work, never time.
func TestAVolumeStepRepaintsItsValueAndBar(t *testing.T) {
	treetest.PinFrameClock(t)
	cfg := config.Defaults()
	v := Preview(cfg, treetest.Font(t), Slider("Speakers", VolumeIcon(40, false), 40, false))
	v.Host(apptheme.New(cfg).Sheet)
	size := widget.SizeWithinAsChild(v.Root(), widget.Size{W: 1920, H: 1080})
	d := treetest.NewFrames(treetest.DrawRecorded)
	d.Start(t, v.Root(), size.W, size.H, treetest.ReportSizes[0].Num, render.Color(0))
	d.Settle(t, 4)
	if rest := d.Run(t, "at rest", 4, nil); treetest.Max(rest, func(f treetest.FrameStat) int { return f.Painted }) != 0 {
		t.Fatal("the card at rest repaints; the step below proves nothing")
	}
	v.Apply(Slider("Speakers", VolumeIcon(45, false), 45, false), cfg.Osd)
	step := d.Frame(t)
	changed := d.DeviceRect(v.value.Bounds()).Union(d.DeviceRect(v.bar.Bounds()))
	if step.Painted == 0 || step.Painted > changed.W*changed.H {
		t.Errorf("a volume step paints %d device px, want some and at most the %d of the value and the bar", step.Painted, changed.W*changed.H)
	}
	d.CheckWhole(t)
}
