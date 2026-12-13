package dochelper

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"image"
	"io"
	"log"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// PictureCommand is the first argument of a helper decoding one picture
// of a format decoded only in the helper (imagedecode.ConfinedTypes).
const PictureCommand = "picture"

// PictureMemory is what a helper decoding one picture may hold: its
// pixels, at most MaxPictureBytes of them, and the planes they are made
// from.
const PictureMemory = 2 << 30

// MaxPictureBytes bounds the decoded pixels a picture request may ask
// for, four bytes a pixel.
const MaxPictureBytes = 1 << 30

// PictureRequest is one picture: the file at Input decoded, of at most
// MaxPixels pixels, written to Output as its pixels (WritePixels) by a
// helper holding at most Memory bytes; a 3D model seen as View turns it.
type PictureRequest struct {
	Input, Output string
	MaxPixels     int
	Memory        int64
	View          ModelView
}

// ModelView is how far a 3D model is turned from the view it is first
// seen in: its yaw about its up axis and its pitch toward or away from
// the viewer, in degrees.
type ModelView struct {
	Yaw, Pitch float64
}

// MaxModelTurn bounds a view's yaw and pitch, either way.
const MaxModelTurn = 1 << 20

const (
	maxPixelsFlag = "max-pixels"
	yawFlag       = "yaw"
	pitchFlag     = "pitch"
)

// Args is the helper's command line for r, after the program.
func (r PictureRequest) Args() []string {
	return []string{
		PictureCommand, "-" + maxPixelsFlag, strconv.Itoa(r.MaxPixels), "-" + memoryFlag, strconv.FormatInt(r.Memory, 10),
		"-" + yawFlag, strconv.FormatFloat(r.View.Yaw, 'g', -1, 64), "-" + pitchFlag, strconv.FormatFloat(r.View.Pitch, 'g', -1, 64),
		"--", r.Input, r.Output,
	}
}

// ParsePicture reads the command line PictureRequest's Args wrote, and
// is false for one that does not start with PictureCommand.
func ParsePicture(args []string) (PictureRequest, bool, error) {
	if len(args) == 0 || args[0] != PictureCommand {
		return PictureRequest{}, false, nil
	}
	var r PictureRequest
	fs := flag.NewFlagSet(Program+" "+PictureCommand, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.IntVar(&r.MaxPixels, maxPixelsFlag, 0, "")
	fs.Int64Var(&r.Memory, memoryFlag, 0, "")
	fs.Float64Var(&r.View.Yaw, yawFlag, 0, "")
	fs.Float64Var(&r.View.Pitch, pitchFlag, 0, "")
	if err := fs.Parse(args[1:]); err != nil {
		return PictureRequest{}, true, fmt.Errorf("%s %s: %w", Program, PictureCommand, err)
	}
	switch {
	case fs.NArg() != 2 || fs.Arg(0) == "" || fs.Arg(1) == "":
		return PictureRequest{}, true, fmt.Errorf("%s %s: want an input and an output, got %q", Program, PictureCommand, fs.Args())
	case r.MaxPixels < 1 || r.MaxPixels > MaxPictureBytes/4:
		return PictureRequest{}, true, fmt.Errorf("%s %s: %d pixels is not within 1 to %d", Program, PictureCommand, r.MaxPixels, MaxPictureBytes/4)
	case r.Memory <= 0:
		return PictureRequest{}, true, fmt.Errorf("%s %s: memory %d is not positive", Program, PictureCommand, r.Memory)
	case !(math.Abs(r.View.Yaw) <= MaxModelTurn) || !(math.Abs(r.View.Pitch) <= MaxModelTurn):
		return PictureRequest{}, true, fmt.Errorf("%s %s: a view of yaw %v and pitch %v is not within %d degrees", Program, PictureCommand, r.View.Yaw, r.View.Pitch, MaxModelTurn)
	}
	r.Input, r.Output = fs.Arg(0), fs.Arg(1)
	return r, true, nil
}

// pixelsMagic begins a file of pixels WritePixels writes.
const pixelsMagic = "lyspix\x00\x01"

// WritePixels writes img to w as a file of pixels: pixelsMagic, its
// width and height as big-endian uint32s, then its non-premultiplied
// RGBA rows.
func WritePixels(w io.Writer, img *image.NRGBA) error {
	b := img.Bounds()
	head := make([]byte, 0, len(pixelsMagic)+8)
	head = append(head, pixelsMagic...)
	head = binary.BigEndian.AppendUint32(head, uint32(b.Dx())) //nolint:gosec // a picture's side, within MaxPixels
	head = binary.BigEndian.AppendUint32(head, uint32(b.Dy())) //nolint:gosec // as above
	bw := bufio.NewWriter(w)
	if _, err := bw.Write(head); err != nil {
		return fmt.Errorf("%s: writing pixels: %w", Program, err)
	}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		i := img.PixOffset(b.Min.X, y)
		if _, err := bw.Write(img.Pix[i : i+4*b.Dx()]); err != nil {
			return fmt.Errorf("%s: writing pixels: %w", Program, err)
		}
	}
	if err := bw.Flush(); err != nil {
		return fmt.Errorf("%s: writing pixels: %w", Program, err)
	}
	return nil
}

