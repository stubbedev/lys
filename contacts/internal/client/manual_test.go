package client

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"testing"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/shell/windowtest"
)

// drawing is a picture of somebody before a wall.
func drawing(t *testing.T, w, h int, over, under color.NRGBA) []byte {
	t.Helper()
	const samples = 4
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), image.NewUniform(over), image.Point{}, draw.Src)
	within := func(x, y, cx, cy, r float64) bool { return (x-cx)*(x-cx)+(y-cy)*(y-cy) < r*r }
	for y := range h {
		for x := range w {
			var covered int
			for i := range samples * samples {
				px := (float64(x) + (float64(i%samples)+0.5)/samples) / float64(w)
				py := (float64(y) + (float64(i/samples)+0.5)/samples) / float64(h)
				if within(px, py, 0.5, 0.4, 0.18) || within(px, py, 0.5, 1.04, 0.38) {
					covered++
				}
			}
			mixed := func(a, b uint8) uint8 {
				return uint8((int(a)*(samples*samples-covered) + int(b)*covered) / (samples * samples))
			}
			img.SetNRGBA(x, y, color.NRGBA{mixed(over.R, under.R), mixed(over.G, under.G), mixed(over.B, under.B), 0xff})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// fewPeople is as many of the village as the list has room for, down to Nora.
func fewPeople(t *testing.T) func(*served) {
	return func(s *served) {
		village(t, drawing)(s)
		away := []string{"Hugo Marin", "Ines Pohl", "Jonas Weber", "Karin Holm", "Liam Doyle"}
		ids := make([]contactsapi.CardID, len(away))
		for i, name := range away {
			ids[i] = s.who(name).ID
		}
		if _, err := s.DeletePeople(t.Context(), ids); err != nil {
			t.Fatal(err)
		}
		s.elsewhere(nora, func(c *contactsapi.Contact) { c.Links = []contactsapi.Field{{Value: "https://lighthouse.example"}} })
	}
}

func TestTheManualShowsTheWindow(t *testing.T) {
	treetest.BundledIcons(t)
	windowtest.ForTheManual(t, func(t *testing.T, name func(string) string, style func(*config.StylingConfig)) {
		hs := newHarness(t, fewPeople(t), setup{style: style, faces: treetest.ShippedFaces(t), around: noras()})
		win := hs.StillFrames(hs.c.Root(), windowWidth, windowHeight)
		win.SetScale(windowtest.ManualScale)
		hs.opens(nora)
		win.Draw()
		win.Within("the window", hs.c.Root())
		hs.Run(func() {
			if at, shown := hs.c.list.list.ItemBounds(0); !shown || at.Y < hs.c.list.list.Bounds().Y {
				t.Errorf("the list begins at %+v, shown: %t", at, shown)
			}
		})
		win.Shot(nil, name("contacts"))
	})
}
