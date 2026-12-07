// Package sevenzip reads 7z archives: what an archive holds from its
// header (each entry's name, whether it is a folder, its size, its
// permissions where the archive keeps them and when it was modified),
// and each file's contents, decompressed with LZMA, LZMA2, PPMd or copy,
// through the BCJ, BCJ2 and Delta filters, as 7-Zip writes them.
// An archive encrypted with a password is ErrEncrypted.
package sevenzip

import (
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"time"
	"unicode/utf16"
)

// HeaderBytes is the largest header List reads, compressed or not.
const HeaderBytes = 64 << 20

// The errors this package returns unwrap to one of these: a file that
// is no 7z archive, whose header does not parse or whose contents fail
// their checksum, a header or contents encrypted with a password given
// none, or not decrypting with the one given, and a method lys does
// not decode.
var (
	ErrMalformed   = errors.New("sevenzip: malformed")
	ErrEncrypted   = errors.New("sevenzip: encrypted")
	ErrPassword    = errors.New("sevenzip: wrong password")
	ErrUnsupported = errors.New("sevenzip: unsupported")
)

// Entry is one file or folder an archive holds. Mode is its permission
// bits and whether it is a symbolic link, as an archive written on
// Unix keeps them, zero when the archive does not say; a link's
// contents are its target.
type Entry struct {
	Name     string
	Dir      bool
	Size     int64
	Mode     fs.FileMode
	Modified time.Time
}

const (
	signature       = "7z\xbc\xaf\x27\x1c"
	startHeaderSize = 32
	maxEncodings    = 4
	attrDirectory   = 0x10
	attrUnix        = 0x8000
	unixTypeMask    = 0o170000
	unixSymlink     = 0o120000
	filetimeEpoch   = 11644473600
)

const (
	idEnd = iota
	idHeader
	idArchiveProperties
	idAdditionalStreamsInfo
	idMainStreamsInfo
	idFilesInfo
	idPackInfo
	idUnpackInfo
	idSubStreamsInfo
	idSize
	idCRC
	idFolder
	idCodersUnpackSize
	idNumUnpackStream
	idEmptyStream
	idEmptyFile
	idAnti
	idName
	idCTime
	idATime
	idMTime
	idWinAttributes
	idComment
	idEncodedHeader
)

// List is every entry of the 7z archive r holds, size bytes long, in
// the order its header lists them.
func List(r io.ReaderAt, size int64) ([]Entry, error) {
	a, err := Open(r, size, "")
	if err != nil {
		return nil, err
	}
	return a.Entries(), nil
}

// Archive is a 7z archive opened: its entries, and where each file's
// contents are.
type Archive struct {
	r        io.ReaderAt
	size     int64
	password string
	main     streams
	// entries are the archive's entries; stream is the substream of
	// each, -1 for one without contents.
	entries []Entry
	stream  []int
}

// Open reads the header of the 7z archive r holds, size bytes long,
// password decrypting what is encrypted, "" for none.
func Open(r io.ReaderAt, size int64, password string) (*Archive, error) {
	var start [startHeaderSize]byte
	if _, err := r.ReadAt(start[:], 0); err != nil {
		return nil, fmt.Errorf("%w: reading the signature header: %w", ErrMalformed, err)
	}
	if string(start[:len(signature)]) != signature {
		return nil, fmt.Errorf("%w: no 7z signature", ErrMalformed)
	}
	if crc32.ChecksumIEEE(start[12:]) != binary.LittleEndian.Uint32(start[8:]) {
		return nil, fmt.Errorf("%w: the start header's checksum does not match", ErrMalformed)
	}
	a := &Archive{r: r, size: size, password: password}
	off, n := binary.LittleEndian.Uint64(start[12:]), binary.LittleEndian.Uint64(start[20:])
	if n == 0 {
		return a, nil
	}
	buf, err := readSection(r, size, off, n)
	if err != nil {
		return nil, err
	}
	if crc32.ChecksumIEEE(buf) != binary.LittleEndian.Uint32(start[28:]) {
		return nil, fmt.Errorf("%w: the header's checksum does not match", ErrMalformed)
	}
	decrypted := false
	for range maxEncodings {
		p := &parser{b: buf}
		switch id := p.number(); id {
		case idHeader:
			a.main, a.entries, a.stream = p.header()
			if p.err != nil {
				return nil, passwordError(p.err, decrypted)
			}
			return a, nil
		case idEncodedHeader:
			var enc bool
			buf, enc, err = decodeHeader(r, size, p, password)
			decrypted = decrypted || enc
			if err != nil {
				return nil, passwordError(err, decrypted)
			}
		default:
			return nil, passwordError(fmt.Errorf("%w: a header starting with property %d", ErrMalformed, id), decrypted)
		}
	}
	return nil, fmt.Errorf("%w: a header encoded more than %d times", ErrMalformed, maxEncodings)
}

