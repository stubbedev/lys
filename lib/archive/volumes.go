package archive

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// An archive split into volumes: "name.001", "name.002"… are its
// bytes cut in pieces, as 7-Zip and split(1) cut any file; a split zip
// is "name.z01", "name.z02"… and "name.zip" last, each disk's offsets
// counted from its own start. Opening any volume opens them all.
const maxVolumes = 999

// numberedStem is the name base is a numbered volume of, "name" for
// "name.001"; false for a base that numbers none.
func numberedStem(base string) (string, bool) {
	stem, n, ok := splitExtension(base)
	return stem, ok && len(n) == 3 && allDigits(n)
}

// zipStem is the name base is a part of a zip of: "name" for "name.z01",
// a split part, or for "name.zip", which may end a split one; false for
// a base that is neither.
func zipStem(base string) (stem string, split, ok bool) {
	stem, ext, ok := splitExtension(base)
	switch {
	case !ok:
		return "", false, false
	case ext == "zip":
		return stem, false, true
	case len(ext) == 3 && ext[0] == 'z' && allDigits(ext[1:]):
		return stem, true, true
	}
	return "", false, false
}

// splitExtension splits base at its last dot into a stem that is not
// empty and the extension; false without either.
func splitExtension(base string) (stem, ext string, ok bool) {
	i := strings.LastIndexByte(base, '.')
	if i <= 0 {
		return "", "", false
	}
	return base[:i], base[i+1:], true
}

// allDigits reports a string of ASCII digits alone, true for "".
func allDigits(s string) bool {
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// volumeSet is what an archive is read from: one file, or its volumes
// put together, and the name it goes by.
type volumeSet struct {
	r     io.ReaderAt
	size  int64
	files []*os.File
	name  string
}

func (s *volumeSet) close() error {
	var errs []error
	for _, f := range s.files {
		errs = append(errs, f.Close())
	}
	return errors.Join(errs...)
}

// openSource opens path, and the other volumes of a split archive it
// is one of.
func openSource(path string) (_ *volumeSet, err error) {
	base := filepath.Base(path)
	if stem, ok := numberedStem(base); ok {
		return openNumbered(filepath.Join(filepath.Dir(path), stem))
	}
	zip, split, isZip := zipStem(base)
	if isZip && split {
		return openSplitZip(filepath.Join(filepath.Dir(path), zip))
	}
	f, err := openVolume(path)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil {
		return nil, errors.Join(fmt.Errorf("archive: reading %s: %w", path, err), f.Close())
	}
	if isZip {
		if e, err := readEOCD(f, info.Size()); err == nil && e.disks > 0 {
			if err := f.Close(); err != nil {
				return nil, fmt.Errorf("archive: closing %s: %w", path, err)
			}
			return openSplitZip(filepath.Join(filepath.Dir(path), zip))
		}
	}
	return &volumeSet{r: f, size: info.Size(), files: []*os.File{f}, name: base}, nil
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// openVolume opens one volume, a regular file.
func openVolume(path string) (*os.File, error) {
	f, err := os.Open(path) //nolint:gosec // the archive the user opened, or a volume beside it
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%w: %s", ErrMissingVolume, filepath.Base(path))
	}
	if err != nil {
		return nil, fmt.Errorf("archive: opening %s: %w", path, err)
	}
	info, err := f.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = fmt.Errorf("%w: %s is no regular file", ErrUnsupported, path)
	}
	if err != nil {
		return nil, errors.Join(err, f.Close())
	}
	return f, nil
}

// openNumbered opens stem.001 and the volumes after it, as far as the
// first not there; one missing before a later one is ErrMissingVolume.
func openNumbered(stem string) (_ *volumeSet, err error) {
	s := &volumeSet{name: filepath.Base(stem)}
	defer func() {
		if err != nil {
			err = errors.Join(err, s.close())
		}
	}()
	var parts []io.ReaderAt
	var sizes []int64
	for i := 1; i <= maxVolumes; i++ {
		path := fmt.Sprintf("%s.%03d", stem, i)
		if i > 1 && !exists(path) {
			if later := fmt.Sprintf("%s.%03d", stem, i+1); exists(later) {
				return nil, fmt.Errorf("%w: %s", ErrMissingVolume, filepath.Base(path))
			}
			break
		}
		f, err := openVolume(path)
		if err != nil {
			return nil, err
		}
		s.files = append(s.files, f)
		info, err := f.Stat()
		if err != nil {
			return nil, fmt.Errorf("archive: reading %s: %w", path, err)
		}
		parts, sizes = append(parts, f), append(sizes, info.Size())
	}
	s.r, s.size = joinParts(parts, sizes)
	return s, nil
}

