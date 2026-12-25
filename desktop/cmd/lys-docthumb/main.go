// Command lys-docthumb writes the first page of a document, the top of
// an Internet message laid out as lys-mail shows it (mail/bodyview, set
// in the desktop's default fonts), a picture of a format decoded only
// here (imagedecode/confined), or a 3D model drawn (package model), as
// a PNG thumbnail, for the thumbnailer that runs it as a child process
// of its own; run with dochelper.ServeCommand, serves one document, or
// a font file's specimen, to a reader over the protocol of dochelper on
// its standard input and output; and run with dochelper.PictureCommand,
// writes such a picture's pixels, or a 3D model's drawn, for a viewer.
// It parses untrusted input with folio, lys's font parser, the model
// readers and lys-mail's message parser and HTML layout, so it caps its
// own memory before it opens the file and leaves its deadlines to the
// program running it, which kills its process group whole. Its command
// lines, protocol, memory caps and exit statuses are dochelper's.
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"io"
	"log"
	"os"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/docrender"
	"github.com/stubbedev/lys/desktop/htmlview"
	"github.com/stubbedev/lys/desktop/imagedecode/confined"
	"github.com/stubbedev/lys/desktop/imagedecode/helped"
	"github.com/stubbedev/lys/desktop/model"
	"github.com/stubbedev/lys/desktop/ocr"
	"github.com/stubbedev/lys/ui/fontfiles"
)

func main() {
	log.SetFlags(0)
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// run serves the document, decodes the picture or makes the thumbnail
// args ask for and is the status to exit with, having said on stderr
// what went wrong. A page drawn in part is still a thumbnail, and what
// was left out of it is said too.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if s, ok, err := dochelper.ParseServing(args); ok {
		if err == nil {
			err = serve(s, stdin, stdout)
		}
		if err != nil {
			_, _ = fmt.Fprintln(stderr, err)
		}
		return dochelper.ExitCode(err)
	}
	if req, ok, err := dochelper.ParsePicture(args); ok {
		if err == nil {
			err = dochelper.LimitMemory(req.Memory)
		}
		if err == nil {
			err = answerPicture(req, stdout)
		}
		if err != nil {
			_, _ = fmt.Fprintln(stderr, err)
		}
		return dochelper.ExitCode(err)
	}
	if s, ok, err := dochelper.ParseOCRServing(args); ok {
		if err == nil {
			err = serveOCR(s, stdin, stdout)
		}
		if err != nil {
			_, _ = fmt.Fprintln(stderr, err)
		}
		return dochelper.ExitCode(err)
	}
	left, err := makeThumbnail(args)
	for _, e := range []error{left, err} {
		if e != nil {
			_, _ = fmt.Fprintln(stderr, e)
		}
	}
	return dochelper.ExitCode(err)
}

// answerPicture answers a picture request: a model drawn
// (dochelper.ModelFormatOf its name), else a picture decoded.
func answerPicture(req dochelper.PictureRequest, stdout io.Writer) error {
	if f, ok := dochelper.ModelFormatOf(req.Input); ok {
		return model.Answer(req, f, stdout)
	}
	return confined.Answer(req)
}

// makeThumbnail writes the thumbnail args ask for, or fails with err; left
// is what a page drawn in part, or a model drawn without a texture it
// names, left out.
func makeThumbnail(args []string) (left, err error) {
	req, err := dochelper.ParseRequest(args)
	if err != nil {
		return nil, err
	}
	if err := dochelper.LimitMemory(req.Memory); err != nil {
		return nil, err
	}
	docrender.AddFontDirs(req.FontDirs)
	o, err := docrender.Options(req.Zone, req.Languages)
	if err != nil {
		return nil, err
	}
	o.Now = req.Now
	if f, ok := dochelper.ModelFormatOf(req.Input); ok {
		img, parts, err := model.Draw(req.Input, f, req.Size, dochelper.ModelView{})
		if err != nil {
			return nil, err
		}
		return errors.Join(parts...), writePNG(req.Output, img)
	}
	if picture, err := confined.IsFile(req.Input); err != nil || picture {
		if err != nil {
			return nil, err
		}
		return nil, confined.Thumbnail(req)
	}
	if message, err := docrender.IsMessage(req.Input); err != nil || message {
		if err != nil {
			return nil, err
		}
		img, err := docrender.MessageThumbnail(req.Input, req.Size, htmlview.DesktopFonts(config.DefaultsGeneral, log.Default()), req.Zone)
		if err != nil {
			return nil, err
		}
		return nil, writePNG(req.Output, img)
	}
	doc, err := docrender.Open(req.Input, o)
	if err != nil {
		return nil, err
	}
	img, left := doc.Render(0, req.Size, req.Size)
	if err := doc.Close(); err != nil {
		return nil, errors.Join(left, err)
	}
	if img == nil {
		return nil, left
	}
	if err := writePNG(req.Output, img); err != nil {
		return nil, err
	}
	return left, nil
}