// ReadPixels reads a file of pixels WritePixels wrote, of at most
// maxPixels pixels and exactly as many bytes as its size says, into the
// raster alloc makes of its size (premultiplied, as image.RGBA holds
// them): a row at a time, so no copy of the pixels is held besides the
// raster, which may live off the Go heap.
func ReadPixels(path string, maxPixels int, alloc func(w, h int) (*image.RGBA, error)) (*image.RGBA, error) {
	f, err := os.Open(path) //nolint:gosec // the output the helper was asked to write
	if err != nil {
		return nil, fmt.Errorf("%s: reading pixels: %w", Program, err)
	}
	defer f.Close()
	br := bufio.NewReaderSize(f, pixelsReadSize)
	head := make([]byte, len(pixelsMagic)+8)
	if _, err := io.ReadFull(br, head); err != nil || string(head[:len(pixelsMagic)]) != pixelsMagic {
		return nil, fmt.Errorf("%s: %s is no file of pixels: %w", Program, path, errors.Join(errProtocol, err))
	}
	w, h := int(binary.BigEndian.Uint32(head[len(pixelsMagic):])), int(binary.BigEndian.Uint32(head[len(pixelsMagic)+4:]))
	if w < 1 || h < 1 || w > maxPixels/h {
		return nil, fmt.Errorf("%w: %s holds %dx%d pixels, past %d", errProtocol, path, w, h, maxPixels)
	}
	img, err := alloc(w, h)
	if err != nil {
		return nil, fmt.Errorf("%s: a raster for %dx%d pixels: %w", Program, w, h, err)
	}
	row := make([]byte, 4*w)
	for y := range h {
		if _, err := io.ReadFull(br, row); err != nil {
			return img, fmt.Errorf("%w: %s cut short: %w", errProtocol, path, err)
		}
		dst := img.Pix[y*img.Stride : y*img.Stride+4*w]
		for i := 0; i < len(row); i += 4 {
			a := uint32(row[i+3])
			dst[i] = uint8(uint32(row[i]) * a / 255)     //nolint:gosec // a byte times a byte over 255
			dst[i+1] = uint8(uint32(row[i+1]) * a / 255) //nolint:gosec // as above
			dst[i+2] = uint8(uint32(row[i+2]) * a / 255) //nolint:gosec // as above
			dst[i+3] = row[i+3]
		}
	}
	if n, _ := br.Read(make([]byte, 1)); n != 0 {
		return img, fmt.Errorf("%w: %s holds more than its %dx%d pixels", errProtocol, path, w, h)
	}
	return img, nil
}

// pixelsReadSize is the buffer a file of pixels is read through.
const pixelsReadSize = 64 << 10

// RunError is the helper's failure and the start of what it printed.
type RunError struct {
	Err    error
	Output []byte
}

func (e *RunError) Error() string {
	return fmt.Sprintf("%v: %s", e.Err, strings.TrimSpace(string(e.Output)))
}

func (e *RunError) Unwrap() error { return e.Err }

// Run runs the helper at path with args, started as Command starts it,
// until it exits, timeout passes or ctx ends; a failure is a *RunError
// wrapped in the error its exit status tells, where it tells one.
func Run(ctx context.Context, path string, args []string, timeout time.Duration) error {
	_, err := run(ctx, path, args, timeout)
	return err
}

// run is Run, and the start of what the helper printed when it
// succeeds.
func run(ctx context.Context, path string, args []string, timeout time.Duration) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	out := &Head{Limit: OutputBytes}
	cmd := Command(ctx, path, args)
	cmd.Stdout, cmd.Stderr = out, out
	err := cmd.Run()
	if err == nil {
		return out.Bytes(), nil
	}
	if ctx.Err() != nil {
		err = fmt.Errorf("%w (%w)", err, ctx.Err())
	}
	failed := &RunError{Err: err, Output: out.Bytes()}
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		if told := ExitError(exit.ExitCode(), out.Bytes()); told != nil {
			return nil, fmt.Errorf("%w: %w", told, failed)
		}
	}
	return nil, failed
}

// DecodePicture has the helper at path decode the picture at input, of
// at most maxPixels pixels, within timeout, writing its pixels to a
// private directory of its own, removed after they are read into the
// raster alloc makes (ReadPixels). What the helper says of a picture it
// decoded (a colour profile it shows the picture without) is logged. A
// raster made before a failure is the caller's to free.
func DecodePicture(ctx context.Context, path, input string, maxPixels int, timeout time.Duration, alloc func(w, h int) (*image.RGBA, error)) (*image.RGBA, error) {
	return DecodeModelPicture(ctx, path, input, ModelView{}, maxPixels, timeout, alloc)
}

// DecodeModelPicture is DecodePicture of the 3D model at input seen as
// view.
func DecodeModelPicture(ctx context.Context, path, input string, view ModelView, maxPixels int, timeout time.Duration, alloc func(w, h int) (*image.RGBA, error)) (*image.RGBA, error) {
	dir, err := os.MkdirTemp("", Program+"-")
	if err != nil {
		return nil, fmt.Errorf("%s on %s: %w", Program, input, err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	req := PictureRequest{Input: input, Output: filepath.Join(dir, "pixels"), MaxPixels: maxPixels, Memory: PictureMemory, View: view}
	said, err := run(ctx, path, req.Args(), timeout)
	if err != nil {
		return nil, fmt.Errorf("%s on %s: %w", Program, input, err)
	}
	if said = bytes.TrimSpace(said); len(said) > 0 {
		log.Printf("%s on %s: %s", Program, input, said)
	}
	img, err := ReadPixels(req.Output, maxPixels, alloc)
	if err != nil {
		return img, fmt.Errorf("%s on %s: %w", Program, input, err)
	}
	return img, nil
}