// joined reads parts as one, each sizes[i] bytes long.
type joined struct {
	parts []io.ReaderAt
	ends  []int64
}

func joinParts(parts []io.ReaderAt, sizes []int64) (*joined, int64) {
	j := &joined{parts: parts, ends: make([]int64, len(sizes))}
	var end int64
	for i, n := range sizes {
		end += n
		j.ends[i] = end
	}
	return j, end
}

func (j *joined) ReadAt(p []byte, off int64) (int, error) {
	n := 0
	i := sort.Search(len(j.ends), func(i int) bool { return j.ends[i] > off })
	for n < len(p) {
		if i == len(j.parts) {
			return n, io.EOF
		}
		start := int64(0)
		if i > 0 {
			start = j.ends[i-1]
		}
		want := min(int64(len(p)-n), j.ends[i]-off)
		got, err := j.parts[i].ReadAt(p[n:n+int(want)], off-start)
		n += got
		off += int64(got)
		if err != nil && !errors.Is(err, io.EOF) {
			return n, err
		}
		if int64(got) < want {
			return n, io.ErrUnexpectedEOF
		}
		i++
	}
	return n, nil
}

// The zip records a split zip's central directory is rewritten in.
const (
	zipEOCDSig        = 0x06054b50
	zipEOCDLen        = 22
	zip64LocatorSig   = 0x07064b50
	zip64LocatorLen   = 20
	zip64EOCDSig      = 0x06064b50
	zip64EOCDLen      = 56
	zipCentralSig     = 0x02014b50
	zipCentralLen     = 46
	zip64ExtraID      = 0x0001
	zipMaxCentral     = 256 << 20
	zipMaxComment     = 0xffff
	zipSplitDiskLimit = 99
)

// openSplitZip opens stem.z01… and stem.zip, and reads them as the one
// zip they make: their data put together, its central directory
// rewritten with offsets from the first disk's start.
func openSplitZip(stem string) (_ *volumeSet, err error) {
	s := &volumeSet{name: filepath.Base(stem) + ".zip"}
	defer func() {
		if err != nil {
			err = errors.Join(err, s.close())
		}
	}()
	last, err := openVolume(stem + ".zip")
	if err != nil {
		return nil, err
	}
	s.files = append(s.files, last)
	info, err := last.Stat()
	if err != nil {
		return nil, fmt.Errorf("archive: reading %s.zip: %w", stem, err)
	}
	eocd, err := readEOCD(last, info.Size())
	if err != nil {
		return nil, err
	}
	if eocd.disks > zipSplitDiskLimit {
		return nil, fmt.Errorf("%w: a zip of %d disks", ErrUnsupported, eocd.disks+1)
	}
	disks := make([]io.ReaderAt, 0, eocd.disks+1)
	starts := make([]int64, 0, eocd.disks+1)
	var total int64
	for d := range eocd.disks {
		f, err := openVolume(fmt.Sprintf("%s.z%02d", stem, d+1))
		if err != nil {
			return nil, err
		}
		s.files = append(s.files, f)
		fi, err := f.Stat()
		if err != nil {
			return nil, fmt.Errorf("archive: reading %s: %w", f.Name(), err)
		}
		disks, starts = append(disks, f), append(starts, total)
		total += fi.Size()
	}
	disks, starts = append(disks, last), append(starts, total)
	if eocd.cdDisk >= uint32(len(disks)) || eocd.cdSize > zipMaxCentral { //nolint:gosec // at most 100 disks
		return nil, fmt.Errorf("%w: a central directory on disk %d of %d", ErrCorrupt, eocd.cdDisk, len(disks))
	}
	cd := make([]byte, eocd.cdSize)
	if _, err := disks[eocd.cdDisk].ReadAt(cd, int64(eocd.cdOffset)); err != nil { //nolint:gosec // within the disk
		return nil, corrupt(fmt.Errorf("a split zip's central directory: %w", unexpectedEOF(err)))
	}
	dataEnd := starts[eocd.cdDisk] + int64(eocd.cdOffset) //nolint:gosec // within the disks
	if err := rebaseCentral(cd, starts, eocd.entries); err != nil {
		return nil, err
	}
	tail := append(cd, endRecords(eocd.entries, uint64(len(cd)), uint64(dataEnd))...) //nolint:gosec // dataEnd is non-negative
	sizes := make([]int64, len(disks))
	for i := range disks {
		end := total + info.Size()
		if i+1 < len(starts) {
			end = starts[i+1]
		}
		sizes[i] = max(0, min(end, dataEnd)-starts[i])
	}
	parts := append(disks, bytes.NewReader(tail))
	s.r, s.size = joinParts(parts, append(sizes, int64(len(tail))))
	return s, nil
}