// serve serves one document as s says, reading requests from stdin and
// answering on stdout until it is told to close or stdin ends.
func serve(s dochelper.Serving, stdin io.Reader, stdout io.Writer) error {
	if err := s.Memory.Limit(); err != nil {
		return err
	}
	docrender.AddFontDirs(s.FontDirs)
	r, err := docrender.NewReader(s.Zone, s.Languages)
	if err != nil {
		return err
	}
	return dochelper.Serve(stdin, stdout, r)
}

// writePNG writes img to path as a PNG.
func writePNG(path string, img image.Image) error {
	f, err := os.Create(path) //nolint:gosec // the output its command line names
	if err != nil {
		return fmt.Errorf("%s: %w", dochelper.Program, err)
	}
	w := bufio.NewWriter(f)
	err = (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(w, img)
	if err == nil {
		err = w.Flush()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("%s: writing %s: %w", dochelper.Program, path, err)
	}
	return nil
}

type ocrHandler struct {
	reader *ocr.Reader
}

func (h *ocrHandler) Read(path string) (dochelper.ImageText, error) {
	img, err := openImage(path)
	if err != nil {
		return dochelper.ImageText{}, err
	}
	if h.reader == nil {
		faces, err := fontfiles.UnsharedFonts()
		if err != nil {
			return dochelper.ImageText{}, fmt.Errorf("%s: loading fonts: %w", dochelper.Program, err)
		}
		if h.reader, err = ocr.New(faces...); err != nil {
			return dochelper.ImageText{}, fmt.Errorf("%s: %w", dochelper.Program, err)
		}
	}
	text, err := h.reader.Read(context.Background(), img)
	if err != nil {
		return dochelper.ImageText{}, err
	}
	return dochelper.ImageText{Size: img.Rect.Size(), Text: text}, nil
}

func openImage(path string) (*image.RGBA, error) {
	if err := checkImageSize(path); err != nil {
		return nil, err
	}
	img, err := helped.Open(path)
	if err != nil {
		if errors.Is(err, dochelper.ErrDamaged) || errors.Is(err, dochelper.ErrTooLarge) || errors.Is(err, dochelper.ErrUnsupported) {
			return nil, err
		}
		return nil, fmt.Errorf("%w: %w", dochelper.ErrDamaged, err)
	}
	b := img.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 || b.Dx() > dochelper.MaxImagePixels/b.Dy() {
		return nil, fmt.Errorf("%w: %s is %dx%d pixels", dochelper.ErrTooLarge, path, b.Dx(), b.Dy())
	}
	out := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(out, out.Rect, img, b.Min, draw.Src)
	return out, nil
}

func checkImageSize(path string) error {
	f, err := os.Open(path) //nolint:gosec // the input the helper was asked to read
	if err != nil {
		return fmt.Errorf("%w: %w", dochelper.ErrDamaged, err)
	}
	defer func() { _ = f.Close() }()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return nil
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > dochelper.MaxImagePixels/cfg.Height {
		return fmt.Errorf("%w: %s is %dx%d pixels", dochelper.ErrTooLarge, path, cfg.Width, cfg.Height)
	}
	return nil
}

func serveOCR(s dochelper.OCRServing, stdin io.Reader, stdout io.Writer) error {
	if err := lowerPriority(); err != nil {
		log.Printf("%s: %v", dochelper.Program, err)
	}
	if err := s.Memory.Limit(); err != nil {
		return err
	}
	return dochelper.ServeOCR(stdin, stdout, &ocrHandler{})
}
