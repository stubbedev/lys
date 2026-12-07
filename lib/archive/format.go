package archive

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Format is how an archive keeps its entries.
type Format uint8

// The formats: a compressed stream of one file, and the archives.
const (
	// Stream is a compressed stream of one file, no archive.
	Stream Format = iota + 1
	Zip
	Tar
	SevenZip
	Rar
	Cpio
	Ar
	Rpm
	ISO
)

// Codec is the compression around a format whose entries are read in
// order: a tar, a cpio archive or a single file.
type Codec uint8

// The codecs: none, and the compressors around a format.
const (
	// NoCodec is a format read as it is stored.
	NoCodec Codec = iota
	Gzip
	Bzip2
	Xz
	Lzma
	Zstd
	Lzip
	Lz4
	Brotli
	Compress
)

// Kind is what an archive is: its format and the codec around it.
type Kind struct {
	Format Format
	Codec  Codec
}

var formatNames = [...]string{Stream: "stream", Zip: "zip", Tar: "tar", SevenZip: "7z", Rar: "rar", Cpio: "cpio", Ar: "ar", Rpm: "rpm", ISO: "iso"}

var codecNames = [...]string{Gzip: "gz", Bzip2: "bz2", Xz: "xz", Lzma: "lzma", Zstd: "zst", Lzip: "lz", Lz4: "lz4", Brotli: "br", Compress: "Z"}

// String names k as its usual extension does: zip, tar.gz, xz.
func (k Kind) String() string {
	switch {
	case k.Codec == NoCodec:
		return formatNames[k.Format]
	case k.Format == Stream:
		return codecNames[k.Codec]
	}
	return formatNames[k.Format] + "." + codecNames[k.Codec]
}

// extensions are the extensions a file compressed with each codec
// ends in, the short forms of a compressed tar after the long ones.
var extensions = [...][]string{
	Gzip:     {".gz", ".tgz", ".taz"},
	Bzip2:    {".bz2", ".tbz2", ".tbz", ".bz"},
	Xz:       {".xz", ".txz"},
	Lzma:     {".lzma", ".tlz"},
	Zstd:     {".zst", ".tzst", ".zstd"},
	Lzip:     {".lz"},
	Lz4:      {".lz4"},
	Brotli:   {".br"},
	Compress: {".Z", ".taZ"},
}

// headBytes is how much of a file detection reads: past the ISO 9660
// volume descriptor's signature, the furthest any format puts its own.
const headBytes = isoMagicAt + len(isoMagic)

const (
	isoMagic   = "CD001"
	isoMagicAt = 0x8001
)

// magic is a signature at the start of a file.
type magic struct {
	prefix string
	format Format
	codec  Codec
}

var magics = []magic{
	{"PK\x03\x04", Zip, NoCodec},
	{"PK\x05\x06", Zip, NoCodec},
	{"PK\x07\x08PK\x03\x04", Zip, NoCodec},
	{"7z\xbc\xaf\x27\x1c", SevenZip, NoCodec},
	{"Rar!\x1a\x07", Rar, NoCodec},
	{"\xed\xab\xee\xdb", Rpm, NoCodec},
	{"!<arch>\n", Ar, NoCodec},
	{"070701", Cpio, NoCodec},
	{"070702", Cpio, NoCodec},
	{"070707", Cpio, NoCodec},
	{"\xc7\x71", Cpio, NoCodec},
	{"\x71\xc7", Cpio, NoCodec},
	{"\x1f\x8b", Stream, Gzip},
	{"BZh", Stream, Bzip2},
	{"\xfd7zXZ\x00", Stream, Xz},
	{"\x28\xb5\x2f\xfd", Stream, Zstd},
	{"LZIP", Stream, Lzip},
	{"\x04\x22\x4d\x18", Stream, Lz4},
	{"\x1f\x9d", Stream, Compress},
}

// unsupported are signatures of formats lys knows by name and does not
// read, for the error to name them.
var unsupported = []struct{ prefix, name string }{
	{"MSCF", "cab"},
	{"\x60\xea", "arj"},
	{"hsqs", "squashfs"},
	{"sqsh", "squashfs"},
	{"MSWIM\x00\x00\x00", "wim"},
	{"**ACE**", "ace"},
	{"SIT!", "sit"},
	{"StuffIt", "sit"},
	{"xar!", "xar"},
	{"koly", "dmg"},
}

