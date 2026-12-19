package dochelper

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"io"
	"log"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

// OCRCommand is the helper's image-text subcommand.
const OCRCommand = "ocr"

// OCRMemory is the memory cap of the OCR helper.
var OCRMemory = Memory{Hard: 512 << 20, Soft: 192 << 20}

// OCRTimeout bounds one image's OCR request.
const OCRTimeout = 30 * time.Second

// MaxImagePixels is the largest screenshot OCR accepts.
const MaxImagePixels = 1 << 25

// OCRServing is the helper configuration for OCR.
type OCRServing struct {
	Memory Memory
}

// Args are the helper's serving arguments for OCR.
func (s OCRServing) Args() []string {
	return []string{OCRCommand, "-" + memoryFlag, strconv.FormatInt(s.Memory.Hard, 10), "-" + softMemoryFlag, strconv.FormatInt(s.Memory.Soft, 10)}
}

// ParseOCRServing reads the helper's OCR serving arguments, if they are its.
func ParseOCRServing(args []string) (OCRServing, bool, error) {
	if len(args) == 0 || args[0] != OCRCommand {
		return OCRServing{}, false, nil
	}
	var s OCRServing
	fs := flag.NewFlagSet(Program+" "+OCRCommand, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Int64Var(&s.Memory.Hard, memoryFlag, 0, "")
	fs.Int64Var(&s.Memory.Soft, softMemoryFlag, 0, "")
	if err := fs.Parse(args[1:]); err != nil {
		return OCRServing{}, true, fmt.Errorf("%s: %w", Program, err)
	}
	if fs.NArg() != 0 {
		return OCRServing{}, true, fmt.Errorf("%s %s: unexpected arguments %q", Program, OCRCommand, fs.Args())
	}
	if err := s.Memory.validate(); err != nil {
		return OCRServing{}, true, err
	}
	return s, true, nil
}

// ImageTextRequest asks the helper for the text in one image.
type ImageTextRequest struct {
	Input string
}

// ImageText is the helper's OCR answer: the text in the image, each
// character boxed in the image's pixels, and the size in pixels of the
// image read, turned as its file says it shows.
type ImageText struct {
	Size image.Point
	Text Text
}

func (t ImageText) validate() error {
	if t.Size.X <= 0 || t.Size.Y <= 0 {
		return fmt.Errorf("%w: the text of an image of %v pixels", errProtocol, t.Size)
	}
	return t.Text.validate()
}

// OCRHandler reads the text out of an image path.
type OCRHandler interface {
	Read(path string) (ImageText, error)
}

// ServeOCR answers image-text requests until the stream closes.
func ServeOCR(r io.Reader, w io.Writer, h OCRHandler) error {
	br := bufio.NewReader(r)
	bw := bufio.NewWriter(w)
	for {
		k, body, err := readFrame(br)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		switch k {
		case kindImageText:
			var req ImageTextRequest
			if err := readJSON(k, body, &req); err != nil {
				return err
			}
			if req.Input == "" {
				if err := writeFrame(bw, kindFailed, failureBody(fmt.Errorf("%s: an empty image path", Program))); err != nil {
					return err
				}
				continue
			}
			text, err := h.Read(req.Input)
			if err != nil {
				if err := writeFrame(bw, kindFailed, failureBody(err)); err != nil {
					return err
				}
				continue
			}
			if err := writeJSON(bw, k, text); err != nil {
				return err
			}
		case kindClose:
			if len(body) != 0 {
				return fmt.Errorf("%w: a close request of %d bytes", errProtocol, len(body))
			}
			return writeFrame(bw, k)
		default:
			return fmt.Errorf("%w: a %v request", errProtocol, k)
		}
	}
}

// OCRClient keeps one confined OCR helper for serial image-text requests.
type OCRClient struct {
	start   func() (*Process, error)
	timeout time.Duration

	mu     sync.Mutex
	proc   *Process
	closed bool
}

// NewOCRClient starts an OCR helper as needed, bounding each request by timeout.
func NewOCRClient(start func() (*Process, error), timeout time.Duration) *OCRClient {
	return &OCRClient{start: start, timeout: timeout}
}

// OCRStarter starts the OCR helper binary with its serving arguments.
func OCRStarter(path string, s OCRServing) func() (*Process, error) {
	return func() (*Process, error) {
		return StartProcess(ocrCommand(context.Background(), path, s.Args()))
	}
}

// OCROpener is a client reading the text in images through the helper
// at path, "" for the running program's own; where the helper is not
// found, every reading fails with why.
func OCROpener(path string) *OCRClient {
	helper, err := Locate(path)
	if err != nil {
		log.Printf("%s: images cannot be read: %v", Program, err)
		return NewOCRClient(func() (*Process, error) { return nil, err }, OCRTimeout)
	}
	return NewOCRClient(OCRStarter(helper, OCRServing{Memory: OCRMemory}), OCRTimeout)
}

var errOCRClosed = errors.New(Program + ": the helper is closed")

// Text returns the text the helper reads in the image at path.
func (c *OCRClient) Text(ctx context.Context, path string) (string, error) {
	t, err := c.Read(ctx, path)
	return t.Text.String(), err
}

// Read returns the text the helper reads in the image at path, each
// character where it lies in the image.
func (c *OCRClient) Read(ctx context.Context, path string) (ImageText, error) {
	if err := ctx.Err(); err != nil {
		return ImageText{}, context.Cause(ctx)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return ImageText{}, context.Cause(ctx)
	}
	if c.closed {
		return ImageText{}, errOCRClosed
	}
	if c.proc == nil {
		p, err := c.start()
		if err != nil {
			return ImageText{}, err
		}
		c.proc = p
	}
	body, err := json.Marshal(ImageTextRequest{Input: path})
	if err != nil {
		return ImageText{}, fmt.Errorf("%s: encoding an image text request: %w", Program, err)
	}
	reply, err := c.exchange(ctx, kindImageText, body)
	if err != nil {
		return ImageText{}, err
	}
	var out ImageText
	if err := readJSON(kindImageText, reply, &out); err != nil {
		return ImageText{}, errors.Join(err, c.discard())
	}
	if err := out.validate(); err != nil {
		return ImageText{}, errors.Join(fmt.Errorf("reading the text of %s: %w", path, err), c.discard())
	}
	return out, nil
}

// Close stops the helper and refuses later requests.
func (c *OCRClient) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closed = true
	if c.proc == nil {
		return nil
	}
	p := c.proc
	_, err := c.exchange(context.Background(), kindClose, nil)
	if c.proc == nil {
		return err
	}
	c.proc = nil
	return errors.Join(err, p.Wait())
}

