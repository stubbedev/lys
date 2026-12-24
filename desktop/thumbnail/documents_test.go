package thumbnail

import (
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/imagedecode/imagedecodetest"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/thumbnail/thumbnailtest"
	"github.com/stubbedev/lys/lib/icc/icctest"
	"github.com/stubbedev/lys/lib/kernfs"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/posixsh"
	"github.com/stubbedev/lys/lib/waittest"
)

// document is a file named name in a fresh directory, in a fresh cache.
func document(t *testing.T, name string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte("%PDF-1.4"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// requireFailRecord fails t unless doc, as it is now, has a fail record.
func requireFailRecord(t *testing.T, th *Thumbnailer, doc string) {
	t.Helper()
	info, err := os.Stat(doc)
	if err != nil {
		t.Fatal(err)
	}
	tc, err := cacheFor(th.core.cacheRoot, doc, info)
	if err != nil {
		t.Fatal(err)
	}
	if !tc.failed() {
		t.Errorf("no fail record at %s", tc.failPath())
	}
}

// PDFs and EPUBs are thumbnailed by lys-docthumb.
func TestDocumentsAreThumbnailedByTheHelper(t *testing.T) {
	for _, c := range []struct{ name, mimeType string }{{"paper.pdf", mediatype.PDF}, {"book.epub", mediatype.EPUB}} {
		t.Run(c.mimeType, func(t *testing.T) {
			doc := document(t, c.name)
			th := New(configIn(t.TempDir()).helper(thumbnailtest.Helper(t, thumbnailtest.Page)))
			size, err := square(t, th, doc, c.mimeType, 64)
			if err != nil || size.X != 64 {
				t.Fatalf("the %s's thumbnail = %v, %v, want lys-docthumb's", c.mimeType, size, err)
			}
		})
	}
}

// A subtype of a document type, as the MIME database's lineage says (a
// macro-enabled Word document, a binary workbook, a Word 97 template),
// is thumbnailed by lys-docthumb as its base type is, and the
// thumbnailer says it makes it; a type that is a subtype of no
// document's is not, ErrNoDecoder, nor said to be.
func TestDocumentSubtypesAreThumbnailedByTheHelper(t *testing.T) {
	dir := t.TempDir()
	subclasses := "application/vnd.ms-word.document.macroEnabled.12 application/vnd.openxmlformats-officedocument.wordprocessingml.document\n" +
		"application/vnd.ms-excel.sheet.binary.macroEnabled.12 application/vnd.openxmlformats-officedocument.spreadsheetml.sheet\n" +
		"application/msword-template application/msword\n" +
		"application/x-not-a-document application/zip\n"
	if err := os.MkdirAll(filepath.Join(dir, "mime"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "mime", "subclasses"), []byte(subclasses), 0o644); err != nil {
		t.Fatal(err)
	}
	db := mime.Load([]string{dir})
	for _, c := range []struct{ name, mimeType string }{
		{"letter.docm", "application/vnd.ms-word.document.macroEnabled.12"},
		{"ledger.xlsb", "application/vnd.ms-excel.sheet.binary.macroEnabled.12"},
		{"memo.dot", "application/msword-template"},
	} {
		t.Run(c.name, func(t *testing.T) {
			th := New(configIn(t.TempDir()).helper(thumbnailtest.Helper(t, thumbnailtest.Page)).db(db))
			size, err := square(t, th, document(t, c.name), c.mimeType, 64)
			if err != nil || size.X != 64 {
				t.Fatalf("the %s's thumbnail = %v, %v, want lys-docthumb's", c.mimeType, size, err)
			}
		})
	}
	th := New(configIn(t.TempDir()).helper(thumbnailtest.Helper(t, thumbnailtest.Page)).db(db))
	if _, err := square(t, th, document(t, "thing.zz"), "application/x-not-a-document", 64); !errors.Is(err, ErrNoDecoder) {
		t.Errorf("a subtype of no document's thumbnails with %v, want ErrNoDecoder", err)
	}
	if !th.Makes("letter.docm", "application/vnd.ms-word.document.macroEnabled.12") || th.Makes("thing.zz", "application/x-not-a-document") {
		t.Error("the thumbnailer says it makes the subtype of no document's thumbnails, or not the macro-enabled document's")
	}
}

// Without lys-docthumb a document has no thumbnail, ErrNoHelper (which
// is ErrNone, so no failure is recorded), and why is logged once.
func TestWithoutTheHelperDocumentsHaveNoThumbnail(t *testing.T) {
	doc := document(t, "paper.pdf")
	missing := filepath.Join(t.TempDir(), dochelper.Program)
	th := New(configIn(t.TempDir()).helper(missing))
	logged := logtest.Capture(t)
	for range 2 {
		if _, err := square(t, th, doc, mediatype.PDF, 64); !errors.Is(err, ErrNoHelper) || !errors.Is(err, ErrNone) {
			t.Fatalf("the PDF's thumbnail without the helper = %v, want ErrNoHelper", err)
		}
	}
	want := "documents have no thumbnails, as " + dochelper.Program + " is not run"
	if n := strings.Count(logged.String(), want); n != 1 || !strings.Contains(logged.String(), missing) {
		t.Errorf("the missing helper was logged %d times, want once naming %s:\n%s", n, missing, logged.String())
	}
}

// The lys-docthumb a Thumbnailer runs by default is the one next to the
// running program; a set one is run only when it is an absolute path to
// a file called lys-docthumb, so no other program is ever run.
func TestOnlyLysDocthumbIsRun(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	beside := filepath.Join(filepath.Dir(exe), dochelper.Program)
	if _, err := newDocHelper(""); err == nil || !strings.Contains(err.Error(), beside) {
		t.Errorf("the default helper = %v, want %s beside %s, which is not installed", err, beside, exe)
	}
	fake := thumbnailtest.Helper(t, thumbnailtest.Page)
	if h, err := newDocHelper(fake); err != nil || h.path != fake {
		t.Errorf("an installed helper = %+v, %v, want it run from %s", h, err, fake)
	}
	for _, path := range []string{posixsh.Path, exe, dochelper.Program, filepath.Join(".", dochelper.Program), filepath.Join(filepath.Dir(fake), "evince-thumbnailer")} {
		doc := document(t, "paper.pdf")
		th := New(configIn(t.TempDir()).helper(path))
		logtest.Capture(t)
		if _, err := square(t, th, doc, mediatype.PDF, 64); !errors.Is(err, ErrNoHelper) {
			t.Errorf("a document helper of %s = %v, want ErrNoHelper with nothing run", path, err)
		}
	}
}

// The package starts no process but lys-docthumb at the path
// newDocHelper checked, through dochelper's runners: for a thumbnail, and
// for a picture it alone decodes.
func TestNothingButTheHelperIsExecuted(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	starts := map[string]bool{
		"exec.Command": true, "exec.CommandContext": true, "os.StartProcess": true,
		"syscall.Exec": true, "syscall.ForkExec": true, "syscall.StartProcess": true,
		"unix.Exec": true, "unix.ForkExec": true, "dochelper.Command": true,
		"dochelper.Run": true, "dochelper.DecodePicture": true,
	}
	var calls []string
	fset := token.NewFileSet()
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok {
				continue
			}
			ast.Inspect(fn, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				pkg, ok := sel.X.(*ast.Ident)
				if !ok || !starts[pkg.Name+"."+sel.Sel.Name] {
					return true
				}
				recv := ""
				if fn.Recv != nil && len(fn.Recv.List) == 1 {
					typ := fn.Recv.List[0].Type
					if star, ok := typ.(*ast.StarExpr); ok {
						typ = star.X
					}
					if id, ok := typ.(*ast.Ident); ok {
						recv = id.Name
					}
				}
				program := ""
				if arg := 1; len(call.Args) > arg {
					if p, ok := call.Args[arg].(*ast.SelectorExpr); ok {
						if x, ok := p.X.(*ast.Ident); ok {
							program = x.Name + "." + p.Sel.Name
						}
					}
				}
				calls = append(calls, recv+"."+fn.Name.Name+": "+pkg.Name+"."+sel.Sel.Name+"("+program+")")
				return true
			})
		}
	}
	want := []string{"docHelper.thumbnail: dochelper.Run(h.path)", "Thumbnailer.Picture: dochelper.DecodePicture(h.path)"}
	slices.Sort(calls)
	slices.Sort(want)
	if !slices.Equal(calls, want) {
		t.Errorf("the package starts processes at %q, want only %q", calls, want)
	}
}