// detect tells what the archive head starts, size bytes long, and named
// name, holds: by its signature, a compressed stream by what its first
// bytes decompress to, and an LZMA or brotli stream, which have none,
// by name and by decoding.
func detect(head []byte, name string, unpack func(Codec) (io.ReadCloser, error)) (Kind, error) {
	k, ok := signature(head, name)
	if !ok {
		for _, u := range unsupported {
			if bytes.HasPrefix(head, []byte(u.prefix)) {
				return Kind{}, fmt.Errorf("%w: a %s archive", ErrUnsupported, u.name)
			}
		}
		if len(head) > 7 && head[2] == '-' && head[3] == 'l' && head[6] == '-' {
			return Kind{}, fmt.Errorf("%w: an lha archive", ErrUnsupported)
		}
		return Kind{}, fmt.Errorf("%w: %s is no archive lys knows", ErrUnsupported, name)
	}
	if k.Format != Stream {
		return k, nil
	}
	r, err := unpack(k.Codec)
	if err != nil {
		return Kind{}, err
	}
	defer func() { _ = r.Close() }()
	var inner [tarBlock]byte
	n, err := io.ReadFull(r, inner[:])
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return Kind{}, fmt.Errorf("%w: decompressing the %s stream: %w", ErrCorrupt, k, err)
	}
	switch {
	case isTar(inner[:n]):
		k.Format = Tar
	case isCpio(inner[:n]):
		k.Format = Cpio
	}
	return k, nil
}

// signature is the kind head's signature gives, the codec alone for a
// compressed stream; false for none.
func signature(head []byte, name string) (Kind, bool) {
	for _, m := range magics {
		if bytes.HasPrefix(head, []byte(m.prefix)) {
			return Kind{Format: m.format, Codec: m.codec}, true
		}
	}
	switch {
	case isTar(head):
		return Kind{Format: Tar}, true
	case len(head) >= headBytes && string(head[isoMagicAt:isoMagicAt+len(isoMagic)]) == isoMagic:
		return Kind{Format: ISO}, true
	case isLzma(head) && hasExtension(name, Lzma):
		return Kind{Format: Stream, Codec: Lzma}, true
	case hasExtension(name, Brotli):
		return Kind{Format: Stream, Codec: Brotli}, true
	}
	return Kind{}, false
}

// isLzma reports whether head starts as an .lzma file's header does:
// properties within range and a dictionary of a size an encoder picks,
// 2^n or 2^n + 2^(n-1).
func isLzma(head []byte) bool {
	if len(head) < 13 || head[0] >= 9*5*5 {
		return false
	}
	dict := uint32(head[1]) | uint32(head[2])<<8 | uint32(head[3])<<16 | uint32(head[4])<<24
	for n := 12; n < 32; n++ {
		if dict == 1<<n || dict == 1<<n|1<<(n-1) {
			return true
		}
	}
	return false
}

// hasExtension reports whether name ends in one of c's extensions.
func hasExtension(name string, c Codec) bool {
	for _, ext := range extensions[c] {
		if strings.HasSuffix(name, ext) {
			return true
		}
	}
	return false
}

// streamName is what the file a compressed stream named name holds is
// called: its name without the codec's extension, or with ".out" added
// when it has none.
func streamName(name string, c Codec) string {
	for _, ext := range extensions[c] {
		if stem, ok := strings.CutSuffix(name, ext); ok && stem != "" {
			return stem
		}
	}
	return name + ".out"
}

// tarBlock is the size of a tar header.
const tarBlock = 512

// isTar reports whether block starts a tar: a header whose checksum,
// the sum of its bytes with the checksum's own read as spaces, matches.
func isTar(block []byte) bool {
	if len(block) < tarBlock || block[0] == 0 {
		return false
	}
	field := bytes.TrimRight(bytes.TrimLeft(block[148:156], " "), " \x00")
	if len(field) == 0 {
		return false
	}
	var want int64
	for _, c := range field {
		if c < '0' || c > '7' {
			return false
		}
		want = want<<3 | int64(c-'0')
	}
	var sum int64
	for i, c := range block[:tarBlock] {
		if i >= 148 && i < 156 {
			c = ' '
		}
		sum += int64(c)
	}
	return sum == want
}

// isCpio reports whether head starts a cpio archive of a format lys
// reads.
func isCpio(head []byte) bool {
	k, ok := signature(head, "")
	return ok && k.Format == Cpio
}

// formatExtensions are the extensions of the archives that are not a
// compressed stream.
var formatExtensions = []string{".tar", ".zip", ".jar", ".apk", ".xpi", ".whl", ".epub", ".cbz", ".7z", ".rar", ".cbr", ".cpio", ".ar", ".deb", ".rpm", ".iso"}

// Stem is name without the extensions of the archive it names, what a
// folder it is extracted into is called: "a" of "a.tar.gz", "a.tgz" or
// "a.zip"; name itself when it has none.
func Stem(name string) string {
	stem := name
	for c := range extensions {
		if s, ok := cutExtension(stem, extensions[c]); ok {
			stem = s
			break
		}
	}
	if s, ok := cutExtension(stem, formatExtensions); ok {
		stem = s
	}
	return stem
}

// cutExtension is name without the first of exts it ends in, compared
// without case, when some of it is left.
func cutExtension(name string, exts []string) (string, bool) {
	for _, ext := range exts {
		if len(name) > len(ext) && strings.EqualFold(name[len(name)-len(ext):], ext) {
			return name[:len(name)-len(ext)], true
		}
	}
	return name, false
}