func (c *OCRClient) exchange(ctx context.Context, k kind, body []byte) ([]byte, error) {
	p := c.proc
	var timedOut atomic.Bool
	timer := time.AfterFunc(c.timeout, func() {
		timedOut.Store(true)
		p.Kill()
	})
	stop := context.AfterFunc(ctx, p.Kill)
	defer stop()
	var parts [][]byte
	if body != nil {
		parts = [][]byte{body}
	}
	err := writeFrame(p.w, k, parts...)
	var rk kind
	var reply []byte
	if err == nil {
		rk, reply, err = readFrame(p.r)
	}
	ctxDone := !stop()
	if !timer.Stop() || timedOut.Load() {
		if ctx.Err() != nil {
			return nil, errors.Join(context.Cause(ctx), c.discard())
		}
		return nil, errors.Join(fmt.Errorf("%w: a %v request over %v", ErrTimeout, k, c.timeout), c.discard())
	}
	if ctxDone || ctx.Err() != nil {
		return nil, errors.Join(context.Cause(ctx), c.discard())
	}
	if err == nil && rk != k && rk != kindFailed {
		err = fmt.Errorf("%w: a %v reply to a %v request", errProtocol, rk, k)
	}
	if errors.Is(err, errProtocol) {
		return nil, errors.Join(fmt.Errorf("a %v request: %w", k, err), c.discard())
	}
	if err != nil {
		if exit := c.reap(); exit != nil {
			return nil, fmt.Errorf("%w: a %v request: %w", ErrHelperDied, k, exit)
		}
		return nil, fmt.Errorf("a %v request: %w", k, err)
	}
	if rk == kindFailed {
		return nil, readFailure(reply)
	}
	return reply, nil
}

func (c *OCRClient) reap() error {
	p := c.proc
	c.proc = nil
	p.Kill()
	return p.Wait()
}

func (c *OCRClient) discard() error {
	p := c.proc
	if p == nil {
		return nil
	}
	c.proc = nil
	p.Kill()
	return p.Wait()
}