// Entries are the archive's entries, in the order its header lists
// them.
func (a *Archive) Entries() []Entry { return a.entries }

// readSection reads the n bytes at off past the start header of the
// archive r holds, size bytes long, at most HeaderBytes.
func readSection(r io.ReaderAt, size int64, off, n uint64) ([]byte, error) {
	if n > HeaderBytes {
		return nil, fmt.Errorf("%w: a header of %d bytes, past the %d read", ErrUnsupported, n, HeaderBytes)
	}
	if size < startHeaderSize || off > uint64(size-startHeaderSize) || n > uint64(size-startHeaderSize)-off {
		return nil, fmt.Errorf("%w: %d bytes at %d past the archive's %d", ErrMalformed, n, off, size)
	}
	buf := make([]byte, n)
	if _, err := r.ReadAt(buf, startHeaderSize+int64(off)); err != nil { //nolint:gosec // off is bounded by size above
		return nil, fmt.Errorf("%w: reading %d header bytes at %d: %w", ErrMalformed, n, off, err)
	}
	return buf, nil
}

// decodeHeader decompresses the header the streams p is at describe.
// decodeHeader decompresses the header the streams p is at describe,
// decrypting it with password; true when it was encrypted.
func decodeHeader(r io.ReaderAt, size int64, p *parser, password string) ([]byte, bool, error) {
	s := p.streamsInfo()
	if p.err != nil {
		return nil, false, p.err
	}
	if len(s.folders) != 1 {
		return nil, false, fmt.Errorf("%w: an encoded header of %d folders", ErrUnsupported, len(s.folders))
	}
	f := s.folders[0]
	encrypted := f.encrypted()
	n := f.unpackSize()
	if n > HeaderBytes {
		return nil, encrypted, fmt.Errorf("%w: a header of %d bytes, past the %d read", ErrUnsupported, n, HeaderBytes)
	}
	src, err := folderReader(r, size, s, 0, password)
	if err != nil {
		return nil, encrypted, err
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(src, buf); err != nil {
		return nil, encrypted, fmt.Errorf("%w: decompressing the header: %w", ErrMalformed, err)
	}
	if f.hasCRC && crc32.ChecksumIEEE(buf) != f.crc {
		return nil, encrypted, fmt.Errorf("%w: the decompressed header's checksum does not match", ErrMalformed)
	}
	return buf, encrypted, nil
}

// passwordError is err, as ErrPassword when what failed to read was
// decrypted: a wrong password reads as garbage.
func passwordError(err error, decrypted bool) error {
	if decrypted && errors.Is(err, ErrMalformed) {
		return fmt.Errorf("%w: %w", ErrPassword, err)
	}
	return err
}

// streams is what a streams info block says: where the packed streams
// start and how long each is, the folders unpacking them, and the size
// and checksum of every stream they unpack to, in order.
type streams struct {
	packPos   uint64
	packSizes []uint64
	folders   []folder
	sizes     []uint64
	digests   []digest
}

// digest is a stream's checksum, where it has one.
type digest struct {
	defined bool
	crc     uint32
}

// folder is a graph of coders: which input of a coder each bind pair
// feeds from which output of another, which inputs read packed streams
// (packed, in the order of the packed streams), the sizes of what each
// output unpacks to, which of them is the folder's own (main), its
// checksum where it has one, and how many streams it holds.
type folder struct {
	coders   []coder
	binds    []bind
	packed   []int
	outSizes []uint64
	main     int
	crc      uint32
	hasCRC   bool
	streams  int
}

// bind feeds a coder's input in from the output out.
type bind struct{ in, out int }

func (f folder) unpackSize() uint64 { return f.outSizes[f.main] }

// encrypted reports whether a coder of f decrypts with AES.
func (f folder) encrypted() bool {
	for _, c := range f.coders {
		if string(c.method) == methodAES {
			return true
		}
	}
	return false
}

// coder is one method a folder decodes with, its properties and how
// many streams it takes and gives.
type coder struct {
	method  []byte
	props   []byte
	in, out int
}

// parser reads a header, holding the first error it meets; every read
// after one gives zero values.
type parser struct {
	b   []byte
	err error
}

func (p *parser) fail(format string, args ...any) {
	if p.err == nil {
		p.err = fmt.Errorf("%w: "+format, append([]any{ErrMalformed}, args...)...)
	}
}

func (p *parser) byte() byte {
	if p.err != nil {
		return 0
	}
	if len(p.b) == 0 {
		p.fail("the header ends early")
		return 0
	}
	c := p.b[0]
	p.b = p.b[1:]
	return c
}

func (p *parser) bytes(n uint64) []byte {
	if p.err != nil {
		return nil
	}
	if n > uint64(len(p.b)) {
		p.fail("%d bytes past the header's end", n)
		return nil
	}
	out := p.b[:n]
	p.b = p.b[n:]
	return out
}

// number reads a 7z number: the leading one bits of its first byte
// count the little-endian bytes that follow, its remaining bits the
// value's high bits.
func (p *parser) number() uint64 {
	first := p.byte()
	var v uint64
	mask := byte(0x80)
	for i := range 8 {
		if first&mask == 0 {
			return v | uint64(first&(mask-1))<<(8*i)
		}
		v |= uint64(p.byte()) << (8 * i)
		mask >>= 1
	}
	return v
}

// count reads a number of items that each take at least a byte of
// what remains of the header, so no corrupt count allocates past it.
func (p *parser) count() int {
	n := p.number()
	if n > uint64(len(p.b)) {
		p.fail("a count of %d in %d header bytes", n, len(p.b))
		return 0
	}
	return int(n) //nolint:gosec // bounded by len(p.b)
}

func (p *parser) uint32() uint32 {
	b := p.bytes(4)
	if b == nil {
		return 0
	}
	return binary.LittleEndian.Uint32(b)
}

func (p *parser) uint64() uint64 {
	b := p.bytes(8)
	if b == nil {
		return 0
	}
	return binary.LittleEndian.Uint64(b)
}

func (p *parser) expect(id uint64) {
	if got := p.number(); got != id && p.err == nil {
		p.fail("property %d where %d belongs", got, id)
	}
}

// bits reads n flags, the first in a byte's high bit.
func (p *parser) bits(n int) []bool {
	b := p.bytes(uint64((n + 7) / 8)) //nolint:gosec // n is non-negative
	if b == nil {
		return make([]bool, n)
	}
	out := make([]bool, n)
	for i := range out {
		out[i] = b[i/8]&(0x80>>(i%8)) != 0
	}
	return out
}

// defined reads which of n items are defined: all of them, or each as
// its flag says.
func (p *parser) defined(n int) []bool {
	if p.byte() == 0 {
		return p.bits(n)
	}
	out := make([]bool, n)
	for i := range out {
		out[i] = true
	}
	return out
}

// digests reads the checksums of n items, which of them are defined
// first.
func (p *parser) digests(n int) ([]bool, []uint32) {
	def := p.defined(n)
	sums := make([]uint32, n)
	for i, d := range def {
		if d {
			sums[i] = p.uint32()
		}
	}
	return def, sums
}

// sub is a parser of the next n bytes, which p moves past.
func (p *parser) sub(n uint64) *parser {
	b := p.bytes(n)
	return &parser{b: b, err: p.err}
}

// header reads a header past its id: the streams of its files, the
// files themselves and the substream of each, -1 for none.
func (p *parser) header() (streams, []Entry, []int) {
	id := p.number()
	if id == idArchiveProperties {
		for p.err == nil && p.byte() != 0 {
			p.bytes(p.number())
		}
		id = p.number()
	}
	if id == idAdditionalStreamsInfo {
		p.streamsInfo()
		id = p.number()
	}
	var main streams
	if id == idMainStreamsInfo {
		main = p.streamsInfo()
		id = p.number()
	}
	var entries []Entry
	var stream []int
	if id == idFilesInfo {
		entries, stream = p.filesInfo(main.sizes)
		id = p.number()
	}
	if id != idEnd {
		p.fail("property %d where the header ends", id)
	}
	return main, entries, stream
}

func (p *parser) streamsInfo() streams {
	var s streams
	unpacked := false
	for id := p.number(); id != idEnd && p.err == nil; id = p.number() {
		switch id {
		case idPackInfo:
			s.packPos = p.number()
			s.packSizes = make([]uint64, p.count())
			for id := p.number(); id != idEnd && p.err == nil; id = p.number() {
				switch id {
				case idSize:
					for i := range s.packSizes {
						s.packSizes[i] = p.number()
					}
				case idCRC:
					p.digests(len(s.packSizes))
				default:
					p.fail("property %d in the pack info", id)
				}
			}
		case idUnpackInfo:
			s.folders = p.unpackInfo()
		case idSubStreamsInfo:
			s.sizes, s.digests = p.subStreamsInfo(s.folders)
			unpacked = true
		default:
			p.fail("property %d in a streams info", id)
		}
	}
	if !unpacked && p.err == nil {
		for i := range s.folders {
			f := &s.folders[i]
			f.streams = 1
			s.sizes = append(s.sizes, f.unpackSize())
			s.digests = append(s.digests, digest{defined: f.hasCRC, crc: f.crc})
		}
	}
	return s
}

func (p *parser) unpackInfo() []folder {
	p.expect(idFolder)
	folders := make([]folder, p.count())
	if p.byte() != 0 {
		p.fail("folders kept outside the header")
	}
	for i := range folders {
		folders[i] = p.folder()
	}
	p.expect(idCodersUnpackSize)
	for i := range folders {
		for j := range folders[i].outSizes {
			folders[i].outSizes[j] = p.number()
		}
	}
	for id := p.number(); id != idEnd && p.err == nil; id = p.number() {
		if id != idCRC {
			p.fail("property %d in the unpack info", id)
			break
		}
		def, sums := p.digests(len(folders))
		for i := range folders {
			folders[i].hasCRC, folders[i].crc = def[i], sums[i]
		}
	}
	return folders
}

func (p *parser) folder() folder {
	var f folder
	f.coders = make([]coder, p.count())
	var in, out int
	for i := range f.coders {
		flags := p.byte()
		if flags&0x80 != 0 {
			p.fail("a coder with alternative methods")
			return f
		}
		c := coder{method: p.bytes(uint64(flags & 0x0f)), in: 1, out: 1}
		if flags&0x10 != 0 {
			c.in, c.out = p.count(), p.count()
		}
		if flags&0x20 != 0 {
			c.props = p.bytes(p.number())
		}
		in, out = in+c.in, out+c.out
		f.coders[i] = c
	}
	if p.err != nil {
		return f
	}
	if out == 0 || in < out-1 {
		p.fail("a folder of %d inputs and %d outputs", in, out)
		return f
	}
	bound := make([]bool, out)
	inBound := make([]bool, in)
	for range out - 1 {
		i, o := p.number(), p.number()
		if o >= uint64(out) || i >= uint64(in) {
			p.fail("a bind pair of input %d of %d to output %d of %d", i, in, o, out)
			return f
		}
		bound[o], inBound[i] = true, true
		f.binds = append(f.binds, bind{in: int(i), out: int(o)}) //nolint:gosec // bounded by the counts above
	}
	switch packed := in - (out - 1); packed {
	case 1:
		for i, b := range inBound {
			if !b {
				f.packed = append(f.packed, i)
			}
		}
	default:
		for range packed {
			i := p.number()
			if i >= uint64(in) {
				p.fail("packed stream to input %d of %d", i, in)
				return f
			}
			f.packed = append(f.packed, int(i)) //nolint:gosec // bounded by in
		}
	}
	f.outSizes = make([]uint64, out)
	f.main = -1
	for i, b := range bound {
		if !b {
			f.main = i
			break
		}
	}
	if f.main < 0 {
		p.fail("a folder whose every output is bound")
	}
	return f
}

// subStreamsInfo reads how many streams each folder holds, their
// sizes, the last of a folder's what its others leave of its size, and
// their checksums, a folder's own standing for its one stream's.
func (p *parser) subStreamsInfo(folders []folder) ([]uint64, []digest) {
	for i := range folders {
		folders[i].streams = 1
	}
	id := p.number()
	if id == idNumUnpackStream {
		total := 0
		for i := range folders {
			folders[i].streams = p.count()
			total += folders[i].streams
			if total > len(p.b)+len(folders) {
				p.fail("%d streams in %d header bytes", total, len(p.b))
				return nil, nil
			}
		}
		id = p.number()
	}
	sized := id == idSize
	var sizes []uint64
	for _, f := range folders {
		if f.streams == 0 || p.err != nil {
			continue
		}
		var sum uint64
		for range f.streams - 1 {
			if !sized {
				p.fail("a folder of %d streams without their sizes", f.streams)
				return nil, nil
			}
			n := p.number()
			sizes = append(sizes, n)
			sum += n
		}
		if sum > f.unpackSize() {
			p.fail("streams of %d bytes in a folder of %d", sum, f.unpackSize())
			return nil, nil
		}
		sizes = append(sizes, f.unpackSize()-sum)
	}
	if sized {
		id = p.number()
	}
	var listed []digest
	if id == idCRC {
		unknown := 0
		for _, f := range folders {
			if f.streams != 1 || !f.hasCRC {
				unknown += f.streams
			}
		}
		def, sums := p.digests(unknown)
		listed = make([]digest, unknown)
		for i := range listed {
			listed[i] = digest{defined: def[i], crc: sums[i]}
		}
		id = p.number()
	}
	if id != idEnd {
		p.fail("property %d in the substreams info", id)
	}
	digests := make([]digest, 0, len(sizes))
	for _, f := range folders {
		if f.streams == 1 && f.hasCRC {
			digests = append(digests, digest{defined: true, crc: f.crc})
			continue
		}
		for range f.streams {
			var d digest
			if len(listed) > 0 {
				d, listed = listed[0], listed[1:]
			}
			digests = append(digests, d)
		}
	}
	return sizes, digests
}

// filesInfo reads the files, those with contents taking their sizes
// from sizes in order, and the stream of each, -1 for none.
func (p *parser) filesInfo(sizes []uint64) ([]Entry, []int) {
	entries := make([]Entry, p.count())
	var empty, emptyFile, dir []bool
	for id := p.number(); id != idEnd && p.err == nil; id = p.number() {
		q := p.sub(p.number())
		switch id {
		case idEmptyStream:
			empty = q.bits(len(entries))
			emptyFile = make([]bool, countTrue(empty))
		case idEmptyFile:
			emptyFile = q.bits(countTrue(empty))
		case idName:
			q.names(entries)
		case idMTime:
			def := q.defined(len(entries))
			q.external()
			for i, d := range def {
				if d {
					entries[i].Modified = filetime(q.uint64())
				}
			}
		case idWinAttributes:
			def := q.defined(len(entries))
			q.external()
			dir = make([]bool, len(entries))
			for i, d := range def {
				if d {
					attr := q.uint32()
					dir[i] = attr&attrDirectory != 0
					entries[i].Mode = unixMode(attr)
				}
			}
		}
		if q.err != nil {
			p.err = q.err
		}
	}
	if p.err != nil {
		return nil, nil
	}
	streamOf := make([]int, len(entries))
	stream, emptyIndex := 0, 0
	for i := range entries {
		e := &entries[i]
		streamOf[i] = -1
		if dir != nil {
			e.Dir = dir[i]
		}
		if empty != nil && empty[i] {
			e.Dir = e.Dir || !emptyFile[emptyIndex]
			emptyIndex++
			continue
		}
		if stream == len(sizes) {
			p.fail("%d files with contents in %d streams", stream+1, len(sizes))
			return nil, nil
		}
		e.Size = int64(min(sizes[stream], 1<<63-1))
		streamOf[i] = stream
		stream++
	}
	return entries, streamOf
}

// unixMode is the permission bits and link flag of the Unix mode an
// archiver on Unix keeps in an entry's attributes' high half, zero
// when it keeps none.
func unixMode(attr uint32) fs.FileMode {
	if attr&attrUnix == 0 {
		return 0
	}
	mode := fs.FileMode(attr>>16) & fs.ModePerm
	if attr>>16&unixTypeMask == unixSymlink {
		mode |= fs.ModeSymlink
	}
	return mode
}

// external reads the flag saying a property's values are kept outside
// the header, which no archiver writes.
func (p *parser) external() {
	if p.byte() != 0 {
		p.fail("file properties kept outside the header")
	}
}

// names reads the entries' names: UTF-16LE, each ending in a zero.
func (p *parser) names(entries []Entry) {
	p.external()
	for i := range entries {
		var units []uint16
		for {
			b := p.bytes(2)
			if b == nil {
				return
			}
			u := binary.LittleEndian.Uint16(b)
			if u == 0 {
				break
			}
			units = append(units, u)
		}
		entries[i].Name = string(utf16.Decode(units))
	}
}

// filetime is a Windows FILETIME, 100 nanoseconds since 1601, in UTC.
func filetime(ft uint64) time.Time {
	return time.Unix(int64(ft/1e7)-filetimeEpoch, int64(ft%1e7)*100).UTC() //nolint:gosec // ft/1e7 fits an int64
}

func countTrue(flags []bool) int {
	n := 0
	for _, f := range flags {
		if f {
			n++
		}
	}
	return n
}
