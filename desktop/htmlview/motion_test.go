package htmlview

import (
	"context"
	"image"
	"image/color"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/imagedecode/imagedecodetest"
)

const hold = 40 * time.Millisecond

var frames = []color.Color{color.NRGBA{R: 0xff, A: 0xff}, color.NRGBA{G: 0xff, A: 0xff}, color.NRGBA{B: 0xff, A: 0xff}}

// played is a document of one GIF of frames, 60x40 at 30,100, opened, and its
// tile.
func played(t *testing.T, loops imagedecodetest.Loops) (*Document, *tile) {
	t.Helper()
	d := prepare(t, `<body style="margin:0">`+paragraph+`<img src="cid:0" style="position:absolute;left:30px;top:100px;width:60px;height:40px">`,
		map[string][]byte{"cid:0": imagedecodetest.GIF(120, 80, loops, hold, frames...)}, oneToOne)
	tile, err := d.tile(place{})
	if err != nil {
		t.Fatal(err)
	}
	landed(t, d)
	landed(t, d)
	return d, tile
}

var view = image.Rect(0, 0, 400, 300)

func step(t *testing.T, d *Document, p Playing) []Box {
	t.Helper()
	boxes, err := d.Step(p)
	if err != nil {
		t.Fatal(err)
	}
	return boxes
}

func TestAMovingPictureStepsThroughItsFramesInItsBoxAlone(t *testing.T) {
	d, tile := played(t, 0)
	box, height := image.Rect(30, 100, 90, 140), d.Height()
	for i := range 7 {
		if got := tile.shown.RGBAAt(60, 120); !near(got, color.RGBAModel.Convert(frames[i%3]).(color.RGBA)) {
			t.Fatalf("after %d steps the picture draws %v", i, got)
		}
		playing := maps.Collect(d.Playing(view))
		if len(playing) != 1 {
			t.Fatalf("%d pictures play", len(playing))
		}
		for p, held := range playing {
			if held != hold {
				t.Errorf("a frame shows for %v, want %v", held, hold)
			}
			if again := landed(t, d); len(again.Boxes) != 0 || again.Relaid {
				t.Errorf("the next frame, decoded before it is due, changed %+v", again)
			}
			version := tile.shown.Version
			boxes := step(t, d, p)
			if want := []Box{{X: 30, Y: 100, W: 60, H: 40}}; !slices.Equal(boxes, want) || tile.shown.Version != version+1 || tile.shown.Dirty != box {
				t.Errorf("a step drew %v again, %v of the tile, want %v alone", boxes, tile.shown.Dirty, want)
			}
		}
	}
	if d.Height() != height {
		t.Errorf("playing made the document %v tall from %v", d.Height(), height)
	}
}

func TestAMovingPictureDrawnSmallShowsEachOfItsFrames(t *testing.T) {
	d := prepare(t, `<body style="margin:0"><img src="cid:0" style="display:block;width:120px;height:80px"><img src="cid:0" style="display:block;width:30px;height:20px">`,
		map[string][]byte{"cid:0": imagedecodetest.GIF(120, 80, 0, hold, frames...)}, oneToOne)
	tile, err := d.tile(place{})
	if err != nil {
		t.Fatal(err)
	}
	landed(t, d)
	landed(t, d)
	for i := range 7 {
		if got := tile.shown.RGBAAt(15, 90); !near(got, color.RGBAModel.Convert(frames[i%3]).(color.RGBA)) {
			t.Errorf("after %d steps the small picture draws %v", i, got)
		}
		for p := range maps.Collect(d.Playing(view)) {
			landed(t, d)
			step(t, d, p)
		}
	}
}

func TestAFrameDueBeforeItIsDecodedShowsAsItLands(t *testing.T) {
	d, tile := played(t, 0)
	for p := range d.Playing(view) {
		if boxes := step(t, d, p); len(boxes) != 0 {
			t.Fatalf("a step to a frame not decoded drew %v", boxes)
		}
	}
	for range d.Playing(view) {
		t.Error("a picture whose frame is late is to be stepped again")
	}
	if got := landed(t, d); len(got.Boxes) != 1 {
		t.Errorf("the late frame drew %v", got.Boxes)
	}
	if got := tile.shown.RGBAAt(60, 120); got.G < 0xf0 {
		t.Errorf("landed late, the picture draws %v", got)
	}
}

func TestAMovingPictureEndsAtItsLastFrame(t *testing.T) {
	d, tile := played(t, 2)
	steps := 0
	for {
		playing := slices.Collect(maps.Keys(maps.Collect(d.Playing(view))))
		if len(playing) == 0 {
			break
		}
		landed(t, d)
		step(t, d, playing[0])
		if steps++; steps > 5 {
			t.Fatal("it plays on")
		}
	}
	if got := tile.shown.RGBAAt(60, 120); steps != 5 || got.B < 0xf0 {
		t.Errorf("played twice it took %d steps and rests at %v", steps, got)
	}
}

func TestAPictureOutsideThePartShownDoesNotPlay(t *testing.T) {
	d, _ := played(t, 0)
	for range d.Playing(image.Rect(0, 0, 400, 100)) {
		t.Error("a picture below what shows plays")
	}
	if d.pictures.running != nil {
		t.Error("its next frame is decoded")
	}
}

func TestAPicturePastTheBudgetOfThoseThatMoveStandsStill(t *testing.T) {
	d := prepare(t, photos(2, "width:60px;height:40px"), map[string][]byte{
		"cid:0": imagedecodetest.GIF(120, 80, 0, hold, frames...), "cid:1": imagedecodetest.GIF(120, 80, 0, hold, frames...),
	}, oneToOne)
	d.pictures.budget.moving = named(t, d, "cid:0").encoded.MovingBytes()
	settle(t, d, 0, 1)
	for d.pictures.running != nil {
		landed(t, d)
	}
	for p := range d.Playing(view) {
		if p.picture != named(t, d, "cid:0") {
			t.Error("the picture past the budget plays")
		}
	}
	if got := len(d.pictures.playing.pictures); got != 1 || named(t, d, "cid:1").shown.pix == nil {
		t.Errorf("%d pictures play, want the one there is room for and the other shown still", got)
	}
}

func TestADocumentDroppedAsItsPicturesPlayHoldsNothingAndPlaysAgain(t *testing.T) {
	d, _ := played(t, 0)
	for range d.Playing(view) {
	}
	landed(t, d)
	if err := d.Drop(); err != nil {
		t.Fatal(err)
	}
	if live := d.mem.Stats().Live; live != 0 {
		t.Errorf("dropped it leaves %d allocations live", live)
	}
	if d.pictures.held != 0 || d.pictures.playing.bytes != 0 || named(t, d, "cid:0").motion.next.pix != nil {
		t.Errorf("dropped it holds %d bytes and %+v", d.pictures.held, d.pictures.playing)
	}
	if err := d.Settle(context.Background(), view); err != nil {
		t.Fatal(err)
	}
	if n := len(maps.Collect(d.Playing(view))); n != 1 {
		t.Errorf("drawn again, %d pictures play", n)
	}
}
