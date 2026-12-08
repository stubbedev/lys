package imagedecode

import (
	"errors"
	"fmt"
	"io"
	"slices"
)

// maxRecorded bounds the bytes a stream keeps of a picture's head: its
// colour profile and EXIF block lie within it.
const maxRecorded = maxProfileBytes + 1<<20

// errPastRecorded is a read of a stream's head past what it keeps.
var errPastRecorded = errors.New("imagedecode: a read past the head of a picture read once")

// stream reads a picture once, from its start, as a pipe can be read:
// the bytes its head is scanned for (ReadAt, while it records) and the
// bytes decoders read before seeking back to its start stay, for the
// decode to read again from memory, and the rest is read as it comes.
// It records until it seeks back to its start or stopRecording; after,
// a read past what it kept goes to at, where the source reads at
// offsets (a regular file), and fails otherwise.
type stream struct {
	r         io.Reader
	at        io.ReaderAt
	head      []byte
	pos       int64
	recording bool
}

// newStream reads r once; at (nil none) reads the same bytes at
// offsets where the source can.
func newStream(r io.Reader, at io.ReaderAt) *stream {
	return &stream{r: r, at: at, recording: true}
}

// stopRecording keeps no more of what is read.
func (s *stream) stopRecording() { s.recording = false }

// rewind goes back to the start, still recording, for this package's
// own second look at what it scanned; false once past what it kept.
func (s *stream) rewind() bool {
	if s.pos > int64(len(s.head)) {
		return false
	}
	s.pos = 0
	return true
}

// fillStep is the least a fill reads at once.
const fillStep = 4 << 10

// fill reads r forward, straight into the head, until it holds end
// bytes or r ends.
func (s *stream) fill(end int64) error {
	for int64(len(s.head)) < end {
		want := max(int(end)-len(s.head), fillStep)
		s.head = slices.Grow(s.head, want)
		n, err := s.r.Read(s.head[len(s.head):cap(s.head)])
		s.head = s.head[:len(s.head)+n]
		if err != nil {
			return err
		}
	}
	return nil
}

// ReadAt reads the head, while recording reading the source forward as
// far as maxRecorded; past that, or once not recording, the source at
// its offsets where it reads at offsets.
func (s *stream) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 {
		return 0, fmt.Errorf("imagedecode: a read at %d", off)
	}
	end := off + int64(len(p))
	ended := false
	if end > int64(len(s.head)) && s.recording && s.pos <= int64(len(s.head)) {
		err := s.fill(min(end, maxRecorded))
		switch {
		case errors.Is(err, io.EOF):
			ended = true
		case err != nil:
			return 0, err
		}
	}
	if end <= int64(len(s.head)) {
		return copy(p, s.head[off:end]), nil
	}
	if !ended && s.at != nil {
		return s.at.ReadAt(p, off)
	}
	n := 0
	if off < int64(len(s.head)) {
		n = copy(p, s.head[off:])
	}
	if ended {
		return n, io.EOF
	}
	return n, fmt.Errorf("%w: %d bytes at %d of %d kept", errPastRecorded, len(p), off, len(s.head))
}

// Read reads the kept head from where the stream is, then the source,
// keeping what it reads while recording.
func (s *stream) Read(p []byte) (int, error) {
	if s.pos < int64(len(s.head)) {
		n := copy(p, s.head[s.pos:])
		s.pos += int64(n)
		return n, nil
	}
	n, err := s.r.Read(p)
	if s.recording {
		if len(s.head)+n > maxRecorded {
			s.recording = false
		} else {
			s.head = append(s.head, p[:n]...)
		}
	}
	s.pos += int64(n)
	return n, err
}

// Seek goes back to an offset within what the stream kept, its start
// stopping its recording: the decode that follows reads the kept head
// from memory and the rest from the source.
func (s *stream) Seek(offset int64, whence int) (int64, error) {
	if whence != io.SeekStart || offset < 0 || offset > int64(len(s.head)) || s.pos > int64(len(s.head)) {
		return s.pos, fmt.Errorf("%w: a seek to %d (whence %d) of %d kept, at %d", errPastRecorded, offset, whence, len(s.head), s.pos)
	}
	s.pos = offset
	if offset == 0 {
		s.recording = false
	}
	return offset, nil
}