// A helper that hangs fails at the run timeout, and the document is
// recorded as failed.
func TestAHangingHelperFailsAtTheRunTimeout(t *testing.T) {
	doc := document(t, "paper.pdf")
	th := New(configIn(t.TempDir()).helper(thumbnailtest.Helper(t, thumbnailtest.Hang)).timeout(100 * time.Millisecond))
	if _, err := square(t, th, doc, mediatype.PDF, 64); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("a hanging helper = %v, want its deadline", err)
	}
	requireFailRecord(t, th, doc)
}

// A helper ended while it hangs is killed with its whole process
// group, here the process it started, and the document is not
// recorded as failed.
func TestAnEndedHelperIsKilledWithItsProcessGroup(t *testing.T) {
	doc := document(t, "paper.pdf")
	helper := thumbnailtest.Helper(t, thumbnailtest.Hang)
	th := New(configIn(t.TempDir()).helper(helper).timeout(time.Minute))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ended := make(chan error, 1)
	go func() {
		_, err := th.Square(ctx, doc, mediatype.PDF, 64)
		ended <- err
	}()
	pid := 0
	waittest.UntilSlow(t, func() bool {
		data, err := os.ReadFile(filepath.Join(filepath.Dir(helper), thumbnailtest.HangPID))
		if err != nil {
			return false
		}
		pid, err = strconv.Atoi(string(data))
		return err == nil
	}, "the hanging helper to start its process")
	cancel()
	if err := waittest.For(t, ended, "the ended helper's thumbnail"); !errors.Is(err, context.Canceled) {
		t.Fatalf("an ended hanging helper = %v, want context.Canceled", err)
	}
	waittest.Until(t, func() bool { return gone(pid) }, "the process the hanging helper started to be killed with it")
	info, err := os.Stat(doc)
	if err != nil {
		t.Fatal(err)
	}
	tc, err := cacheFor(th.core.cacheRoot, doc, info)
	if err != nil {
		t.Fatal(err)
	}
	if tc.failed() {
		t.Errorf("an ended helper left a fail record at %s", tc.failPath())
	}
}

