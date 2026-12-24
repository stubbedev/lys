package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/imagedecode/imagedecodetest"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/thumbnail"
	"github.com/stubbedev/lys/lib/buildtest"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/mail/body"
	"github.com/stubbedev/lys/mail/body/bodytest"
)

// helperPath is lys-docthumb built as it ships, which TestMain builds
// before any test runs: the test binary links what the tests import
// and the helper does not, purego's libc threads among it, whose stacks
// count against the memory the helper holds itself to.
var helperPath string

func TestMain(m *testing.M) {
	os.Exit(testhome.Main(func() int {
		if err := buildHelper(); err != nil {
			_, _ = fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return m.Run()
	}))
}

// helperDir holds the built helper for as long as the tests run it.
var helperDir *buildtest.Dir

// buildHelper builds lys-docthumb in the environment its Nix package
// builds it in, at helperPath.
func buildHelper() error {
	env, err := dochelper.BuildEnv()
	if err != nil {
		return err
	}
	if helperDir, err = buildtest.Hold(dochelper.Program + "-test"); err != nil {
		return err
	}
	if err := helperDir.BuildWith(env, "./desktop/cmd/"+dochelper.Program); err != nil {
		return err
	}
	helperPath = filepath.Join(helperDir.Path(), dochelper.Program)
	return nil
}

func fixture(name string) string { return filepath.Join("..", "..", "docrender", "testdata", name) }

// helper runs lys-docthumb on req and is its exit status and output.
func helper(t *testing.T, req dochelper.Request) (int, []byte) {
	t.Helper()
	cmd := exec.Command(helperPath, req.Args()...)
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatalf("running the helper: %v", err)
	}
	return cmd.ProcessState.ExitCode(), out
}

func request(t *testing.T, input string, size int, memory int64) dochelper.Request {
	t.Helper()
	return dochelper.Request{Input: input, Output: filepath.Join(t.TempDir(), "page.png"), Size: size, Memory: memory, Now: time.Date(2026, 3, 2, 9, 30, 0, 0, time.UTC)}
}

// The helper writes page 1 fitted into the size asked for, within the
// memory the thumbnailer gives it.
func TestTheHelperWritesPageOne(t *testing.T) {
	req := request(t, fixture("jbig2.pdf"), 200, thumbnail.DocumentMemory)
	if code, out := helper(t, req); code != 0 {
		t.Fatalf("the helper exited %d: %s", code, out)
	}
	data, err := os.ReadFile(req.Output)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("the helper's output: %v", err)
	}
	if got := img.Bounds().Size(); got.Y != 200 || got.X >= 200 {
		t.Errorf("page 1 of a portrait PDF in a 200 px box is %v", got)
	}
}