// eocd is what a zip's end records say: the number of its last disk,
// the disk its central directory starts on and where on it, its size
// and its entries.
type eocd struct {
	disks, cdDisk    uint32
	cdOffset, cdSize uint64
	entries          uint64
}

// readEOCD reads the end of central directory record of the last disk
// r is, size bytes long, and its zip64 records when it has them.
func readEOCD(r io.ReaderAt, size int64) (eocd, error) {
	n := min(size, zipEOCDLen+zipMaxComment+zip64LocatorLen)
	buf := make([]byte, n)
	if _, err := r.ReadAt(buf, size-n); err != nil {
		return eocd{}, corrupt(fmt.Errorf("a zip's end: %w", err))
	}
	at := -1
	for i := len(buf) - zipEOCDLen; i >= 0; i-- {
		if binary.LittleEndian.Uint32(buf[i:]) == zipEOCDSig {
			at = i
			break
		}
	}
	if at < 0 {
		return eocd{}, fmt.Errorf("%w: no zip end record", ErrCorrupt)
	}
	b := buf[at:]
	e := eocd{
		disks: uint32(binary.LittleEndian.Uint16(b[4:])), cdDisk: uint32(binary.LittleEndian.Uint16(b[6:])),
		entries: uint64(binary.LittleEndian.Uint16(b[10:])), cdSize: uint64(binary.LittleEndian.Uint32(b[12:])),
		cdOffset: uint64(binary.LittleEndian.Uint32(b[16:])),
	}
	if at < zip64LocatorLen || binary.LittleEndian.Uint32(buf[at-zip64LocatorLen:]) != zip64LocatorSig {
		return e, nil
	}
	loc := buf[at-zip64LocatorLen:]
	if binary.LittleEndian.Uint32(loc[4:]) != e.disks {
		return eocd{}, fmt.Errorf("%w: a zip64 end record on another disk", ErrUnsupported)
	}
	rec := make([]byte, zip64EOCDLen)
	if _, err := r.ReadAt(rec, int64(binary.LittleEndian.Uint64(loc[8:]))); err != nil || binary.LittleEndian.Uint32(rec) != zip64EOCDSig { //nolint:gosec // an offset in the disk
		return eocd{}, fmt.Errorf("%w: a zip64 end record", ErrCorrupt)
	}
	e.disks, e.cdDisk = binary.LittleEndian.Uint32(rec[16:]), binary.LittleEndian.Uint32(rec[20:])
	e.entries, e.cdSize, e.cdOffset = binary.LittleEndian.Uint64(rec[32:]), binary.LittleEndian.Uint64(rec[40:]), binary.LittleEndian.Uint64(rec[48:])
	return e, nil
}

// rebaseCentral rewrites the central directory cd's entries to lie on
// disk 0: each local header's offset plus the start of its disk.
func rebaseCentral(cd []byte, starts []int64, entries uint64) error {
	for range entries {
		if len(cd) < zipCentralLen || binary.LittleEndian.Uint32(cd) != zipCentralSig {
			return fmt.Errorf("%w: a split zip's central directory", ErrCorrupt)
		}
		nameLen, extraLen, commentLen := int(binary.LittleEndian.Uint16(cd[28:])), int(binary.LittleEndian.Uint16(cd[30:])), int(binary.LittleEndian.Uint16(cd[32:]))
		if len(cd) < zipCentralLen+nameLen+extraLen+commentLen {
			return fmt.Errorf("%w: a split zip's central directory", ErrCorrupt)
		}
		extra := cd[zipCentralLen+nameLen : zipCentralLen+nameLen+extraLen]
		disk, off := uint32(binary.LittleEndian.Uint16(cd[34:])), uint64(binary.LittleEndian.Uint32(cd[42:]))
		z64 := zip64Fields(cd, extra)
		if z64.disk != nil {
			disk = binary.LittleEndian.Uint32(z64.disk)
		}
		if z64.offset != nil {
			off = binary.LittleEndian.Uint64(z64.offset)
		}
		if disk >= uint32(len(starts)) { //nolint:gosec // at most 100 disks
			return fmt.Errorf("%w: an entry on disk %d of %d", ErrCorrupt, disk, len(starts))
		}
		abs := uint64(starts[disk]) + off //nolint:gosec // starts are non-negative
		binary.LittleEndian.PutUint16(cd[34:], 0)
		if z64.disk != nil {
			binary.LittleEndian.PutUint32(z64.disk, 0)
		}
		switch {
		case z64.offset != nil:
			binary.LittleEndian.PutUint64(z64.offset, abs)
		case abs < 0xffffffff:
			binary.LittleEndian.PutUint32(cd[42:], uint32(abs))
		default:
			return fmt.Errorf("%w: a split zip entry past 4 GiB without zip64", ErrUnsupported)
		}
		cd = cd[zipCentralLen+nameLen+extraLen+commentLen:]
	}
	return nil
}