// gone reports a process that no longer runs: reaped, or a zombie.
func gone(pid int) bool {
	if err := syscall.Kill(pid, 0); errors.Is(err, syscall.ESRCH) {
		return true
	}
	stat, err := os.ReadFile(filepath.Join(kernfs.Proc, strconv.Itoa(pid), "stat"))
	if err != nil {
		return true
	}
	end := strings.LastIndexByte(string(stat), ')')
	return end >= 0 && end+2 < len(stat) && stat[end+2] == 'Z'
}

// A helper that allocates past the memory it is given dies of it, which
// is ErrTooLarge, and the document is recorded as failed.
func TestAHelperPastItsMemoryFails(t *testing.T) {
	doc := document(t, "paper.pdf")
	th := New(configIn(t.TempDir()).helper(thumbnailtest.Helper(t, thumbnailtest.OverMemory)))
	_, err := square(t, th, doc, mediatype.PDF, 64)
	if !errors.Is(err, dochelper.ErrTooLarge) || !strings.Contains(err.Error(), "out of memory") && !strings.Contains(err.Error(), "cannot allocate memory") {
		t.Fatalf("a helper past its memory = %v, want ErrTooLarge saying it ran out of memory", err)
	}
	requireFailRecord(t, th, doc)
}

// The helper's exit status is the error the thumbnail fails with:
// each typed status its error, the runtime out of memory ErrTooLarge,
// and any other status an error that is none of them.
func TestTheHelpersExitStatusIsTheError(t *testing.T) {
	typed := []error{dochelper.ErrDamaged, dochelper.ErrEncrypted, dochelper.ErrTooLarge, dochelper.ErrUnsupported}
	for _, c := range []struct {
		name, status, message string
		want                  error
	}{
		{"damaged", "3", "document: damaged", dochelper.ErrDamaged},
		{"encrypted", "4", "document: encrypted", dochelper.ErrEncrypted},
		{"too large", "5", "document: too large", dochelper.ErrTooLarge},
		{"unsupported", "6", "document: unsupported", dochelper.ErrUnsupported},
		{"out of memory", "2", "fatal error: out of memory", dochelper.ErrTooLarge},
		{"panic", "2", "panic: boom", nil},
		{"failed", "1", "disk full", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			doc := document(t, "paper.pdf")
			th := New(configIn(t.TempDir()).helper(thumbnailtest.Helper(t, thumbnailtest.Exit, c.status, c.message)))
			_, err := square(t, th, doc, mediatype.PDF, 64)
			if err == nil || !strings.Contains(err.Error(), c.message) {
				t.Fatalf("the helper exiting %s = %v, want a failure saying %q", c.status, err, c.message)
			}
			for _, e := range typed {
				if errors.Is(err, e) != (c.want != nil && errors.Is(c.want, e)) {
					t.Errorf("the helper exiting %s = %v; is %v: %t", c.status, err, e, errors.Is(err, e))
				}
			}
		})
	}
}

