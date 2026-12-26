package iwa

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"path"
	"slices"
	"strings"

	"github.com/stubbedev/lys/lib/intconv"
)

// ErrUnsupported is a document of a kind, or a form, the package does
// not read.
var ErrUnsupported = errors.New("iwa: unsupported document")

// The bounds of reading a document: the bytes all its archives
// decompress to, and the objects they hold.
const (
	MaxArchiveBytes = 1 << 28
	MaxObjects      = 1 << 20
)

// Parts are the files of an iWork document: their names, and how each
// one reads.
type Parts struct {
	Names []string
	Read  func(name string) ([]byte, error)
}

// Store is a document's objects, by identifier, each its first
// message, and the files its data references name, by identifier.
type Store struct {
	objects map[uint64]Message
	files   map[uint64][]string
	parts   Parts
}

// Open reads the objects of every archive of the document's Index (a
// folder of .iwa files, or the zip Index.zip older versions keep them
// in), within MaxArchiveBytes and MaxObjects, and the names of the data
// files Metadata.iwa lists.
func Open(p Parts) (*Store, error) {
	s := &Store{objects: map[uint64]Message{}, files: map[uint64][]string{}, parts: p}
	budget := MaxArchiveBytes
	var archives []string
	for _, n := range p.Names {
		if strings.HasPrefix(n, "Index/") && strings.HasSuffix(n, ".iwa") {
			archives = append(archives, n)
		}
	}
	for _, name := range archives {
		b, err := p.Read(name)
		if err != nil {
			return nil, fmt.Errorf("iwa: reading %s: %w", name, err)
		}
		if err := s.add(name, b, &budget); err != nil {
			return nil, err
		}
	}
	if len(archives) == 0 && slices.Contains(p.Names, indexZip) {
		if err := s.addIndexZip(&budget); err != nil {
			return nil, err
		}
	}
	if len(s.objects) == 0 {
		return nil, fmt.Errorf("%w: no archive holds any object", ErrUnsupported)
	}
	if err := s.readFiles(); err != nil {
		return nil, err
	}
	return s, nil
}

// indexZip is the zip older versions keep a document's archives in.
const indexZip = "Index.zip"

// addIndexZip reads the objects of the archives in Index.zip.
func (s *Store) addIndexZip(budget *int) error {
	b, err := s.parts.Read(indexZip)
	if err != nil {
		return fmt.Errorf("iwa: reading %s: %w", indexZip, err)
	}
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return fmt.Errorf("%w: %s: %w", ErrInvalid, indexZip, err)
	}
	for _, f := range z.File {
		if !strings.HasSuffix(f.Name, ".iwa") {
			continue
		}
		if f.CompressedSize64 > intconv.Clamp[uint64](*budget) {
			return fmt.Errorf("%w: %s of %d bytes", ErrTooLarge, f.Name, f.CompressedSize64)
		}
		rc, err := f.Open()
		if err != nil {
			return fmt.Errorf("%w: %s in %s: %w", ErrInvalid, f.Name, indexZip, err)
		}
		data, err := io.ReadAll(io.LimitReader(rc, int64(*budget)+1))
		_ = rc.Close()
		if err != nil {
			return fmt.Errorf("%w: %s in %s: %w", ErrInvalid, f.Name, indexZip, err)
		}
		if err := s.add(f.Name, data, budget); err != nil {
			return err
		}
	}
	return nil
}

// add reads the objects of the archive b, named name.
func (s *Store) add(name string, b []byte, budget *int) error {
	data, err := Decompress(b, *budget)
	if err != nil {
		return fmt.Errorf("iwa: reading %s: %w", name, err)
	}
	*budget -= len(data)
	objs, err := Objects(data)
	if err != nil {
		return fmt.Errorf("iwa: reading %s: %w", name, err)
	}
	for _, o := range objs {
		if len(o.Messages) == 0 {
			continue
		}
		if len(s.objects) >= MaxObjects {
			return fmt.Errorf("%w: more than %d objects", ErrTooLarge, MaxObjects)
		}
		if _, dup := s.objects[o.ID]; !dup {
			s.objects[o.ID] = o.Messages[0]
		}
	}
	return nil
}

// packageMetadata is the identifier of the object Metadata.iwa lists
// the document's data files in.
const packageMetadata = 2

