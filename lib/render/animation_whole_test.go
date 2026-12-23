package render

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"math/rand/v2"
	"runtime"
	"testing"
	"time"

	"github.com/kettek/apng"

	"github.com/stubbedev/lys/lib/testbuild"
)

// wholeAnimation is an animation with every frame decoded and
// composited at once.
type wholeAnimation struct {
	frames []wholeFrame
	loops  int
}

type wholeFrame struct {
	img   *image.RGBA
	delay time.Duration
}

// wholeGIF is a GIF decoded whole by image/gif and every frame of it
// composited: what openGIF has to show.
func wholeGIF(data []byte) (*wholeAnimation, error) {
	g, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	canvas := image.NewRGBA(image.Rect(0, 0, g.Config.Width, g.Config.Height))
	a := &wholeAnimation{loops: gifLoops(g.LoopCount)}
	for i, fr := range g.Image {
		var restore *image.RGBA
		disposal := byte(0)
		if i < len(g.Disposal) {
			disposal = g.Disposal[i]
		}
		if disposal == gif.DisposalPrevious {
			restore = cloneRGBA(canvas)
		}
		draw.Draw(canvas, fr.Bounds(), fr, fr.Bounds().Min, draw.Over)
		d := gifZeroDelay
		if i < len(g.Delay) && g.Delay[i] > 0 {
			d = max(time.Duration(g.Delay[i])*10*time.Millisecond, gifMinDelay)
		}
		a.frames = append(a.frames, wholeFrame{img: cloneRGBA(canvas), delay: d})
		switch disposal {
		case gif.DisposalBackground:
			draw.Draw(canvas, fr.Bounds(), image.Transparent, image.Point{}, draw.Src)
		case gif.DisposalPrevious:
			canvas = restore
		}
	}
	return a, nil
}

