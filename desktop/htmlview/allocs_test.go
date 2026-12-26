package htmlview

import (
	"context"
	"image"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

const (
	dragAllocs    = 64
	hoverAllocs   = 120
	repaintAllocs = 16
	layoutAllocs  = 54_000
)

func TestADragWithinAParagraphAllocatesAtMostItsBudget(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	d := preparedNewsletter(t)
	if _, err := d.Tile(0); err != nil {
		t.Fatal(err)
	}
	if err := d.Press(20, 40, 1, false); err != nil {
		t.Fatal(err)
	}
	ends := [2]float64{300, 400}
	i := 0
	n := testbuild.AllocsPerRun(20, func() {
		i++
		if err := d.Drag(ends[i%2], 50); err != nil {
			t.Fatal(err)
		}
	})
	if n > dragAllocs {
		t.Errorf("a drag that moves the selection and redraws it allocates %v times, past its budget of %d", n, dragAllocs)
	}
}

func TestAHoverOnAndOffALinkAllocatesAtMostItsBudget(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	d := preparedNewsletter(t)
	drawnTile(t, d)
	xs, ys := linkPoints(t, d)
	i := 0
	changed := 0
	n := testbuild.AllocsPerRun(20, func() {
		i++
		_, shown, err := d.Hover(xs[i%2], ys[i%2])
		if err != nil {
			t.Fatal(err)
		}
		if shown {
			changed++
		}
	})
	if changed == 0 {
		t.Fatal("hovering on and off the link never restyled it")
	}
	if n > hoverAllocs {
		t.Errorf("a hover on or off a link restyles and allocates %v times, past its budget of %d", n, hoverAllocs)
	}
}

func TestRepaintingATileAllocatesAtMostItsBudget(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	d := preparedNewsletter(t)
	tile := drawnTile(t, d)
	n := testbuild.AllocsPerRun(5, func() {
		if err := d.draw(place{}, tile, tile.pix.Rect); err != nil {
			t.Fatal(err)
		}
	})
	if n > repaintAllocs {
		t.Errorf("painting a tile again allocates %v times, past its budget of %d", n, repaintAllocs)
	}
}

func TestLayingOutTheNewsletterAllocatesAtMostItsBudget(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	src := Source{HTML: newsletter(), Look: darkTheme}
	host := testHost(t)
	n := testbuild.AllocsPerRun(2, func() {
		if _, err := Prepare(context.Background(), src, host, Viewport{Width: 700, DPR: 2}); err != nil {
			t.Fatal(err)
		}
	})
	if n > layoutAllocs {
		t.Errorf("laying the newsletter out allocates %v times, past its budget of %d", n, layoutAllocs)
	}
}

func TestTilesAreDrawnOffTheGoHeapAndDropFreesThem(t *testing.T) {
	host := testHost(t)
	d, err := Prepare(context.Background(), Source{HTML: newsletter(), Look: darkTheme}, host, Viewport{Width: 700, DPR: 2})
	if err != nil {
		t.Fatal(err)
	}
	if got := host.Memory.Stats(); got.Live != 0 {
		t.Fatalf("a document laid out but not drawn holds %d buffers off the heap", got.Live)
	}
	if err := d.Draw(image.Rect(0, 0, d.DeviceWidth(), 2*tileRows), noFill, func(image.Image, image.Point) {}); err != nil {
		t.Fatal(err)
	}
	if got, want := host.Memory.Stats().Bytes, 2*d.laid.deviceWidth()*tileRows*4; got < want {
		t.Errorf("two drawn tiles hold %d bytes off the heap, want at least %d", got, want)
	}
	if err := d.Drop(); err != nil {
		t.Fatal(err)
	}
	if got := host.Memory.Stats(); got.Live != 0 {
		t.Errorf("dropped, the document still holds %d buffers off the heap", got.Live)
	}
	if _, err := d.Tile(0); err != nil {
		t.Errorf("a dropped document does not draw again: %v", err)
	}
}
