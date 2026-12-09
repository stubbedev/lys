package splashframe

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/atomicfile"
)

// GreeterFramePath is where the greeter records the frame it hands to the
// session's compositor, with one picture of that frame per output beside
// it in the same directory. The directory is the greeter user's and world
// readable: the greeter runs unprivileged and the session's own user reads
// what it leaves.
const GreeterFramePath = "/run/lys-login/handover/greeter-frame.json"

// HandOverMargin is how long before a session's start the greeter's frame
// may have been written and still be that session's. The greeter records
// the frame between the authentication and the request that starts the
// session, so a frame always precedes the compositor it is for: one older
// than the compositor's own start by more than this is an earlier login's,
// left behind by a greeter that could not hand it to anyone.
const HandOverMargin = 30 * time.Second

// GreeterFrame is the greeter's screen as the session's compositor takes it
// over: the picture the greeter showed on every output when it made way,
// and when it recorded it.
//
// What a reader needs of the greeter's frame is not what it needs of the
// splash's [LastFrame]: a splash's frame is a colour and a logo, which the
// greeter draws again from the same grid, while the greeter's is its whole
// screen, background, logo and form, so every output carries the picture
// itself, a PNG beside the record that names it.
type GreeterFrame struct {
	// Written is when the greeter recorded the frame, which says whether
	// it is this session's or an earlier login's ([HandOverMargin]).
	Written time.Time
	Outputs []GreeterOutput
}

// GreeterOutput is the greeter's picture on one output: its connector, the
// frame's size in device pixels, the scale it was drawn at, and the picture
// itself.
type GreeterOutput struct {
	Name    string
	Size    image.Point
	Scale   int
	Picture image.Image
}

// greeterRecord is a record as its file holds it: the outputs' pictures by
// the name of the file beside it.
type greeterRecord struct {
	Written time.Time
	Outputs []greeterRecordOutput
}

type greeterRecordOutput struct {
	Name    string
	Size    image.Point
	Scale   int
	Picture string
}