// wholeAPNG is an APNG decoded whole and every frame of it composited:
// what openAPNG has to show.
func wholeAPNG(data []byte) (*wholeAnimation, error) {
	p, err := apng.DecodeAll(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if len(p.Frames) == 0 {
		return nil, errors.New("render: apng without frames")
	}
	size := p.Frames[0].Image.Bounds()
	canvas := image.NewRGBA(image.Rect(0, 0, size.Dx(), size.Dy()))
	a := &wholeAnimation{loops: int(p.LoopCount)}
	for _, fr := range p.Frames {
		if fr.IsDefault {
			continue
		}
		r := fr.Image.Bounds().Sub(fr.Image.Bounds().Min).Add(image.Pt(fr.XOffset, fr.YOffset))
		var restore *image.RGBA
		if fr.DisposeOp == apng.DISPOSE_OP_PREVIOUS {
			restore = cloneRGBA(canvas)
		}
		op := draw.Over
		if fr.BlendOp == apng.BLEND_OP_SOURCE {
			op = draw.Src
		}
		draw.Draw(canvas, r, fr.Image, fr.Image.Bounds().Min, op)
		a.frames = append(a.frames, wholeFrame{img: cloneRGBA(canvas), delay: max(time.Duration(fr.GetDelay()*float64(time.Second)), apngMinDelay)})
		switch fr.DisposeOp {
		case apng.DISPOSE_OP_BACKGROUND:
			draw.Draw(canvas, r, image.Transparent, image.Point{}, draw.Src)
		case apng.DISPOSE_OP_PREVIOUS:
			canvas = restore
		}
	}
	if len(a.frames) == 0 {
		return nil, errors.New("render: apng without animation frames")
	}
	return a, nil
}

func cloneRGBA(m *image.RGBA) *image.RGBA {
	c := image.NewRGBA(m.Rect)
	copy(c.Pix, m.Pix)
	return c
}

// randomGIF is a GIF of frames frames of random rects, disposals, delays,
// tables and transparent colors, some interlaced.
func randomGIF(t testing.TB, r *rand.Rand, w, h, frames int) []byte {
	t.Helper()
	g := &gif.GIF{Config: image.Config{Width: w, Height: h}, LoopCount: r.IntN(4) - 1}
	for i := range frames {
		x, y := r.IntN(w), r.IntN(h)
		rect := image.Rect(x, y, x+1+r.IntN(w-x), y+1+r.IntN(h-y))
		if i == 0 || r.IntN(4) == 0 {
			rect = image.Rect(0, 0, w, h)
		}
		pal := make(color.Palette, 2+r.IntN(30))
		for c := range pal {
			pal[c] = color.RGBA{uint8(r.Uint32()), uint8(r.Uint32()), uint8(r.Uint32()), 255}
		}
		if r.IntN(3) > 0 {
			pal[r.IntN(len(pal))] = color.RGBA{}
		}
		p := image.NewPaletted(rect, pal)
		for k := range p.Pix {
			p.Pix[k] = uint8(r.IntN(len(pal)))
		}
		g.Image = append(g.Image, p)
		g.Delay = append(g.Delay, r.IntN(5))
		g.Disposal = append(g.Disposal, byte(r.IntN(4)))
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, g); err != nil {
		t.Fatal(err)
	}
	data := buf.Bytes()
	f := scannedGIF(t, data)
	for _, frame := range f.frames {
		if r.IntN(3) == 0 {
			data[frame.palette.at-1] |= gifIsInterlaced
		}
	}
	return data
}

func scannedGIF(t testing.TB, data []byte) *gifFile {
	t.Helper()
	f, err := scanGIF(&fileScanner{r: bufio.NewReader(bytes.NewReader(data))})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// randomAPNG is an APNG of frames frames of random rects, blends and
// disposals, with a default image that is no frame when still.
func randomAPNG(t testing.TB, r *rand.Rand, w, h, frames int, still bool) []byte {
	t.Helper()
	a := apng.APNG{LoopCount: uint(r.IntN(3))}
	for i := range frames {
		x, y := r.IntN(w), r.IntN(h)
		size := image.Pt(1+r.IntN(w-x), 1+r.IntN(h-y))
		if i == 0 || r.IntN(4) == 0 {
			x, y, size = 0, 0, image.Pt(w, h)
		}
		img := image.NewNRGBA(image.Rectangle{Max: size})
		for k := range img.Pix {
			img.Pix[k] = uint8(r.Uint32())
			if k%4 == 3 {
				img.Pix[k] = [...]uint8{0, 90, 255}[r.IntN(3)]
			}
		}
		a.Frames = append(a.Frames, apng.Frame{
			Image: img, XOffset: x, YOffset: y, IsDefault: still && i == 0,
			DisposeOp: byte(r.IntN(3)), BlendOp: byte(r.IntN(2)),
			DelayNumerator: uint16(r.IntN(9)), DelayDenominator: 100,
		})
	}
	var buf bytes.Buffer
	if err := apng.Encode(&buf, a); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func decodedAnimation(t testing.TB, data []byte) *Animation {
	t.Helper()
	img, err := DecodeImage(data)
	if err != nil {
		t.Fatal(err)
	}
	a, ok := img.(*Animation)
	if !ok {
		t.Fatalf("decoded %T, want an animation", img)
	}
	return a
}

// streamed is data's animation compositing its frames as they show,
// however small it is.
func streamed(t testing.TB, data []byte) *Animation {
	t.Helper()
	a, err := decodedStreaming(data)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func decodedStreaming(data []byte) (*Animation, error) {
	frames, err := openAnimation(data)
	if err != nil {
		return nil, err
	}
	a, err := frames.open()
	if err != nil {
		return nil, err
	}
	return a, a.check()
}

func samePixels(got image.Image, want *image.RGBA) error {
	img := rgbaOf(got)
	if img == nil || img.Rect != want.Rect {
		return fmt.Errorf("a %T of %v, want %v", got, got.Bounds(), want.Rect)
	}
	if !bytes.Equal(img.Pix, want.Pix) {
		for k := range want.Pix {
			if img.Pix[k] != want.Pix[k] {
				return fmt.Errorf("byte %d is %d, want %d", k, img.Pix[k], want.Pix[k])
			}
		}
	}
	return nil
}

// Every frame shows the pixels, delay and plays it does decoded whole,
// for every disposal and blend, played over two loops, prepared ahead or
// not, sought at random and read by a decoder, whether the animation
// holds its frames or composites them.
func TestAnimationShowsWhatDecodingItWholeShows(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for n := range 120 {
		w, h, frames := 1+r.IntN(40), 1+r.IntN(40), 2+r.IntN(9)
		var data []byte
		var want *wholeAnimation
		var err error
		if n%2 == 0 {
			data = randomGIF(t, r, w, h, frames)
			want, err = wholeGIF(data)
		} else {
			data = randomAPNG(t, r, w, h, frames+1, n%4 == 1)
			want, err = wholeAPNG(data)
		}
		if err != nil {
			t.Fatal(err)
		}
		for name, a := range map[string]*Animation{"held": decodedAnimation(t, data), "streamed": streamed(t, data)} {
			if (a.Frames() == nil) != (name == "streamed") {
				t.Fatalf("animation %d, %s, holds %d frames", n, name, len(a.Frames()))
			}
			if a.Len() != len(want.frames) || a.Loops() != want.loops {
				t.Fatalf("animation %d, %s: %d frames %d plays, want %d and %d", n, name, a.Len(), a.Loops(), len(want.frames), want.loops)
			}
			var order []int
			for range 2 {
				for i := range want.frames {
					order = append(order, i)
				}
			}
			for range 20 {
				order = append(order, r.IntN(a.Len()))
			}
			plain, ahead, reader := a.Player(), a.Player(), a.Decoder()
			for k, i := range order {
				if a.Delay(i) != want.frames[i].delay {
					t.Errorf("animation %d, %s: frame %d shows %v, want %v", n, name, i, a.Delay(i), want.frames[i].delay)
				}
				for what, p := range map[string]*AnimationPlayer{"played": plain, "prepared": ahead} {
					got, err := p.Frame(i)
					if err == nil {
						err = samePixels(got, want.frames[i].img)
					}
					if err != nil {
						t.Fatalf("animation %d, %s, %s: step %d, frame %d: %v", n, name, what, k, i, err)
					}
				}
				if k+1 < len(order) && r.IntN(4) > 0 {
					shown, _ := ahead.Frame(i)
					ahead.Prepare(order[k+1])()
					if err := samePixels(shown, want.frames[i].img); err != nil {
						t.Fatalf("animation %d, %s: preparing frame %d changed frame %d on show: %v", n, name, order[k+1], i, err)
					}
				}
				got, err := reader.Frame(i)
				if err == nil {
					err = samePixels(got, want.frames[i].img)
				}
				if err != nil {
					t.Fatalf("animation %d, %s, read: step %d, frame %d: %v", n, name, k, i, err)
				}
			}
		}
	}
}

// A damaged file is an animation exactly when decoding it whole is, with
// the same pixels, and otherwise decodes as the still picture it was.
func TestADamagedAnimationDecodesAsItDidWhole(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	accepted, refused := 0, 0
	for n := range 1000 {
		gifs := n%2 == 0
		var data []byte
		if gifs {
			data = randomGIF(t, r, 1+r.IntN(9), 1+r.IntN(9), 2+r.IntN(3))
		} else {
			data = randomAPNG(t, r, 1+r.IntN(9), 1+r.IntN(9), 2+r.IntN(3), n%4 == 1)
		}
		switch r.IntN(4) {
		case 0:
			data = data[:r.IntN(len(data))]
		case 1:
			at := r.IntN(len(data))
			data = append(data[:at:at], data[min(at+1+r.IntN(3), len(data)):]...)
		default:
			data[r.IntN(len(data))] ^= 1 << r.IntN(8)
		}
		want, wantErr := wholeGIF(data)
		if !gifs {
			want, wantErr = wholeAPNG(data)
		}
		a, err := decodedStreaming(data)
		if ok := wantErr == nil && len(want.frames) > 1; ok != (err == nil) {
			t.Fatalf("file %d: decoded whole %v, as frames %v\n%x", n, wantErr, err, data)
		}
		if err != nil {
			refused++
			continue
		}
		accepted++
		p := a.Player()
		for i, f := range want.frames {
			got, err := p.Frame(i)
			if err == nil {
				err = samePixels(got, f.img)
			}
			if err != nil || a.Delay(i) != f.delay {
				t.Fatalf("file %d, frame %d shown %v, want %v: %v", n, i, a.Delay(i), f.delay, err)
			}
		}
	}
	if accepted < 100 || refused < 100 {
		t.Errorf("%d files decoded and %d did not: the damage tests nothing", accepted, refused)
	}
}

// bigGIF and bigAPNG are animations of frames w x h frames, each a
// moving pattern, those past the first disposed as disposal says.
func bigGIF(t testing.TB, w, h, frames int, disposal byte) []byte {
	t.Helper()
	pal := color.Palette{color.RGBA{A: 255}, red, green, blue}
	g := &gif.GIF{Config: image.Config{Width: w, Height: h}}
	for i := range frames {
		m := image.NewPaletted(image.Rect(0, 0, w, h), pal)
		for k := range m.Pix {
			m.Pix[k] = uint8((k%w/20 + k/w/20 + i) % 4)
		}
		g.Image, g.Delay, g.Disposal = append(g.Image, m), append(g.Delay, 5), append(g.Disposal, disposal*byte(min(i, 1)))
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, g); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func bigAPNG(t testing.TB, w, h, frames int, disposal byte) []byte {
	t.Helper()
	var a apng.APNG
	for i := range frames {
		m := image.NewNRGBA(image.Rect(0, 0, w, h))
		for k := range w * h {
			copy(m.Pix[4*k:], []byte{uint8(k % w / 20 * 9), uint8(k / w / 20 * 9), uint8(9 * i), 200})
		}
		a.Frames = append(a.Frames, apng.Frame{Image: m, DelayNumerator: 5, DelayDenominator: 100, DisposeOp: disposal * byte(min(i, 1)), BlendOp: apng.BLEND_OP_OVER})
	}
	var buf bytes.Buffer
	if err := apng.Encode(&buf, a); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func liveHeap() int {
	runtime.GC()
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return int(m.HeapAlloc)
}

// An animation holds its first frame however many it has, and a player
// adds a fixed number of canvases over two loops: neither grows with
// the frames.
func TestAnAnimationHoldsAFewCanvases(t *testing.T) {
	const w, h, canvas = 480, 270, 4 * 480 * 270
	const slack = 128 << 10
	for _, c := range []struct {
		name             string
		data             []byte
		frames, canvases int
	}{
		{"gif, 12 frames", bigGIF(t, w, h, 12, gif.DisposalNone), 12, 3},
		{"gif, 60 frames", bigGIF(t, w, h, 60, gif.DisposalNone), 60, 3},
		{"gif, 60 frames restoring", bigGIF(t, w, h, 60, gif.DisposalPrevious), 60, 4},
		{"apng, 12 frames", bigAPNG(t, w, h, 12, apng.DISPOSE_OP_NONE), 12, 3},
		{"apng, 36 frames", bigAPNG(t, w, h, 36, apng.DISPOSE_OP_NONE), 36, 3},
	} {
		decoded, playing := playingHeap(t, c.data, c.frames)
		t.Logf("%s: file %d bytes, live %d decoded, %d playing", c.name, len(c.data), decoded, playing)
		if decoded > canvas+slack {
			t.Errorf("%s: %d bytes live decoded, want its first frame's %d", c.name, decoded, canvas)
		}
		if want := c.canvases * canvas; playing > want+slack || playing < want {
			t.Errorf("%s: %d bytes live playing, want %d canvases' %d", c.name, playing, c.canvases, want)
		}
	}
}

// playingHeap is the live heap data's animation adds, beside data, once
// decoded and once a player has played it twice.
//
//go:noinline
func playingHeap(t *testing.T, data []byte, frames int) (decoded, playing int) {
	before := liveHeap()
	a := decodedAnimation(t, data)
	decoded = liveHeap() - before
	if want := len(a.First().Pix) + len(data); a.PixelBytes() != want {
		t.Errorf("an animation of %d frames costs a cache %d bytes, want its first frame and file, %d", frames, a.PixelBytes(), want)
	}
	p := a.Player()
	for i := range 2 * frames {
		if _, err := p.Frame(i % frames); err != nil {
			t.Fatal(err)
		}
		p.Prepare((i + 1) % frames)()
	}
	playing = liveHeap() - before
	runtime.KeepAlive(p)
	runtime.KeepAlive(data)
	return decoded, playing
}

// Playing decodes each frame once a loop, and the first, which the
// animation holds, never; showing one frame again decodes nothing, and a
// seek starts at the nearest frame that needs none before it.
func TestPlayingDecodesEachFrameOnce(t *testing.T) {
	const frames = 20
	step := func(p *AnimationPlayer, i, want int, what string) {
		t.Helper()
		before := p.Decoded()
		if _, err := p.Frame(i); err != nil {
			t.Fatal(err)
		}
		if got := p.Decoded() - before; got != want {
			t.Errorf("%s decoded %d frames, want %d", what, got, want)
		}
	}
	over := streamed(t, bigAPNG(t, 64, 48, frames, apng.DISPOSE_OP_NONE))
	p := over.Player()
	for loop := range 2 {
		for i := range frames {
			step(p, i, 0, fmt.Sprintf("loop %d, frame %d", loop, i))
			step(p, i, 0, "a repaint")
			if i+1 < frames {
				before := p.Decoded()
				p.Prepare(i + 1)()
				p.Prepare(i + 1)()
				if got := p.Decoded() - before; got != 1 {
					t.Errorf("preparing frame %d twice decoded %d, want 1", i+1, got)
				}
				step(p, i+1, 0, "a prepared frame")
			}
		}
	}
	step(p, 12, 12, "a seek back over frames drawn over each other")
	step(p, 15, 3, "a seek ahead")

	whole := streamed(t, bigGIF(t, 64, 48, frames, gif.DisposalNone)).Player()
	step(whole, 12, 1, "a seek to a frame covering the canvas")
	step(whole, 5, 1, "a seek back to one")
	cleared := streamed(t, bigAPNG(t, 64, 48, frames, apng.DISPOSE_OP_BACKGROUND)).Player()
	step(cleared, 9, 1, "a seek to a frame on a cleared canvas")
	step(cleared, 14, 1, "a seek past frames that clear themselves")
	restored := streamed(t, bigAPNG(t, 64, 48, frames, apng.DISPOSE_OP_PREVIOUS)).Player()
	step(restored, 9, 1, "a seek past frames that restore what they covered")
	step(restored, 3, 1, "a seek back past them")
}

// Work to prepare a frame that comes after the frame it was for was
// shown, or another asked for, does nothing: it never takes a player
// back.
func TestLatePreparationDoesNothing(t *testing.T) {
	p := streamed(t, bigAPNG(t, 64, 48, 12, apng.DISPOSE_OP_NONE)).Player()
	show := func(i int) {
		t.Helper()
		if _, err := p.Frame(i); err != nil {
			t.Fatal(err)
		}
	}
	show(1)
	late := p.Prepare(2)
	show(2)
	show(3)
	late()
	superseded := p.Prepare(4)
	next := p.Prepare(5)
	superseded()
	if n := p.Decoded(); n != 3 {
		t.Errorf("showing 3 frames with none prepared in time decoded %d", n)
	}
	next()
	show(5)
	if n := p.Decoded(); n != 5 {
		t.Errorf("going on to frame 5 decoded %d frames in all, want 5", n)
	}
}

// An animation keeps every frame when they take less than its file and
// the canvases playing holds, or are small, and lets go of the file.
func TestAnAnimationHoldsItsFramesWhenThatIsLess(t *testing.T) {
	canvas := uint64(4 * 480 * 270)
	for _, c := range []struct {
		name          string
		w, h          int
		frames, bytes int
		keeps         bool
	}{
		{"small", 64, 64, 32, 0, true},
		{"just past small", 64, 64, 33, 0, false},
		{"few frames", 480, 270, playingCanvases, 0, true},
		{"one more", 480, 270, playingCanvases + 1, 0, false},
		{"a file as large as its frames", 480, 270, 60, 56 * int(canvas), true},
		{"a smaller file", 480, 270, 60, 56*int(canvas) - 1, false},
	} {
		l := animationLayout{canvas: image.Pt(c.w, c.h), steps: make([]animationStep, c.frames)}
		if got := l.keepsEveryFrame(c.bytes); got != c.keeps {
			t.Errorf("%s: keeps every frame %v, want %v", c.name, got, c.keeps)
		}
	}
}

// A player's composited frames share one identity at rising versions, and
// each names what changed since the one before, so a renderer holding
// that needs no more.
func TestAPlayerNamesWhatAFrameChanged(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	for n := range 60 {
		data := randomGIF(t, r, 24, 16, 8)
		if n%2 == 1 {
			data = randomAPNG(t, r, 24, 16, 8, false)
		}
		a := streamed(t, data)
		p := a.Player()
		held := image.NewRGBA(a.Bounds())
		version, id := uint64(0), ImageID(0)
		for k := range 3 * a.Len() {
			i := k % a.Len()
			if k > 2*a.Len() {
				i = r.IntN(a.Len())
			}
			got, err := p.Frame(i)
			if err != nil {
				t.Fatal(err)
			}
			v, ok := got.(VersionedImage)
			if still, first := got.(StillImage); first != (i == 0) || first && still != a.First() {
				t.Fatalf("frame %d is a %T, want the first frame alone the animation's own", i, got)
			}
			if !ok || v.Version == version {
				continue
			}
			if id != 0 && v.ID != id || v.Version < version {
				t.Fatalf("frame %d is raster %d at version %d after %d at %d", i, v.ID, v.Version, id, version)
			}
			area := v.Rect
			if v.DirtySince == version && !v.Dirty.Empty() {
				area = v.Dirty
			}
			copyRect(held, v.RGBA, area)
			version, id = v.Version, v.ID
			if err := samePixels(held, v.RGBA); err != nil {
				t.Fatalf("animation %d, frame %d: outside the %v it says changed: %v", n, i, area, err)
			}
		}
	}
}

// A frame's pixels stay while a recording that may draw it is open, and
// its raster is used again once none is.
func TestAPlayerReusesARasterOnceNothingDrawsIt(t *testing.T) {
	data := bigGIF(t, 64, 48, 12, gif.DisposalNone)
	want, err := wholeGIF(data)
	if err != nil {
		t.Fatal(err)
	}
	p := streamed(t, data).Player()
	release := Hold()
	var shown []image.Image
	for i := range 6 {
		img, err := p.Frame(i)
		if err != nil {
			t.Fatal(err)
		}
		shown = append(shown, img)
	}
	for i, img := range shown {
		if err := samePixels(img, want.frames[i].img); err != nil {
			t.Errorf("frame %d changed under an open recording: %v", i, err)
		}
	}
	release()
	rasters := map[*image.RGBA]bool{}
	for i := range 24 {
		img, err := p.Frame(1 + i%11)
		if err != nil {
			t.Fatal(err)
		}
		rasters[rgbaOf(img)] = true
	}
	if len(rasters) > playingCanvases {
		t.Errorf("playing went through %d rasters, want at most %d", len(rasters), playingCanvases)
	}
}

// Playing a GIF allocates a few small objects a frame and never a
// canvas.
func TestPlayingAGIFAllocatesNoCanvas(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	const frames = 12
	p := streamed(t, bigGIF(t, 480, 270, frames, gif.DisposalPrevious)).Player()
	play := func() {
		for i := range frames {
			if _, err := p.Frame(i); err != nil {
				t.Fatal(err)
			}
			p.Prepare((i + 1) % frames)()
		}
	}
	got := testbuild.AllocatedAfter(play, play)
	t.Logf("%d frames: %d objects, %d bytes", frames, got.Mallocs, got.Bytes)
	if got.Bytes > frames*512 || got.Mallocs > frames*6 {
		t.Errorf("playing %d frames allocated %d objects and %d bytes", frames, got.Mallocs, got.Bytes)
	}
}

// A frame control with no image data is no animation, and shows as the
// still picture.
func TestAnAPNGFrameWithoutDataIsNoAnimation(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 8))
	data := randomAPNG(t, r, 8, 8, 2, false)
	at := bytes.Index(data, []byte("fdAT")) - 4
	data = append(data[:at:at], apngEnd...)
	img, err := DecodeImage(data)
	if err != nil {
		t.Fatal(err)
	}
	if _, animated := img.(*Animation); animated || img.Bounds() != image.Rect(0, 0, 8, 8) {
		t.Errorf("decoded a %T of %v, want the default image", img, img.Bounds())
	}
}

func TestNewAnimationRefusesWhatCannotPlay(t *testing.T) {
	img := NewStillImage(image.NewRGBA(image.Rect(0, 0, 2, 2)))
	for name, frames := range map[string][]AnimFrame{
		"no frames":        nil,
		"a frame of 0":     {{Image: img, Delay: time.Second}, {Image: img}},
		"a negative delay": {{Image: img, Delay: -time.Millisecond}},
	} {
		if a, err := NewAnimation(frames, 0); err == nil {
			t.Errorf("%s made an animation of %d frames", name, a.Len())
		}
	}
	a, err := NewAnimation([]AnimFrame{{Image: img, Delay: time.Second}}, 2)
	if err != nil || a.Len() != 1 || a.Loops() != 2 || a.Delay(0) != time.Second || a.First() != img {
		t.Errorf("one frame made %+v, %v", a, err)
	}
}