// A damaged document and an encrypted one exit with the status that
// tells their error, and write nothing.
func TestTheHelperExitsWithWhatWentWrong(t *testing.T) {
	data, err := os.ReadFile(fixture("cairo.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	cut := filepath.Join(t.TempDir(), "cut.pdf")
	if err := os.WriteFile(cut, data[:3000], 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		req  dochelper.Request
		want error
	}{
		{"truncated", request(t, cut, 128, thumbnail.DocumentMemory), dochelper.ErrDamaged},
		{"encrypted", request(t, fixture("encrypted.pdf"), 128, thumbnail.DocumentMemory), dochelper.ErrEncrypted},
	} {
		t.Run(c.name, func(t *testing.T) { requireHelperFails(t, c.req, c.want) })
	}
}

// tightMemory is less than the pixels of a page drawn MaxSize tall, and
// more than the helper needs to open a document and draw a small page.
const tightMemory = 32 << 20

// A page past the helper's memory exits with ErrTooLarge and writes
// nothing; the same page within DocumentMemory renders.
func TestAPagePastTheHelpersMemoryIsTooLarge(t *testing.T) {
	requireHelperFails(t, request(t, fixture("cairo.pdf"), dochelper.MaxSize, tightMemory), dochelper.ErrTooLarge)
	code, out := helper(t, request(t, fixture("cairo.pdf"), dochelper.MaxSize, thumbnail.DocumentMemory))
	if code != 0 {
		t.Errorf("the page that ran out of %d bytes, within DocumentMemory: exited %d: %s", tightMemory, code, out)
	}
}

// requireHelperFails runs the helper on req and fails the test unless
// it exits with want and leaves no output.
func requireHelperFails(t *testing.T, req dochelper.Request, want error) {
	t.Helper()
	code, out := helper(t, req)
	if err := dochelper.ExitError(code, out); !errors.Is(err, want) {
		t.Errorf("the helper exited %d (%v), want %v: %s", code, err, want, out)
	}
	if _, err := os.Stat(req.Output); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the failed helper left %s: %v", req.Output, err)
	}
}

// A request the helper cannot read fails before it opens anything.
func TestTheHelperRefusesABadRequest(t *testing.T) {
	var stderr bytes.Buffer
	if code := run([]string{"-size", "0", "--", "in", "out"}, nil, nil, &stderr); code == 0 || stderr.Len() == 0 {
		t.Errorf("a bad request exited %d saying %q", code, stderr.String())
	}
}

// The thumbnailer runs the helper as a child process for PDFs and
// EPUBs, and its failures reach the caller as their errors.
func TestTheThumbnailerRunsTheHelper(t *testing.T) {
	t.Setenv(xdg.CacheHomeEnv, t.TempDir())
	th := thumbnail.New(helperConfig())
	for _, c := range []struct{ file, mimeType string }{{"cairo.pdf", mediatype.PDF}, {"blocks.epub", mediatype.EPUB}} {
		img, err := th.Image(context.Background(), fixture(c.file), c.mimeType, 128)
		if err != nil {
			t.Fatalf("the thumbnail of %s: %v", c.file, err)
		}
		if got := img.Bounds().Size(); got.Y != 128 || got.X >= 128 {
			t.Errorf("the thumbnail of %s is %v, want a portrait page 128 px tall", c.file, got)
		}
	}
	if _, err := th.Image(context.Background(), fixture("encrypted.pdf"), mediatype.PDF, 128); !errors.Is(err, dochelper.ErrEncrypted) {
		t.Errorf("the thumbnail of an encrypted PDF = %v, want ErrEncrypted", err)
	}
}

// The helper is the binary that links the renderer, which the
// thumbnailer's own test proves it does not.
func TestTheHelperLinksTheRenderer(t *testing.T) {
	if links, err := dochelper.LinksRenderer(helperPath); err != nil || !links {
		t.Errorf("lys-docthumb links the renderer %v, %v", links, err)
	}
}

// The helper is built without the Green Tea collector, whose span
// queue dies of a segmentation fault where the helper's memory limit
// should end it as out of memory, which ErrTooLarge is told by.
func TestTheHelperIsBuiltWithoutGreenTea(t *testing.T) {
	if err := dochelper.CheckBuild(helperPath); err != nil {
		t.Error(err)
	}
}

// reader is a client of lys-docthumb serving the fixture as it does
// for a reader, holding memory.
func reader(t *testing.T, file string, memory dochelper.Memory) *dochelper.Client {
	t.Helper()
	doc, err := filepath.Abs(fixture(file))
	if err != nil {
		t.Fatal(err)
	}
	c := dochelper.NewClient(dochelper.Starter(helperPath, dochelper.Serving{Memory: memory}), dochelper.Opening{Path: doc}, dochelper.RequestTimeout, time.Now)
	t.Cleanup(func() { _ = c.Close() })
	return c
}

// Served, the helper says what the document holds, draws its tiles and
// reads its pages' text and links, as docrender does.
func TestTheHelperServesADocument(t *testing.T) {
	c := reader(t, "reading.pdf", dochelper.ReadingMemory)
	info, err := c.Info()
	if err != nil {
		t.Fatal(err)
	}
	if info.Pages() != 3 || info.Label(0) != "i" || len(info.Outline) != 2 {
		t.Errorf("reading.pdf holds %+v", info)
	}
	tile := dochelper.Tile{Page: 0, Scale: 1, Rect: image.Rect(60, 40, 320, 140)}
	img, err := c.Render(tile)
	if err != nil {
		t.Fatal(err)
	}
	if img.Rect.Size() != tile.Rect.Size() || img.Pix[0] != 255 {
		t.Errorf("the tile is %v starting %v, want %v on white", img.Rect, img.Pix[:4], tile.Rect.Size())
	}
	text, err := c.Text(1)
	if err != nil || len(text.Lines) != 2 || len(text.Lines[0].Chars) != len("Page two holds a needle") {
		t.Errorf("page 2 says %+v, %v", text, err)
	}
	links, err := c.Links(0)
	if err != nil || len(links) != 2 || links[0].Page != 2 || links[1].URI != "https://example.org/" {
		t.Errorf("page 1 leads %+v, %v", links, err)
	}
	if err := c.Close(); err != nil {
		t.Errorf("closing: %v", err)
	}
}

// Served a font file, the helper as it ships lays out its specimen, a
// page for each style of a collection, draws its tiles and reads their
// text; a damaged font fails as damaged, and the helper serves on.
func TestTheHelperServesAFontsSpecimen(t *testing.T) {
	quicksand, err := filepath.Abs(filepath.Join("..", "..", "..", "lib", "render", "testdata", "Quicksand-VF.ttf"))
	if err != nil {
		t.Fatal(err)
	}
	c := dochelper.NewClient(dochelper.Starter(helperPath, dochelper.Serving{Memory: dochelper.ReadingMemory}), dochelper.Opening{Path: quicksand}, dochelper.RequestTimeout, time.Now)
	t.Cleanup(func() { _ = c.Close() })
	info, err := c.Info()
	if err != nil {
		t.Fatal(err)
	}
	if info.Pages() != 5 || len(info.Outline) != 5 || info.Outline[4].Title != "Quicksand Bold" {
		t.Fatalf("Quicksand holds %+v, want a page for each of its five named styles", info)
	}
	tile := dochelper.Tile{Page: 4, Scale: 1, Rect: image.Rectangle{Max: info.Sizes[4].At(1)}}
	img, err := c.Render(tile)
	if err != nil {
		t.Fatal(err)
	}
	inked := 0
	for i := 0; i < len(img.Pix); i += 4 {
		if img.Pix[i] < 128 {
			inked++
		}
	}
	if img.Rect.Size() != tile.Rect.Size() || img.Pix[0] != 255 || inked == 0 {
		t.Errorf("the page is %v starting %v with %d inked pixels, want %v on white with ink", img.Rect, img.Pix[:4], inked, tile.Rect.Size())
	}
	if text, err := c.Text(4); err != nil || len(text.Lines) == 0 || string(lineRunes(text.Lines[0])) != "Quicksand Bold" {
		t.Errorf("the last page says %+v, %v", text, err)
	}
	damaged := filepath.Join(t.TempDir(), "damaged.ttf")
	if err := os.WriteFile(damaged, []byte("\x00\x01\x00\x00 and nothing a font holds"), 0o600); err != nil {
		t.Fatal(err)
	}
	bad := dochelper.NewClient(dochelper.Starter(helperPath, dochelper.Serving{Memory: dochelper.ReadingMemory}), dochelper.Opening{Path: damaged}, dochelper.RequestTimeout, time.Now)
	t.Cleanup(func() { _ = bad.Close() })
	if _, err := bad.Info(); !errors.Is(err, dochelper.ErrDamaged) {
		t.Errorf("opening a damaged font = %v, want ErrDamaged", err)
	}
}

func lineRunes(l dochelper.Line) []rune {
	rs := make([]rune, len(l.Chars))
	for i, c := range l.Chars {
		rs[i] = c.Rune
	}
	return rs
}

// A tile past the served helper's memory fails with ErrTooLarge, and
// the helper started again draws the next.
func TestAServedTilePastTheHelpersMemoryIsTooLarge(t *testing.T) {
	c := reader(t, "cairo.pdf", dochelper.Memory{Hard: tightMemory, Soft: tightMemory / 3})
	info, err := c.Info()
	if err != nil {
		t.Fatal(err)
	}
	const scale = 9
	page := info.Sizes[0].At(scale)
	big := dochelper.Tile{Scale: scale, Rect: image.Rect(0, 0, min(page.X, dochelper.MaxSize), min(page.Y, dochelper.MaxSize))}
	if _, err := c.Render(big); !errors.Is(err, dochelper.ErrTooLarge) {
		t.Fatalf("a %v tile in %d bytes = %v, want ErrTooLarge", big.Rect.Size(), tightMemory, err)
	}
	if _, err := c.Render(dochelper.Tile{Scale: 1, Rect: image.Rect(0, 0, 64, 64)}); err != nil {
		t.Errorf("the tile after: %v", err)
	}
}

// The helper as it ships decodes a Photoshop document's pixels for a
// viewer, within its memory, a document past the pixels asked for being
// too large and a damaged one damaged; the thumbnailer has it make the
// document's thumbnail and its picture.
func TestTheHelperDecodesAPhotoshopDocument(t *testing.T) {
	dir := t.TempDir()
	img := imagedecodetest.Gradient(120, 40)
	psd := filepath.Join(dir, "art.psd")
	if err := os.WriteFile(psd, imagedecodetest.PSD(img, imagedecodetest.PSDOptions{Mode: imagedecodetest.PSDRGB, Depth: 16, Compression: imagedecodetest.PSDRLE}), 0o600); err != nil {
		t.Fatal(err)
	}
	damaged := filepath.Join(dir, "damaged.psd")
	if err := os.WriteFile(damaged, []byte("8BPS\x00\x01 nothing"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	pix, err := dochelper.DecodePicture(ctx, helperPath, dochelper.Picture{Input: psd, MaxPixels: 1 << 20}, dochelper.RequestTimeout, heapRaster)
	if err != nil {
		t.Fatal(err)
	}
	if pix.Bounds().Size() != image.Pt(120, 40) || pix.RGBAAt(119, 39) != (color.RGBA{255, 255, 255, 255}) {
		t.Errorf("the pixels are %v with %v at the corner", pix.Bounds().Size(), pix.RGBAAt(119, 39))
	}
	if _, err := dochelper.DecodePicture(ctx, helperPath, dochelper.Picture{Input: psd, MaxPixels: 120*40 - 1}, dochelper.RequestTimeout, heapRaster); !errors.Is(err, dochelper.ErrTooLarge) {
		t.Errorf("a document past the pixels asked for = %v, want ErrTooLarge", err)
	}
	if _, err := dochelper.DecodePicture(ctx, helperPath, dochelper.Picture{Input: damaged, MaxPixels: 1 << 20}, dochelper.RequestTimeout, heapRaster); !errors.Is(err, dochelper.ErrDamaged) {
		t.Errorf("a damaged document = %v, want ErrDamaged", err)
	}
	t.Setenv(xdg.CacheHomeEnv, t.TempDir())
	th := thumbnail.New(helperConfig())
	thumb, err := th.Image(ctx, psd, "image/vnd.adobe.photoshop", 64)
	if err != nil {
		t.Fatalf("the thumbnail: %v", err)
	}
	if got := thumb.Bounds().Size(); got.X != 64 || got.Y >= 64 {
		t.Errorf("the thumbnail of a wide document in a 64 px box is %v", got)
	}
	if got, err := th.Picture(ctx, dochelper.Picture{Input: psd, MaxPixels: 1 << 20}, heapRaster); err != nil || got.Bounds().Size() != image.Pt(120, 40) {
		t.Errorf("the thumbnailer's picture is %v, %v", got.Bounds(), err)
	}
}

// heapRaster makes a raster on the Go heap, as a test's alloc.
func heapRaster(w, h int) (*image.RGBA, error) { return image.NewRGBA(image.Rect(0, 0, w, h)), nil }

// The helper draws a 3D model asked for as a picture, framed in its own
// shape, turned as the request's view says, and says which texture it drew it without; a damaged model is
// ErrDamaged, a model of a form it does not read (a glTF file of
// compressed geometry) ErrUnsupported, and a picture past the pixels
// asked for is drawn smaller rather than refused.
func TestTheHelperDrawsAModel(t *testing.T) {
	dir := t.TempDir()
	write := func(name, data string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	write("tri.mtl", "newmtl Red\nKd 1 0 0\nmap_Kd missing.png\n")
	tri := write("tri.obj", "mtllib tri.mtl\nusemtl Red\nv -1 0 0\nv 1 0 0\nv 0 1 0\nvt 0 0\nf 1/1 2/1 3/1\n")
	ctx := context.Background()
	pix, err := dochelper.DecodePicture(ctx, helperPath, dochelper.Picture{Input: tri, MaxPixels: 1 << 22}, dochelper.RequestTimeout, heapRaster)
	if err != nil {
		t.Fatal(err)
	}
	if size := pix.Bounds().Size(); size.X != 1600 || size.Y >= size.X {
		t.Errorf("the triangle draws %v, want 1600 wide and less tall", size)
	}
	turned, err := dochelper.DecodePicture(ctx, helperPath, dochelper.Picture{Input: tri, View: dochelper.ModelView{Yaw: 60}, MaxPixels: 1 << 22}, dochelper.RequestTimeout, heapRaster)
	if err != nil {
		t.Fatal(err)
	}
	if size := turned.Bounds().Size(); size == pix.Bounds().Size() || size.X >= 1600 && size.Y >= 1600 {
		t.Errorf("the triangle turned draws %v, as it does unturned", size)
	}
	small, err := dochelper.DecodePicture(ctx, helperPath, dochelper.Picture{Input: tri, MaxPixels: 100 * 100}, dochelper.RequestTimeout, heapRaster)
	if err != nil || small.Bounds().Dx() != 100 {
		t.Errorf("within 100x100 pixels the triangle draws %v, %v", small.Bounds().Size(), err)
	}
	for name, c := range map[string]struct {
		data string
		want error
	}{
		"damaged.obj": {"v 0 0 0\nf 1 2 3\n", dochelper.ErrDamaged},
		"draco.gltf":  {`{"asset":{"version":"2.0"},"extensionsRequired":["KHR_draco_mesh_compression"]}`, dochelper.ErrUnsupported},
	} {
		if _, err := dochelper.DecodePicture(ctx, helperPath, dochelper.Picture{Input: write(name, c.data), MaxPixels: 1 << 20}, dochelper.RequestTimeout, heapRaster); !errors.Is(err, c.want) {
			t.Errorf("%s = %v, want %v", name, err, c.want)
		}
	}
}

// The thumbnailer has the helper draw a 3D model's thumbnail, framed in
// the model's shape within the box; a damaged model's thumbnail fails
// as ErrDamaged.
func TestTheThumbnailerRunsTheHelperForAModel(t *testing.T) {
	t.Setenv(xdg.CacheHomeEnv, t.TempDir())
	dir := t.TempDir()
	tri, damaged := filepath.Join(dir, "tri.obj"), filepath.Join(dir, "damaged.obj")
	for path, data := range map[string]string{tri: "v -1 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 3\n", damaged: "v 0 0 0\nf 1 2 3\n"} {
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	th := thumbnail.New(helperConfig())
	img, err := th.Image(context.Background(), tri, "model/obj", 64)
	if err != nil {
		t.Fatalf("the thumbnail of a model: %v", err)
	}
	if got := img.Bounds().Size(); got.X != 64 || got.Y >= 64 {
		t.Errorf("the thumbnail of a wide triangle is %v, want 64 px wide and less tall", got)
	}
	if _, err := th.Image(context.Background(), damaged, "model/obj", 64); !errors.Is(err, dochelper.ErrDamaged) {
		t.Errorf("the thumbnail of a damaged model = %v, want ErrDamaged", err)
	}
}

func helperConfig() thumbnail.Config {
	cfg := thumbnail.Defaults(xdg.OS, mime.Load(xdg.OS.DataSearchPath()))
	cfg.DocumentHelper = helperPath
	return cfg
}

// writeMessage writes a message file named name holding data.
func writeMessage(t *testing.T, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// inked counts the pixels of img within box that pass is.
func inked(img image.Image, box image.Rectangle, is func(r, g, b uint8) bool) int {
	n := 0
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			c := color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)
			if is(c.R, c.G, c.B) {
				n++
			}
		}
	}
	return n
}

func red(r, g, b uint8) bool  { return r > 200 && g < 60 && b < 60 }
func dark(r, g, b uint8) bool { return r < 128 && g < 128 && b < 128 }

// The thumbnailer has the helper, run as it ships with an empty
// environment, draw a message's top on a white portrait page as lys-mail
// shows it: an HTML message's picture named by Content-ID drawn, a
// plain message's text inked, and nothing past its few lines.
func TestTheThumbnailerRunsTheHelperForAMessage(t *testing.T) {
	t.Setenv(xdg.CacheHomeEnv, t.TempDir())
	th := thumbnail.New(helperConfig())
	var pic bytes.Buffer
	square := image.NewRGBA(image.Rect(0, 0, 40, 40))
	draw.Draw(square, square.Rect, image.NewUniform(color.RGBA{R: 0xff, A: 0xff}), image.Point{}, draw.Src)
	if err := png.Encode(&pic, square); err != nil {
		t.Fatal(err)
	}
	const size = 256
	html, err := th.Image(context.Background(), writeMessage(t, "menu.eml", bodytest.Sample(pic.Bytes())), mediatype.Mail, size)
	if err != nil {
		t.Fatalf("the thumbnail of an HTML message: %v", err)
	}
	if got := html.Bounds().Size(); got.Y != size || got.X >= size {
		t.Fatalf("the thumbnail of a message is %v, want a portrait page %d px tall", got, size)
	}
	if n := inked(html, html.Bounds(), red); n < 100 {
		t.Errorf("the message's picture drew %d red pixels, want its 40 px square", n)
	}
	plain, err := th.Image(context.Background(), writeMessage(t, "notes.eml", bodytest.Attaching("notes.txt", mediatype.Text, []byte("x"))), mediatype.Mail, size)
	if err != nil {
		t.Fatalf("the thumbnail of a plain message: %v", err)
	}
	b := plain.Bounds()
	top, rest := image.Rect(b.Min.X, b.Min.Y, b.Max.X, b.Min.Y+b.Dy()/8), image.Rect(b.Min.X, b.Min.Y+b.Dy()/4, b.Max.X, b.Max.Y)
	if n := inked(plain, top, dark); n == 0 {
		t.Error("the plain message's text drew no ink at the top of its page")
	}
	if n := inked(plain, rest, dark); n != 0 {
		t.Errorf("the plain message of one line inked %d pixels below its top", n)
	}
	if n := inked(plain, b, red); n != 0 {
		t.Errorf("the plain message drew %d red pixels", n)
	}
}

// A message whose MIME does not read is ErrDamaged and one past the
// largest message mail reads is ErrTooLarge, each writing nothing.
func TestAMessageThatDoesNotReadOrIsTooLargeFails(t *testing.T) {
	head := "Message-ID: <1@example.com>\r\nFrom: a@example.com\r\nSubject: Broken\r\n"
	damaged := writeMessage(t, "damaged.eml", []byte(head+"Content-Type: multipart/mixed\r\n\r\nno boundary\r\n"))
	requireHelperFails(t, request(t, damaged, 128, thumbnail.DocumentMemory), dochelper.ErrDamaged)
	large := head + "Content-Type: text/plain\r\n\r\n" + strings.Repeat("x", body.MaxMessage)
	requireHelperFails(t, request(t, writeMessage(t, "large.eml", []byte(large)), 128, thumbnail.DocumentMemory), dochelper.ErrTooLarge)
}

func ocrFixture(name string) string {
	return filepath.Join("..", "..", "ocr", "testdata", "corpus", name)
}

func TestTheHelperReadsScreenshotsTextInItsProcess(t *testing.T) {
	c := dochelper.NewOCRClient(dochelper.OCRStarter(helperPath, dochelper.OCRServing{Memory: dochelper.OCRMemory}), dochelper.OCRTimeout)
	t.Cleanup(func() { _ = c.Close() })
	got, err := c.Text(context.Background(), ocrFixture("ui-geist-1x.png"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Settings", "Disk quota exceeded", "Connected to home-5G"} {
		if !strings.Contains(got, want) {
			t.Errorf("the helper read %q, lacking %q", got, want)
		}
	}
}

func oversizedPNG(t *testing.T) string {
	t.Helper()
	var b bytes.Buffer
	b.WriteString("\x89PNG\r\n\x1a\n")
	chunk := func(typ string, data []byte) {
		var n [4]byte
		binary.BigEndian.PutUint32(n[:], uint32(len(data)))
		b.Write(n[:])
		b.WriteString(typ)
		b.Write(data)
		crc := crc32.NewIEEE()
		_, _ = crc.Write([]byte(typ))
		_, _ = crc.Write(data)
		binary.BigEndian.PutUint32(n[:], crc.Sum32())
		b.Write(n[:])
	}
	ihdr := make([]byte, 13)
	const side = 1 << 14
	binary.BigEndian.PutUint32(ihdr[0:], side)
	binary.BigEndian.PutUint32(ihdr[4:], side)
	ihdr[8], ihdr[9] = 8, 6
	chunk("IHDR", ihdr)
	chunk("IEND", nil)
	path := filepath.Join(t.TempDir(), "oversized.png")
	if err := os.WriteFile(path, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestTheHelperRefusesAnOversizedScreenshotAndReadsTheNext(t *testing.T) {
	c := dochelper.NewOCRClient(dochelper.OCRStarter(helperPath, dochelper.OCRServing{Memory: dochelper.OCRMemory}), dochelper.OCRTimeout)
	t.Cleanup(func() { _ = c.Close() })
	if _, err := c.Text(context.Background(), oversizedPNG(t)); !errors.Is(err, dochelper.ErrTooLarge) {
		t.Fatalf("an oversized image = %v, want ErrTooLarge", err)
	}
	if _, err := c.Text(context.Background(), ocrFixture("ui-geist-1x.png")); err != nil {
		t.Fatalf("the reading after an oversized image: %v", err)
	}
}

func lowestPriority(pid int) bool {
	entries, err := os.ReadDir(fmt.Sprintf("/proc/%d/task", pid))
	if err != nil || len(entries) == 0 {
		return false
	}
	for _, e := range entries {
		tid, err := strconv.Atoi(e.Name())
		if err != nil {
			return false
		}
		stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/task/%d/stat", pid, tid))
		if err != nil {
			return false
		}
		i := strings.LastIndexByte(string(stat), ')')
		if i < 0 {
			return false
		}
		f := strings.Fields(string(stat[i+1:]))
		if len(f) < 17 {
			return false
		}
		nice, err := strconv.Atoi(f[16])
		if err != nil || nice != 19 {
			return false
		}
		prio, _, errno := unix.Syscall(unix.SYS_IOPRIO_GET, 1, uintptr(tid), 0)
		if errno != 0 || prio>>13 != 3 {
			return false
		}
	}
	return true
}

func TestTheOCRHelperRunsAtTheLowestPriority(t *testing.T) {
	args := dochelper.OCRServing{Memory: dochelper.OCRMemory}.Args()
	cmd := exec.Command(helperPath, args...)
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = in.Close()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	deadline := time.Now().Add(5 * time.Second)
	for !lowestPriority(cmd.Process.Pid) {
		if time.Now().After(deadline) {
			t.Fatalf("the helper at %d never ran at nice 19 and idle I/O", cmd.Process.Pid)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