// zip64Slots are where a central entry's zip64 extra field keeps the
// fields its own hold 0xffff… for, nil for one it does not.
type zip64Slots struct{ offset, disk []byte }

func zip64Fields(cd, extra []byte) zip64Slots {
	for len(extra) >= 4 {
		id, size := binary.LittleEndian.Uint16(extra), int(binary.LittleEndian.Uint16(extra[2:]))
		if size > len(extra)-4 {
			break
		}
		field := extra[4 : 4+size]
		extra = extra[4+size:]
		if id != zip64ExtraID {
			continue
		}
		var z zip64Slots
		take := func(n int) []byte {
			if len(field) < n {
				return nil
			}
			b := field[:n]
			field = field[n:]
			return b
		}
		if binary.LittleEndian.Uint32(cd[24:]) == 0xffffffff {
			take(8)
		}
		if binary.LittleEndian.Uint32(cd[20:]) == 0xffffffff {
			take(8)
		}
		if binary.LittleEndian.Uint32(cd[42:]) == 0xffffffff {
			z.offset = take(8)
		}
		if binary.LittleEndian.Uint16(cd[34:]) == 0xffff {
			z.disk = take(4)
		}
		return z
	}
	return zip64Slots{}
}

// endRecords are the end records of a one-disk zip of entries whose
// central directory, size bytes long, starts at offset: zip64 ones
// first when a field does not fit the plain record.
func endRecords(entries, size, offset uint64) []byte {
	var out []byte
	big := entries >= 0xffff || size >= 0xffffffff || offset >= 0xffffffff
	if big {
		rec := binary.LittleEndian.AppendUint32(nil, zip64EOCDSig)
		rec = binary.LittleEndian.AppendUint64(rec, zip64EOCDLen-12)
		rec = binary.LittleEndian.AppendUint16(rec, 45)
		rec = binary.LittleEndian.AppendUint16(rec, 45)
		rec = binary.LittleEndian.AppendUint32(rec, 0)
		rec = binary.LittleEndian.AppendUint32(rec, 0)
		rec = binary.LittleEndian.AppendUint64(rec, entries)
		rec = binary.LittleEndian.AppendUint64(rec, entries)
		rec = binary.LittleEndian.AppendUint64(rec, size)
		rec = binary.LittleEndian.AppendUint64(rec, offset)
		loc := binary.LittleEndian.AppendUint32(nil, zip64LocatorSig)
		loc = binary.LittleEndian.AppendUint32(loc, 0)
		loc = binary.LittleEndian.AppendUint64(loc, offset+size)
		loc = binary.LittleEndian.AppendUint32(loc, 1)
		out = append(append(out, rec...), loc...)
	}
	clip16 := func(v uint64) uint16 { return uint16(min(v, 0xffff)) }
	clip32 := func(v uint64) uint32 { return uint32(min(v, 0xffffffff)) }
	end := binary.LittleEndian.AppendUint32(nil, zipEOCDSig)
	end = binary.LittleEndian.AppendUint16(end, 0)
	end = binary.LittleEndian.AppendUint16(end, 0)
	end = binary.LittleEndian.AppendUint16(end, clip16(entries))
	end = binary.LittleEndian.AppendUint16(end, clip16(entries))
	end = binary.LittleEndian.AppendUint32(end, clip32(size))
	end = binary.LittleEndian.AppendUint32(end, clip32(offset))
	end = binary.LittleEndian.AppendUint16(end, 0)
	return append(out, end...)
}
