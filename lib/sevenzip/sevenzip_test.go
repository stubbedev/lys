package sevenzip

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"hash/crc32"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/iotest"
	"time"

	"github.com/ulikunitz/xz/lzma"
)

// stamp is when every fixture entry was modified.
var stamp = time.Date(2026, time.March, 14, 9, 26, 0, 0, time.UTC)

// fixtureEntries are what testdata/listing.7z and plain.7z hold, as
// 7-Zip wrote them.
var fixtureEntries = []Entry{
	{Name: "empty", Dir: true, Mode: 0o755, Modified: stamp},
	{Name: "src", Dir: true, Mode: 0o755, Modified: stamp},
	{Name: "empty.txt", Mode: 0o644, Modified: stamp},
	{Name: "readme.txt", Size: 12, Mode: 0o644, Modified: stamp},
	{Name: "src/main.go", Size: 13, Mode: 0o644, Modified: stamp},
}

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func list(data []byte) ([]Entry, error) {
	return List(bytes.NewReader(data), int64(len(data)))
}

// number encodes v as a 7z number.
func number(v uint64) []byte {
	for n := range 8 {
		if v < 1<<(7*(n+1)) {
			out := make([]byte, 1+n)
			out[0] = byte(0xff<<(8-n)) | byte(v>>(8*n))
			for i := range n {
				out[1+i] = byte(v >> (8 * i))
			}
			return out
		}
	}
	return binary.LittleEndian.AppendUint64([]byte{0xff}, v)
}

// withHeader is the archive of the packed streams and the header hdr,
// written as is.
func withHeader(packed, hdr []byte) []byte {
	start := make([]byte, startHeaderSize)
	copy(start, signature)
	start[7] = 4
	binary.LittleEndian.PutUint64(start[12:], uint64(len(packed)))
	binary.LittleEndian.PutUint64(start[20:], uint64(len(hdr)))
	binary.LittleEndian.PutUint32(start[28:], crc32.ChecksumIEEE(hdr))
	binary.LittleEndian.PutUint32(start[8:], crc32.ChecksumIEEE(start[12:]))
	return slices.Concat(start, packed, hdr)
}

// headerOf splits an archive into its packed streams and its header.
func headerOf(t *testing.T, archive []byte) (packed, hdr []byte) {
	t.Helper()
	off, n := binary.LittleEndian.Uint64(archive[12:]), binary.LittleEndian.Uint64(archive[20:])
	return archive[startHeaderSize : startHeaderSize+off], archive[startHeaderSize+off : startHeaderSize+off+n]
}

// lzma2Encoded is archive with its plain header compressed as LZMA2.
func lzma2Encoded(t *testing.T, archive []byte) []byte {
	t.Helper()
	data, hdr := headerOf(t, archive)
	var z bytes.Buffer
	w, err := lzma.Writer2Config{DictCap: lzma.MinDictCap}.NewWriter2(&z)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(hdr); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	enc := slices.Concat([]byte{idEncodedHeader, idPackInfo}, number(uint64(len(data))), number(1), []byte{idSize}, number(uint64(z.Len())), []byte{idEnd},
		[]byte{idUnpackInfo, idFolder}, number(1), []byte{0, 1, 0x21, 0x21, 1, lzma.EncodeDictCap(lzma.MinDictCap), idCodersUnpackSize}, number(uint64(len(hdr))),
		[]byte{idCRC, 1}, binary.LittleEndian.AppendUint32(nil, crc32.ChecksumIEEE(hdr)), []byte{idEnd, idEnd})
	return withHeader(slices.Concat(data, z.Bytes()), enc)
}

// An archive lists its entries in order, folders, an empty file and
// files with their sizes, each modified when it was: with its header
// LZMA-compressed as 7-Zip writes it, plain, and LZMA2-compressed.
func TestAnArchiveListsItsEntries(t *testing.T) {
	plain := fixture(t, "plain.7z")
	for name, data := range map[string][]byte{"listing.7z": fixture(t, "listing.7z"), "plain.7z": plain, "lzma2": lzma2Encoded(t, plain)} {
		got, err := list(data)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if !slices.Equal(got, fixtureEntries) {
			t.Errorf("%s lists %+v, want %+v", name, got, fixtureEntries)
		}
	}
}