// No long-running process links the renderer through the thumbnailer:
// folio parses untrusted input only in lys-docthumb.
func TestTheThumbnailerLinksNoRenderer(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if links, err := dochelper.LinksRenderer(exe); err != nil || links {
		t.Errorf("package thumbnail links the renderer %v, %v", links, err)
	}
}

// A picture lys-docthumb alone decodes is thumbnailed by it and is no
// raster decoded here, a PowerVR texture of no type by its name and
// magic; a raster image is still decoded here, and is not confined.
func TestAConfinedPictureIsThumbnailedByTheHelper(t *testing.T) {
	db := mime.Load([]string{t.TempDir()})
	th := New(configIn(t.TempDir()).db(db))
	if !th.Makes("art.psd", "image/vnd.adobe.photoshop") || !IsConfined(db, "image/vnd.adobe.photoshop") || isRaster("art.psd") {
		t.Error("a Photoshop document is not thumbnailed by the helper alone")
	}
	if IsConfined(db, mediatype.PNG) || !isRaster("plain.png") || !th.Makes("plain.png", mediatype.PNG) {
		t.Error("a PNG is not decoded here as before")
	}
	pvr, other := filepath.Join(t.TempDir(), "brick.pvr"), filepath.Join(t.TempDir(), "other.pvr")
	if err := os.WriteFile(pvr, []byte(dochelper.PVRMagic), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(other, []byte("not a texture"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !th.Makes(pvr, mime.Unknown) || isRaster(pvr) || th.Makes(other, mime.Unknown) {
		t.Error("an untyped PowerVR texture is not thumbnailed by the helper by its name and magic alone")
	}
}

// A 3D model is thumbnailed by lys-docthumb, typed or known by its name
// where the MIME database has no type for it; a file of a model's type
// and another name, or of a model's name and another type, is not.
func TestAModelIsThumbnailedByTheHelper(t *testing.T) {
	th := New(configIn(t.TempDir()).db(mime.Load([]string{t.TempDir()})))
	for _, c := range []struct {
		path, mimeType string
		want           bool
	}{
		{"cube.obj", "model/obj", true},
		{"cube.glb", "model/gltf-binary", true},
		{"scan.ply", mime.Unknown, true},
		{"pkg.usdz", mediatype.Zip, true},
		{"layer.usda", mediatype.Text, true},
		{"cube", "model/obj", false},
		{"cube.obj", "application/x-object", false},
	} {
		if got := th.Makes(c.path, c.mimeType); got != c.want {
			t.Errorf("Makes(%s, %s) = %v, want %v", c.path, c.mimeType, got, c.want)
		}
	}
}

// A raster image whose colour profile only lys-docthumb converts by (a
// profile of tables), or a CMYK TIFF, is no picture decoded here; one
// of a matrix profile is.
func TestARasterImageOfATableProfileIsDecodedByTheHelper(t *testing.T) {
	dir := t.TempDir()
	pic := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	c := icctest.SRGBColorants
	table := icctest.Table{Inputs: 3, Grid: 2, Entries: 2, Points: func(in []float64) [3]float64 { return [3]float64{in[1], 0.5, 0.5} }}
	for _, f := range []struct {
		name    string
		profile []byte
		here    bool
	}{
		{"table.png", icctest.Profile("RGB ", "Lab ", icctest.Tag{Sig: "A2B0", Body: table.Lut16()}), false},
		{"matrix.png", icctest.Profile("RGB ", "XYZ ", icctest.Shaper(c[0], c[1], c[2], icctest.Gamma(1.8))...), true},
		{"cmyk.tif", nil, false},
	} {
		path := filepath.Join(dir, f.name)
		data := imagedecodetest.PNGWithICC(pic, f.profile)
		if f.profile == nil {
			data = imagedecodetest.CMYKTIFF(image.NewCMYK(pic.Rect), imagedecodetest.CMYKTIFFOptions{Compression: 1})
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		if decodesInProcess(path) != f.here {
			t.Errorf("%s decodes in process: %v, want %v", f.name, !f.here, f.here)
		}
	}
}
