package widget

import (
	"fmt"
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

// scaleLengths is one set of a widget's lengths at one interface scale.
type scaleLengths map[string]int

// lengthsAt measures at scale 1 and 2 what measure reports under each
// theme.
func lengthsAt(t *testing.T, measure func(t *testing.T, scale int) scaleLengths) [2]scaleLengths {
	t.Helper()
	var out [2]scaleLengths
	for i, scale := range []int{1, 2} {
		func() {
			SetTheme(DarkTheme().WithScale(float64(scale)))
			defer SetTheme(nil)
			out[i] = measure(t, scale)
		}()
	}
	return out
}

// requireTwice fails for every length at scale 2 that is not exactly
// twice its length at scale 1.
func requireTwice(t *testing.T, got [2]scaleLengths) {
	t.Helper()
	for name, one := range got[0] {
		if one <= 0 {
			t.Errorf("%s is %d at scale 1, want a length", name, one)
		}
		if two := got[1][name]; two != 2*one {
			t.Errorf("%s is %d at scale 2, want twice its %d at scale 1", name, two, one)
		}
	}
}

// The toolkit's own lengths in calendars, charts, color choosers,
// swatches, command rows, scrollbars and focus rings are each twice
// their scale-1 length at scale 2.
func TestTheToolkitsLengthsFollowTheThemeScale(t *testing.T) {
	cases := map[string]func(t *testing.T, scale int) scaleLengths{
		"calendar": func(t *testing.T, scale int) scaleLengths {
			c := NewCalendar(TextFace{Font: goldenFace(t), Px: 8 * float64(scale)}, Date{}, Date{})
			c.SetMonths(2)
			arrangeTree(t, c, 1000*scale, 800*scale)
			return scaleLengths{"width": c.Measure(Row, Unknown).Nat, "grid height": c.gridHeight(), "row stride": c.rowStride()}
		},
		"time grid": func(t *testing.T, scale int) scaleLengths {
			g := newDiaryGrid(t, &diary{}, weekDays)
			arrangeTree(t, g, 1000*scale, 800*scale)
			return scaleLengths{"head": g.headH, "day": g.dayH(), "scroll": g.scroll.offY}
		},
		"month grid": func(t *testing.T, scale int) scaleLengths {
			g := NewMonthGrid(diaryText(t), diarySource(t, &diary{}), october(21))
			arrangeTree(t, g, 1000*scale, 812*scale)
			return scaleLengths{"head": g.headH(), "week": g.list.even.rowH}
		},
		"chart": func(t *testing.T, scale int) scaleLengths {
			c := NewChart(goldenFace(t), ChartBar, []string{"a"}, ChartSeries{Name: "s", Values: []float64{1}})
			return scaleLengths{"width": c.Measure(Row, Unknown).Nat, "height": c.Measure(Column, Unknown).Nat}
		},
		"color chooser": func(t *testing.T, scale int) scaleLengths {
			c := NewColorChooser(TextFace{Font: goldenFace(t), Px: 14 * float64(scale)}, render.RGB(10, 20, 30))
			arrangeTree(t, c, 600*scale, 600*scale)
			return scaleLengths{"width": c.Measure(Row, Unknown).Nat, "square": c.sv.W, "strip": c.hueStrip.W, "strip gap": c.alphaStrip.X - c.hueStrip.X - c.hueStrip.W}
		},
		"color swatch": func(t *testing.T, scale int) scaleLengths {
			s := NewColorSwatch(render.RGB(10, 20, 30))
			arrangeTree(t, s, 100*scale, 100*scale)
			return scaleLengths{"side": s.Measure(Row, Unknown).Nat}
		},
		"command row": func(t *testing.T, scale int) scaleLengths {
			c := NewCommandList(TextFace{Font: goldenFace(t), Px: 14 * float64(scale)}, CommandGroup{Heading: "g", Items: []CommandItem{{Label: "item"}}})
			p := c.rows[0].Padding()
			return scaleLengths{"padding x": p.Left, "padding y": p.Top, "gap": c.rows[0].Spacing(), "list padding": c.list.Padding().Top}
		},
		"scrollbar": func(t *testing.T, scale int) scaleLengths {
			s := NewScroll(NewSpacer(10, 1000*scale))
			s.ShowBars, s.VerticalOnly = true, true
			arrangeTree(t, s, 200*scale, 100*scale)
			track, _ := s.vBarGeometry()
			return scaleLengths{"track width": track.W, "gutter": s.view.X + s.view.W - track.X, "view less": 200*scale - s.viewW}
		},
		"focus ring": func(t *testing.T, scale int) scaleLengths {
			b := NewButton(NewSpacer(20*scale, 20*scale), 0, 0)
			arrangeTree(t, b, 100*scale, 100*scale)
			return scaleLengths{"reach": FocusRingRect(b).W - b.Bounds().W}
		},
	}
	for name, measure := range cases {
		t.Run(name, func(t *testing.T) { requireTwice(t, lengthsAt(t, measure)) })
	}
}

// A length the theme already holds at its scale, a chip's gap of half
// the theme's Spacing, is scaled once: twice at scale 2, never four
// times.
func TestALengthFromTheThemeIsScaledOnce(t *testing.T) {
	got := lengthsAt(t, func(t *testing.T, _ int) scaleLengths {
		c := NewChip(goldenFace(t), "a")
		return scaleLengths{"gap": c.row.Spacing()}
	})
	requireTwice(t, got)
	if got[0]["gap"] != DarkTheme().Spacing/2 {
		t.Errorf("the chip's gap is %d at scale 1, want half the theme's spacing %d", got[0]["gap"], DarkTheme().Spacing)
	}
}

// At scale 1 the toolkit's lengths are its constants unchanged.
func TestScaleOneKeepsTheToolkitsLengths(t *testing.T) {
	for _, s := range []*Theme{DarkTheme(), DarkTheme().WithScale(1)} {
		t.Run(fmt.Sprint(s.Scale), func(t *testing.T) {
			SetTheme(s)
			defer SetTheme(nil)
			c := NewChart(goldenFace(t), ChartBar, []string{"a"}, ChartSeries{Name: "s", Values: []float64{1}})
			if got := c.Measure(Row, Unknown).Nat; got != chartWidth {
				t.Errorf("a chart wants %d at scale 1, want %d", got, chartWidth)
			}
			b := NewButton(NewSpacer(20, 20), 0, 0)
			arrangeTree(t, b, 100, 100)
			if got := FocusRingRect(b).W - b.Bounds().W; got != 2*FocusRingWidth {
				t.Errorf("the focus ring reaches %d past the button, want %d", got, 2*FocusRingWidth)
			}
		})
	}
}