// An archive without a header (7-Zip's of nothing) lists nothing.
func TestAnEmptyArchiveListsNothing(t *testing.T) {
	got, err := list(withHeader(nil, nil))
	if err != nil || len(got) != 0 {
		t.Errorf("an empty archive lists %v, %v", got, err)
	}
}

// A number takes as many bytes as its first byte's leading ones say.
func TestNumbersReadTheirLength(t *testing.T) {
	for _, v := range []uint64{0, 1, 0x7f, 0x80, 0x3fff, 0x4000, 1 << 40, 1<<64 - 1} {
		p := &parser{b: number(v)}
		if got := p.number(); got != v || p.err != nil || len(p.b) != 0 {
			t.Errorf("number %#x reads as %#x, %v, %d left", v, got, p.err, len(p.b))
		}
	}
}

// A file that is no archive, a damaged one, one cut short and one whose
// counts run past its header are malformed; one whose header is
// encrypted says so; one whose header a method lys does not decode
// compresses is unsupported.
func TestABrokenArchiveSaysWhy(t *testing.T) {
	plain := fixture(t, "plain.7z")
	data, hdr := headerOf(t, plain)
	flipped := slices.Clone(plain)
	flipped[len(flipped)-3] ^= 0xff
	huge := withHeader(data, slices.Concat([]byte{idHeader, idMainStreamsInfo, idPackInfo, 0}, number(1<<40)))
	unknown := withHeader(data, slices.Concat([]byte{idEncodedHeader, idPackInfo, 0, 1, idSize, 1, idEnd, idUnpackInfo, idFolder, 1, 0, 1, 0x01, 0x04, idCodersUnpackSize, 1, idEnd, idEnd}))
	for name, c := range map[string]struct {
		data []byte
		want error
	}{
		"not an archive":   {[]byte("PK\x03\x04 a zip, really, and long enough for a start header"), ErrMalformed},
		"flipped":          {flipped, ErrMalformed},
		"cut short":        {plain[:len(plain)-10], ErrMalformed},
		"a count past it":  {huge, ErrMalformed},
		"truncated header": {withHeader(data, hdr[:len(hdr)/2]), ErrMalformed},
		"encrypted":        {fixture(t, "encrypted.7z"), ErrEncrypted},
		"unknown method":   {unknown, ErrUnsupported},
	} {
		got, err := list(c.data)
		if !errors.Is(err, c.want) || got != nil {
			t.Errorf("%s lists %v, %v; want %v", name, got, err, c.want)
		}
	}
}

// contentsOf is every entry of the archive data holds, by name: a
// file's contents, "dir" for a folder.
func contentsOf(t *testing.T, data []byte) (map[string]string, error) {
	t.Helper()
	return contentsWith(t, data, "")
}

// contentsWith is contentsOf, decrypting with password.
func contentsWith(t *testing.T, data []byte, password string) (map[string]string, error) {
	t.Helper()
	a, err := Open(bytes.NewReader(data), int64(len(data)), password)
	if err != nil {
		return nil, err
	}
	got := map[string]string{}
	err = a.Walk(func(e Entry, body io.Reader) error {
		if e.Dir {
			got[e.Name] = "dir"
			return nil
		}
		if body == nil {
			got[e.Name] = ""
			return nil
		}
		b, err := io.ReadAll(body)
		got[e.Name] = string(b)
		return err
	})
	return got, err
}