type wireGreeterOutput struct {
	Name    string `json:"name"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
	Scale   int    `json:"scale"`
	Picture string `json:"picture"`
}

type wireGreeterFrame struct {
	Written string              `json:"written"`
	Outputs []wireGreeterOutput `json:"outputs"`
}

// pictureName is the file name of the i-th output's picture, beside the
// record.
func pictureName(i int) string { return fmt.Sprintf("greeter-frame-%d.png", i) }

// checkOutput reports what keeps one output of a record from being recorded
// or read, remembering the names it has seen so a duplicate is one too.
func checkOutput(name string, size image.Point, scale int, seen map[string]bool) error {
	if name == "" || size.X <= 0 || size.Y <= 0 || scale < 1 {
		return fmt.Errorf("outputs: %q at %dx%d scale %d needs a name, a positive size and a scale of at least 1", name, size.X, size.Y, scale)
	}
	if seen[name] {
		return fmt.Errorf("outputs: %s twice", name)
	}
	seen[name] = true
	return nil
}

// record is f as its file holds it.
func (f GreeterFrame) record() greeterRecord {
	r := greeterRecord{Written: f.Written, Outputs: make([]greeterRecordOutput, len(f.Outputs))}
	for i, o := range f.Outputs {
		r.Outputs[i] = greeterRecordOutput{Name: o.Name, Size: o.Size, Scale: o.Scale, Picture: pictureName(i)}
	}
	return r
}

// check reports what keeps f from being recorded.
func (f GreeterFrame) check() error {
	if f.Written.IsZero() {
		return errors.New("written: no time")
	}
	if len(f.Outputs) == 0 {
		return errors.New("outputs: none")
	}
	seen := make(map[string]bool, len(f.Outputs))
	for _, o := range f.Outputs {
		if err := checkOutput(o.Name, o.Size, o.Scale, seen); err != nil {
			return err
		}
		if o.Picture == nil || o.Picture.Bounds().Size() != o.Size {
			return fmt.Errorf("outputs: %s's picture is not a frame of %dx%d", o.Name, o.Size.X, o.Size.Y)
		}
	}
	return nil
}

// encode is r as its file holds it.
func (r greeterRecord) encode() ([]byte, error) {
	w := wireGreeterFrame{Written: r.Written.UTC().Format(time.RFC3339Nano), Outputs: make([]wireGreeterOutput, len(r.Outputs))}
	for i, o := range r.Outputs {
		w.Outputs[i] = wireGreeterOutput{Name: o.Name, Width: o.Size.X, Height: o.Size.Y, Scale: o.Scale, Picture: o.Picture}
	}
	data, err := json.Marshal(w)
	if err != nil {
		return nil, fmt.Errorf("splashframe: record the greeter's frame: %w", err)
	}
	return append(data, '\n'), nil
}

// parseRecord reads a record encode wrote: every field present and valid, at
// least one output, and every output's picture named by a file in the
// record's own directory.
func parseRecord(data []byte) (greeterRecord, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var w wireGreeterFrame
	if err := dec.Decode(&w); err != nil {
		return greeterRecord{}, err
	}
	written, err := time.Parse(time.RFC3339Nano, w.Written)
	if err != nil {
		return greeterRecord{}, fmt.Errorf("written: %w", err)
	}
	if len(w.Outputs) == 0 {
		return greeterRecord{}, errors.New("outputs: none")
	}
	r := greeterRecord{Written: written, Outputs: make([]greeterRecordOutput, len(w.Outputs))}
	seen := make(map[string]bool, len(w.Outputs))
	for i, o := range w.Outputs {
		size := image.Pt(o.Width, o.Height)
		if err := checkOutput(o.Name, size, o.Scale, seen); err != nil {
			return greeterRecord{}, err
		}
		if o.Picture == "" || filepath.Base(o.Picture) != o.Picture || strings.HasPrefix(o.Picture, ".") {
			return greeterRecord{}, fmt.Errorf("outputs: %s's picture %q is not a name in the record's directory", o.Name, o.Picture)
		}
		r.Outputs[i] = greeterRecordOutput{Name: o.Name, Size: size, Scale: o.Scale, Picture: o.Picture}
	}
	return r, nil
}

// SaveGreeterFrame records f at path, replacing what was there whole: every
// output's picture beside the record first, then the record itself, which is
// what a reader looks for, so a frame it finds always has its pictures.
func SaveGreeterFrame(path string, f GreeterFrame) error {
	if err := f.check(); err != nil {
		return fmt.Errorf("splashframe: record the greeter's frame: %w", err)
	}
	data, err := f.record().encode()
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil { //nolint:gosec // the session's compositor, another user, reads the frame
		return fmt.Errorf("splashframe: create the directory of %s: %w", path, err)
	}
	written := make(map[string]bool, len(f.Outputs))
	for i, o := range f.Outputs {
		var buf bytes.Buffer
		if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, o.Picture); err != nil {
			return fmt.Errorf("splashframe: record %s's picture: %w", o.Name, err)
		}
		name := pictureName(i)
		if err := atomicfile.WriteFile(filepath.Join(dir, name), buf.Bytes(), 0o644); err != nil {
			return fmt.Errorf("splashframe: record %s's picture in %s: %w", o.Name, dir, err)
		}
		written[name] = true
	}
	if err := atomicfile.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("splashframe: record the greeter's frame in %s: %w", path, err)
	}
	return dropStalePictures(dir, written)
}

// dropStalePictures removes the pictures a frame from an earlier login left
// in dir, which no record names any more.
func dropStalePictures(dir string, written map[string]bool) error {
	stale, err := filepath.Glob(filepath.Join(dir, "greeter-frame-*.png"))
	if err != nil {
		return fmt.Errorf("splashframe: list the pictures in %s: %w", dir, err)
	}
	var errs []error
	for _, name := range stale {
		if written[filepath.Base(name)] {
			continue
		}
		if err := os.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, fmt.Errorf("splashframe: remove the earlier frame's picture %s: %w", name, err))
		}
	}
	return errors.Join(errs...)
}

// LoadGreeterFrame reads the record at path as the frame for the session the
// compositor started at started; with no frame handed over there is none, and
// the error is fs.ErrNotExist. A frame written more than [HandOverMargin]
// before started is an earlier login's, and an error naming both times.
func LoadGreeterFrame(path string, started time.Time) (GreeterFrame, error) {
	data, err := os.ReadFile(path) //nolint:gosec // the record's path is fixed
	if err != nil {
		return GreeterFrame{}, fmt.Errorf("splashframe: read the greeter's frame: %w", err)
	}
	r, err := parseRecord(data)
	if err != nil {
		return GreeterFrame{}, fmt.Errorf("splashframe: the greeter's frame in %s: %w", path, err)
	}
	if age := started.Sub(r.Written); age > HandOverMargin {
		return GreeterFrame{}, fmt.Errorf("splashframe: the greeter's frame in %s was written %s before this session started: it is an earlier login's",
			path, age.Round(time.Millisecond))
	}
	f := GreeterFrame{Written: r.Written, Outputs: make([]GreeterOutput, len(r.Outputs))}
	for i, o := range r.Outputs {
		img, err := loadPicture(filepath.Dir(path), o)
		if err != nil {
			return GreeterFrame{}, fmt.Errorf("splashframe: the greeter's frame in %s: %w", path, err)
		}
		f.Outputs[i] = GreeterOutput{Name: o.Name, Size: o.Size, Scale: o.Scale, Picture: img}
	}
	return f, nil
}

// loadPicture reads and decodes one output's picture from dir.
func loadPicture(dir string, o greeterRecordOutput) (image.Image, error) {
	data, err := os.ReadFile(filepath.Join(dir, o.Picture)) //nolint:gosec // a name beside the record, checked by parseRecord
	if err != nil {
		return nil, fmt.Errorf("%s's picture: %w", o.Name, err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%s's picture %s: %w", o.Name, o.Picture, err)
	}
	if size := img.Bounds().Size(); size != o.Size {
		return nil, fmt.Errorf("%s's picture is %dx%d, the record says %dx%d", o.Name, size.X, size.Y, o.Size.X, o.Size.Y)
	}
	return img, nil
}

// TakeGreeterFrame is [LoadGreeterFrame] for the compositor that takes the
// frame over: the record and its pictures are removed once read, so a later
// login cannot find them. A frame that does not load is left where it is, and
// one that cannot be removed is reported with the frame still returned.
func TakeGreeterFrame(path string, started time.Time) (GreeterFrame, error) {
	f, err := LoadGreeterFrame(path, started)
	if err != nil {
		return GreeterFrame{}, err
	}
	dir := filepath.Dir(path)
	names := []string{path}
	for i := range f.Outputs {
		names = append(names, filepath.Join(dir, pictureName(i)))
	}
	var errs []error
	for _, name := range names {
		if err := os.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, fmt.Errorf("splashframe: remove %s: %w", name, err))
		}
	}
	return f, errors.Join(errs...)
}