// readFiles reads the data files the package metadata lists: each an
// identifier and its file under Data/, by the name it is kept by and
// the one it was made from, the first the package holds its file.
func (s *Store) readFiles() error {
	m, ok := s.objects[packageMetadata]
	if !ok {
		return nil
	}
	var r reading
	for _, f := range r.subs(Msg(m.Data), 4) {
		id, ok := r.uint(f, 1)
		if !ok {
			continue
		}
		for _, field := range []int{4, 3} {
			if n, ok := r.str(f, field); ok && n != "" && !strings.Contains(n, "..") {
				s.files[id] = append(s.files[id], path.Join("Data", n))
			}
		}
	}
	if r.err != nil {
		return fmt.Errorf("iwa: reading the package metadata: %w", r.err)
	}
	return nil
}

// object is the message of object id, false for one the store does not
// hold.
func (s *Store) object(id uint64) (Message, bool) {
	m, ok := s.objects[id]
	return m, ok
}

// file is the bytes of the data file id names, by the first of its
// names the package holds.
func (s *Store) file(id uint64) ([]byte, string, error) {
	var errs []error
	for _, name := range s.files[id] {
		if !slices.Contains(s.parts.Names, name) {
			continue
		}
		b, err := s.parts.Read(name)
		if err == nil {
			return b, name, nil
		}
		errs = append(errs, err)
	}
	return nil, "", fmt.Errorf("%w: no data file %d: %w", ErrInvalid, id, errors.Join(errs...))
}

// Msg is an encoded message.
type Msg []byte

// reading reads the fields of messages, keeping the first message that
// is not well formed as its error, after which every field reads as
// absent.
type reading struct {
	err error
}

// fields are the fields of m numbered n, in order.
func (r *reading) fields(m Msg, n int) []Field {
	if r.err != nil {
		return nil
	}
	var out []Field
	if err := Walk(m, func(f Field) error {
		if f.Number == n {
			out = append(out, f)
		}
		return nil
	}); err != nil {
		r.err = err
		return nil
	}
	return out
}

// last is the last field of m numbered n, as protocol buffers take a
// repeated scalar.
func (r *reading) last(m Msg, n int) (Field, bool) {
	fs := r.fields(m, n)
	if len(fs) == 0 {
		return Field{}, false
	}
	return fs[len(fs)-1], true
}

func (r *reading) uint(m Msg, n int) (uint64, bool) {
	f, ok := r.last(m, n)
	if !ok || f.Wire != Varint {
		return 0, false
	}
	return f.Value, true
}

func (r *reading) boolean(m Msg, n int) (bool, bool) {
	v, ok := r.uint(m, n)
	return v != 0, ok
}

// fixed32 is the 32-bit field n.
func (r *reading) fixed32(m Msg, n int) (uint32, bool) {
	f, ok := r.last(m, n)
	if !ok || f.Wire != Fixed32 {
		return 0, false
	}
	return uint32(f.Value), true //nolint:gosec // a fixed32 field's bits
}

// float is the 32-bit float field n, false for none or one not finite.
func (r *reading) float(m Msg, n int) (float32, bool) {
	bits, ok := r.fixed32(m, n)
	if !ok {
		return 0, false
	}
	v := math.Float32frombits(bits)
	if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
		return 0, false
	}
	return v, true
}

func (r *reading) str(m Msg, n int) (string, bool) {
	f, ok := r.last(m, n)
	if !ok || f.Wire != Bytes {
		return "", false
	}
	return string(f.Data), true
}

// sub is the message field n holds, merged where it repeats.
func (r *reading) sub(m Msg, n int) (Msg, bool) {
	fs := r.fields(m, n)
	if len(fs) == 0 {
		return nil, false
	}
	var out Msg
	for _, f := range fs {
		if f.Wire != Bytes {
			return nil, false
		}
		out = append(out, f.Data...)
	}
	return out, true
}

// subs are the messages the repeated field n holds.
func (r *reading) subs(m Msg, n int) []Msg {
	var out []Msg
	for _, f := range r.fields(m, n) {
		if f.Wire == Bytes {
			out = append(out, Msg(f.Data))
		}
	}
	return out
}

// first is the first message the repeated field n holds.
func (r *reading) first(m Msg, n int) (Msg, bool) {
	for _, f := range r.fields(m, n) {
		if f.Wire == Bytes {
			return Msg(f.Data), true
		}
	}
	return nil, false
}

// ref is the identifier the reference field n holds: a message whose
// field 1 is it.
func (r *reading) ref(m Msg, n int) (uint64, bool) {
	sub, ok := r.sub(m, n)
	if !ok {
		return 0, false
	}
	return r.uint(sub, 1)
}

// refs are the identifiers the repeated reference field n holds.
func (r *reading) refs(m Msg, n int) []uint64 {
	var out []uint64
	for _, sub := range r.subs(m, n) {
		if id, ok := r.uint(sub, 1); ok {
			out = append(out, id)
		}
	}
	return out
}