func sum(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// The fixtures' files, as 7-Zip read them: code.bin is x86-like code
// for the BCJ filters, table.bin words for Delta, words.txt text.
const (
	codeSum  = "7af90a4d9c72ad1f3273ebd4e54c4983beccd8d29b7377809c16c44affe3dce9"
	tableSum = "d6df4ea366fa4ff305d8c91d84aee4e8f3b4e0e1bfeb4fb0bb03db7997301412"
	wordsSum = "672b35ba3b1cfe1cd94bce34d0a59b2cc9b33b74dc83ac872c278b082173e683"
	hello    = "hello from 7-Zip\n"
	// proseSum is the SHA-256 of 142 KB of words, which overflow a
	// PPMd model of 1 MiB, so it restarts.
	proseSum = "6ffb17a41af983b39039c7c9aa45e4dd12a8784ee0ed5fbab2bcba2e59ff5a9a"
)

// Each method and filter 7-Zip writes decompresses to the files it
// was given.
func TestFilesDecompressWithEveryMethod(t *testing.T) {
	for name, want := range map[string]map[string]string{
		"lzma2.7z":        {"emptydir": "dir", "sub": "dir", "empty.txt": "", "words.txt": wordsSum, "sub/hello.txt": hello},
		"lzma.7z":         {"sub/hello.txt": hello, "words.txt": wordsSum},
		"bcj.7z":          {"code.bin": codeSum},
		"bcj2.7z":         {"code.bin": codeSum},
		"delta.7z":        {"table.bin": tableSum},
		"copy.7z":         {"sub/hello.txt": hello},
		"ppmd.7z":         {"words.txt": wordsSum},
		"ppmd-restart.7z": {"prose.txt": proseSum},
	} {
		got, err := contentsOf(t, fixture(t, name))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		for k, v := range got {
			if len(v) > 64 {
				got[k] = sum(v)
			}
		}
		if !maps.Equal(got, want) {
			t.Errorf("%s holds %v, want %v", name, got, want)
		}
	}
}

// The listing fixture's files read whole, their checksums matching.
func TestTheListingFixturesFilesRead(t *testing.T) {
	got, err := contentsOf(t, fixture(t, "listing.7z"))
	if err != nil || len(got["readme.txt"]) != 12 || len(got["src/main.go"]) != 13 {
		t.Errorf("%v, %v", got, err)
	}
}

// Contents encrypted with a password fail with ErrEncrypted, though
// their names list.
func TestEncryptedContentsSayEncrypted(t *testing.T) {
	data := fixture(t, "encrypted-contents.7z")
	entries, err := list(data)
	if err != nil || len(entries) != 1 || entries[0].Name != "sub/hello.txt" {
		t.Fatalf("lists %v, %v", entries, err)
	}
	if _, err := contentsOf(t, data); !errors.Is(err, ErrEncrypted) {
		t.Errorf("reads with %v, want ErrEncrypted", err)
	}
}

// Damaged contents fail their checksum or do not decompress, and
// either is ErrMalformed; a file left unread is never decompressed.
func TestDamagedContentsAreMalformed(t *testing.T) {
	data := fixture(t, "copy.7z")
	flipped := slices.Clone(data)
	i := bytes.Index(flipped, []byte(hello))
	flipped[i] ^= 0xff
	if _, err := contentsOf(t, flipped); !errors.Is(err, ErrMalformed) {
		t.Errorf("a flipped byte reads with %v, want ErrMalformed", err)
	}
	lz := fixture(t, "lzma2.7z")
	for at := startHeaderSize + 8; at < startHeaderSize+40; at += 8 {
		damaged := slices.Clone(lz)
		damaged[at] ^= 0x55
		if _, err := contentsOf(t, damaged); !errors.Is(err, ErrMalformed) {
			t.Errorf("a damaged LZMA2 stream at %d reads with %v, want ErrMalformed", at, err)
		}
	}
	a, err := Open(bytes.NewReader(flipped), int64(len(flipped)), "")
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Walk(func(Entry, io.Reader) error { return nil }); err != nil {
		t.Errorf("walking past the damaged file unread: %v", err)
	}
}

// The BCJ filter converts the same whatever sizes its input arrives
// in: an instruction cut by a read waits for the rest.
func TestBCJConvertsAcrossReads(t *testing.T) {
	data := fixture(t, "bcj.7z")
	a, err := Open(bytes.NewReader(data), int64(len(data)), "")
	if err != nil {
		t.Fatal(err)
	}
	f := a.main.folders[0]
	g := graph{r: bytes.NewReader(data), size: int64(len(data)), f: f, offsets: []uint64{a.main.packPos}, sizes: a.main.packSizes}
	in := 0
	for _, c := range f.coders {
		if string(c.method) == methodBCJ {
			break
		}
		in += c.in
	}
	filtered, err := g.input(in, 0)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(filtered)
	if err != nil {
		t.Fatal(err)
	}
	for _, size := range []int{5, 6, 7, 64} {
		b := newBCJ(iotest.OneByteReader(bytes.NewReader(raw))).(*branch)
		b.buf = make([]byte, size)
		out, err := io.ReadAll(b)
		if err != nil || sum(string(out)) != codeSum {
			t.Errorf("a buffer of %d: %v, %d bytes", size, err, len(out))
		}
	}
}

// A damaged PPMd stream fails as malformed, never as a short file.
func TestADamagedPPMdStreamIsMalformed(t *testing.T) {
	data := fixture(t, "ppmd.7z")
	for at := startHeaderSize + 20; at < startHeaderSize+200; at += 40 {
		damaged := slices.Clone(data)
		damaged[at] ^= 0x5a
		if _, err := contentsOf(t, damaged); !errors.Is(err, ErrMalformed) {
			t.Errorf("a byte flipped at %d: %v, want ErrMalformed", at, err)
		}
	}
}

// Encrypted contents and headers open with their password alone: none
// is ErrEncrypted, another ErrPassword.
func TestEncryptionOpensWithItsPasswordAlone(t *testing.T) {
	for name, want := range map[string]map[string]string{
		"encrypted-contents.7z": {"sub/hello.txt": hello},
		"enchead-secret.7z":     {"sub/hello.txt": hello, "words.txt": wordsSum},
		"aes-solid.7z":          {"sub/hello.txt": hello, "words.txt": wordsSum, "code.bin": codeSum},
	} {
		data := fixture(t, name)
		got, err := contentsWith(t, data, "secret")
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		for k, v := range got {
			if len(v) > 64 {
				got[k] = sum(v)
			}
		}
		if !maps.Equal(got, want) {
			t.Errorf("%s holds %v, want %v", name, got, want)
		}
		for password, wantErr := range map[string]error{"": ErrEncrypted, "wrong": ErrPassword, "Secret": ErrPassword} {
			if _, err := contentsWith(t, data, password); !errors.Is(err, wantErr) {
				t.Errorf("%s with %q: %v, want %v", name, password, err, wantErr)
			}
		}
	}
}

// Each branch filter 7-Zip writes decodes the file it was given:
// words of instructions whose targets the filter made absolute.
func TestEveryBranchFilterDecodes(t *testing.T) {
	for name, want := range map[string]string{
		"arm.7z":   "2f30133fe0fbf3b808858a69a1d1c342a4778ac61c8462617d38a386c9c0463e",
		"armt.7z":  "b545e7b8b60979d03941dbdd4a0c761222b69759b93db46d9157216ea954c343",
		"arm64.7z": "1ae2271c07ad55c187885608e4d2d6e1c496d90629b4a0c997448420088ce21e",
		"ppc.7z":   "120247348a20baab9e6f7dcd3baed9c09456f084936dca86e5363a86cfdacd63",
		"sparc.7z": "fdad143c4ac3ab7bf80d459fea17938e3930b27c9da299811ccee5cdf2a6fd1b",
		"riscv.7z": "dc079ed3b9bc88edc6d79dbc6edbbb31f22e8ad1f0087acf39fc6650d326bf70",
		"ia64.7z":  "44d1530340307edcde2126338cd1343b6ec27d1cd9833e87cfa5992af7b665ed",
	} {
		got, err := contentsOf(t, fixture(t, name))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if len(got) != 1 {
			t.Errorf("%s holds %d entries", name, len(got))
		}
		for file, body := range got {
			if sum(body) != want {
				t.Errorf("%s: %s of %d bytes does not match", name, file, len(body))
			}
		}
	}
}
