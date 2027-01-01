package archive

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
	"github.com/ulikunitz/xz"
	"github.com/ulikunitz/xz/lzma"

	"github.com/stubbedev/lys/lib/mediatype"
)

// stamp is when every entry the tests write was modified.
func stamp() time.Time { return time.Date(2026, time.March, 14, 9, 26, 0, 0, time.UTC) }

// longSum is the SHA-256 of long.txt, the 37000 bytes of words the
// fixtures made by 7-Zip compress.
const longSum = "1b62a99095f689d4b7035cb70683aa9aabef6570184310a19102266f20ae9615"

// put writes data to name in a folder of its own and returns its path.
func put(t *testing.T, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// tarEntry is an entry a test tar holds.
type tarEntry struct {
	h    tar.Header
	body string
}

func file(name, body string) tarEntry {
	return tarEntry{h: tar.Header{Name: name, Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(body)), ModTime: stamp()}, body: body}
}

func folder(name string) tarEntry {
	return tarEntry{h: tar.Header{Name: name, Typeflag: tar.TypeDir, Mode: 0o755, ModTime: stamp()}}
}

func symlink(name, target string) tarEntry {
	return tarEntry{h: tar.Header{Name: name, Typeflag: tar.TypeSymlink, Linkname: target, Mode: 0o777, ModTime: stamp()}}
}

func hardlink(name, target string) tarEntry {
	return tarEntry{h: tar.Header{Name: name, Typeflag: tar.TypeLink, Linkname: target, Mode: 0o644, ModTime: stamp()}}
}

func tarOf(t *testing.T, entries ...tarEntry) []byte {
	t.Helper()
	var b bytes.Buffer
	tw := tar.NewWriter(&b)
	for _, e := range entries {
		h := e.h
		if err := tw.WriteHeader(&h); err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(tw, e.body); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// compressed is data compressed with c.
func compressed(t *testing.T, c Codec, data []byte) []byte {
	t.Helper()
	var b bytes.Buffer
	if c == Lzma {
		w, err := lzma.NewWriter(&b)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}
	w, err := encoder(c, &b)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// zipEntry is an entry a test zip holds, stored with method as raw
// says when raw is set.
type zipEntry struct {
	h    zip.FileHeader
	body string
	raw  []byte
}

func zipOf(t *testing.T, entries ...zipEntry) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for _, e := range entries {
		h := e.h
		if h.Modified.IsZero() {
			h.Modified = stamp()
		}
		var w io.Writer
		var err error
		if e.raw != nil {
			h.CRC32 = crc32.ChecksumIEEE([]byte(e.body))
			h.UncompressedSize64 = uint64(len(e.body))
			h.CompressedSize64 = uint64(len(e.raw))
			w, err = zw.CreateRaw(&h)
			if err == nil {
				_, err = w.Write(e.raw)
			}
		} else {
			w, err = zw.CreateHeader(&h)
			if err == nil {
				_, err = io.WriteString(w, e.body)
			}
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// extract extracts the archive at path into a new folder, with free
// bytes free, within limits, and returns the folder.
func extract(t *testing.T, path string, free int64, limits Limits) (string, error) {
	t.Helper()
	a, err := Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = a.Close() }()
	dir := t.TempDir()
	return dir, Extract(context.Background(), a, dir, Options{Limits: limits, Free: free})
}

// extractAll extracts the archive at path with room to spare, failing
// the test on any error.
func extractAll(t *testing.T, path string) string {
	t.Helper()
	dir, err := extract(t, path, 1<<40, DefaultLimits)
	if err != nil {
		t.Fatalf("extracting %s: %v", filepath.Base(path), err)
	}
	return dir
}

// treeOf describes the tree at dir: each entry's kind and permission
// bits, a file's contents and a link's target.
func treeOf(t *testing.T, dir string) map[string]string {
	t.Helper()
	got := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == dir {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		info, err := d.Info()
		if err != nil {
			return err
		}
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			target, err := os.Readlink(p)
			if err != nil {
				return err
			}
			got[rel] = "link " + target
		case d.IsDir():
			got[rel] = "dir " + info.Mode().Perm().String()
		default:
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			got[rel] = info.Mode().String() + " " + string(data)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func sameTree(t *testing.T, got, want map[string]string) {
	t.Helper()
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: got %q, want %q", k, got[k], v)
		}
	}
	for k, v := range got {
		if _, ok := want[k]; !ok {
			t.Errorf("%s: %q extracted, not in the archive", k, v)
		}
	}
}

func TestOpenTellsTheKindByContentNotName(t *testing.T) {
	plainTar := tarOf(t, file("a.txt", "a"))
	cases := []struct {
		name string
		data []byte
		want Kind
	}{
		{"x.zip", zipOf(t, zipEntry{h: zip.FileHeader{Name: "a"}, body: "a"}), Kind{Format: Zip}},
		{"x.bin", plainTar, Kind{Format: Tar}},
		{"x.zip", compressed(t, Gzip, plainTar), Kind{Format: Tar, Codec: Gzip}},
		{"x.tgz", compressed(t, Gzip, plainTar), Kind{Format: Tar, Codec: Gzip}},
		{"x", compressed(t, Zstd, plainTar), Kind{Format: Tar, Codec: Zstd}},
		{"x", compressed(t, Xz, plainTar), Kind{Format: Tar, Codec: Xz}},
		{"x.tar.lzma", compressed(t, Lzma, plainTar), Kind{Format: Tar, Codec: Lzma}},
		{"notes.gz", compressed(t, Gzip, []byte("just text")), Kind{Format: Stream, Codec: Gzip}},
		{"notes.zst", compressed(t, Zstd, []byte("just text")), Kind{Format: Stream, Codec: Zstd}},
		{"gnu-sparse.tar.bz2", nil, Kind{Format: Tar, Codec: Bzip2}},
	}
	for _, c := range cases {
		path := filepath.Join("testdata", c.name)
		if c.data != nil {
			path = put(t, c.name, c.data)
		}
		a, err := Open(path)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if a.Kind() != c.want {
			t.Errorf("%s: %v, want %v", c.name, a.Kind(), c.want)
		}
		_ = a.Close()
	}
}

func TestOpenRefusesWhatItDoesNotRead(t *testing.T) {
	cases := []struct {
		name, data, says string
	}{
		{"x.cab", "MSCF\x00\x00\x00\x00 a cabinet", "cab"},
		{"x.zip", "just some text, no archive", "no archive"},
		{"x.lzma", "\x5d\x00\x00\x80\x00", "no archive"},
	}
	for _, c := range cases {
		_, err := Open(put(t, c.name, []byte(c.data)))
		if !errors.Is(err, ErrUnsupported) || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v, want ErrUnsupported saying %q", c.name, err, c.says)
		}
	}
}

// sample is the tree the extraction tests' archives hold.
func sample() []tarEntry {
	return []tarEntry{
		folder("top/"),
		file("top/a.txt", "alpha\n"),
		folder("top/sub/"),
		file("top/sub/b.txt", strings.Repeat("bravo ", 1000)),
		file("top/empty", ""),
		symlink("top/link", "sub/b.txt"),
		hardlink("top/hard", "top/a.txt"),
	}
}

func sampleTree() map[string]string {
	return map[string]string{
		"top":           "dir -rwxr-xr-x",
		"top/a.txt":     "-rw-r--r-- alpha\n",
		"top/sub":       "dir -rwxr-xr-x",
		"top/sub/b.txt": "-rw-r--r-- " + strings.Repeat("bravo ", 1000),
		"top/empty":     "-rw-r--r-- ",
		"top/link":      "link sub/b.txt",
		"top/hard":      "-rw-r--r-- alpha\n",
	}
}

func TestExtractWritesEveryTarCodecsTree(t *testing.T) {
	data := tarOf(t, sample()...)
	for _, c := range []Codec{NoCodec, Gzip, Zstd, Xz, Lzma} {
		t.Run(Kind{Format: Tar, Codec: c}.String(), func(t *testing.T) {
			body := data
			if c != NoCodec {
				body = compressed(t, c, data)
			}
			dir := extractAll(t, put(t, "sample."+Kind{Format: Tar, Codec: c}.String(), body))
			sameTree(t, treeOf(t, dir), sampleTree())
			info, err := os.Lstat(filepath.Join(dir, "top/sub/b.txt"))
			if err != nil {
				t.Fatal(err)
			}
			if !info.ModTime().Equal(stamp()) {
				t.Errorf("modified %v, want %v", info.ModTime(), stamp())
			}
			link, err := os.Lstat(filepath.Join(dir, "top/link"))
			if err != nil {
				t.Fatal(err)
			}
			if !link.ModTime().Equal(stamp()) {
				t.Errorf("the link modified %v, want %v", link.ModTime(), stamp())
			}
		})
	}
}

func TestExtractReadsGNUTarsLongNamesAndSparseFiles(t *testing.T) {
	dir := extractAll(t, filepath.Join("testdata", "gnu-sparse.tar.bz2"))
	long := "gnu/" + strings.Repeat("d", 120)
	sparse := append(make([]byte, 2<<20), "end"...)
	sameTree(t, treeOf(t, dir), map[string]string{
		"gnu":           "dir -rwxr-xr-x",
		"gnu/x":         "-rw-r--r-- tail\n",
		"gnu/sparse":    "-rw-r--r-- " + string(sparse),
		long:            "dir -rwxr-xr-x",
		long + "/f.txt": "-rw-r--r-- deep\n",
	})
}

func TestExtractWritesEveryZipMethod(t *testing.T) {
	body := strings.Repeat("zip entry contents ", 200)
	lzmaRaw := func() []byte {
		var b bytes.Buffer
		w, err := lzma.WriterConfig{SizeInHeader: true, Size: int64(len(body)), EOSMarker: false}.NewWriter(&b)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, body); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		classic := b.Bytes()
		return append([]byte{9, 20, 5, 0}, append(classic[:5:5], classic[13:]...)...)
	}()
	zstdRaw := func() []byte {
		var b bytes.Buffer
		w, err := zstd.NewWriter(&b)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.WriteString(w, body)
		_ = w.Close()
		return b.Bytes()
	}()
	xzRaw := func() []byte {
		var b bytes.Buffer
		w, err := xz.NewWriter(&b)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.WriteString(w, body)
		_ = w.Close()
		return b.Bytes()
	}()
	data := zipOf(t,
		zipEntry{h: zip.FileHeader{Name: "dir/", Method: zip.Store}},
		zipEntry{h: zip.FileHeader{Name: "dir/stored.txt", Method: zip.Store}, body: body},
		zipEntry{h: zip.FileHeader{Name: "dir/deflated.txt", Method: zip.Deflate}, body: body},
		zipEntry{h: zip.FileHeader{Name: "lzma.txt", Method: zipLzma}, body: body, raw: lzmaRaw},
		zipEntry{h: zip.FileHeader{Name: "zstd.txt", Method: zipZstd}, body: body, raw: zstdRaw},
		zipEntry{h: zip.FileHeader{Name: "xz.txt", Method: zipXz}, body: body, raw: xzRaw},
	)
	got := treeOf(t, extractAll(t, put(t, "methods.zip", data)))
	for _, name := range []string{"dir/stored.txt", "dir/deflated.txt", "lzma.txt", "zstd.txt", "xz.txt"} {
		if !strings.HasSuffix(got[name], " "+body) {
			t.Errorf("%s: %.40q", name, got[name])
		}
	}
	if !strings.HasPrefix(got["dir"], "dir ") {
		t.Errorf("dir: %q", got["dir"])
	}
}

func TestExtractReadsSevenZipsDeflate64AndBzip2Zips(t *testing.T) {
	for _, name := range []string{"deflate64.zip", "bzip2.zip"} {
		dir := extractAll(t, filepath.Join("testdata", name))
		data, err := os.ReadFile(filepath.Join(dir, "long.txt"))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if sum := sha256.Sum256(data); hex.EncodeToString(sum[:]) != longSum {
			t.Errorf("%s: long.txt of %d bytes does not match", name, len(data))
		}
	}
	got := treeOf(t, extractAll(t, filepath.Join("testdata", "deflate64.zip")))
	if !strings.HasSuffix(got["sub/hello.txt"], " hello, deflate64\n") {
		t.Errorf("sub/hello.txt: %q", got["sub/hello.txt"])
	}
}

func TestDeflate64RefusesACorruptStream(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "deflate64.zip"))
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := zr.File[0].OpenRaw()
	if err != nil {
		t.Fatal(err)
	}
	packed, err := io.ReadAll(raw)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadAll(newDeflate64Reader(bytes.NewReader(packed[:len(packed)/2]))); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("half a stream: %v, want io.ErrUnexpectedEOF", err)
	}
	if _, err := io.ReadAll(newDeflate64Reader(bytes.NewReader([]byte{0x07}))); !errors.Is(err, errDeflate64) {
		t.Errorf("block type 3: %v, want errDeflate64", err)
	}
}

func TestZipNamesInCodePage437AndTheUnicodePathField(t *testing.T) {
	raw := "gr\x81\xe1e.txt"
	unicode := binary.LittleEndian.AppendUint32([]byte{1}, crc32.ChecksumIEEE([]byte("x\x81.txt")))
	unicode = append(unicode, "überall.txt"...)
	extra := binary.LittleEndian.AppendUint16(binary.LittleEndian.AppendUint16(nil, zipUnicodePath), uint16(len(unicode)))
	extra = append(extra, unicode...)
	stale := bytes.Clone(extra)
	stale[5] ^= 0xff
	data := zipOf(t,
		zipEntry{h: zip.FileHeader{Name: raw, NonUTF8: true, Method: zip.Store}, body: "437"},
		zipEntry{h: zip.FileHeader{Name: "x\x81.txt", NonUTF8: true, Method: zip.Store, Extra: extra}, body: "unicode"},
		zipEntry{h: zip.FileHeader{Name: "y\x81.txt", NonUTF8: true, Method: zip.Store, Extra: stale}, body: "stale"},
		zipEntry{h: zip.FileHeader{Name: "plain-ütf8.txt", NonUTF8: true, Method: zip.Store}, body: "utf8"},
	)
	got := treeOf(t, extractAll(t, put(t, "names.zip", data)))
	want := map[string]string{"grüße.txt": "437", "überall.txt": "unicode", "yü.txt": "stale", "plain-ütf8.txt": "utf8"}
	for name, body := range want {
		if !strings.HasSuffix(got[name], " "+body) {
			t.Errorf("%s: %q in %v", name, got[name], got)
		}
	}
}

func TestExtractDecompressesAStreamBesideItsName(t *testing.T) {
	text := []byte(strings.Repeat("plain text, compressed alone\n", 50))
	for _, c := range []Codec{Gzip, Zstd, Xz} {
		name := "notes.txt" + extensions[c][0]
		dir := extractAll(t, put(t, name, compressed(t, c, text)))
		sameTree(t, treeOf(t, dir), map[string]string{"notes.txt": "-rw------- " + string(text)})
	}
	dir := extractAll(t, put(t, "noext", compressed(t, Gzip, text)))
	if _, err := os.Stat(filepath.Join(dir, "noext.out")); err != nil {
		t.Error(err)
	}
}

func TestExtractNeverAppliesSetuidOrSticky(t *testing.T) {
	e := file("tool", "#!/bin/sh\n")
	e.h.Mode = 0o4755 | 0o2000
	d := folder("shared/")
	d.h.Mode = 0o1777
	dir := extractAll(t, put(t, "modes.tar", tarOf(t, e, d)))
	sameTree(t, treeOf(t, dir), map[string]string{"tool": "-rwxr-xr-x #!/bin/sh\n", "shared": "dir -rwxrwxrwx"})
	info, err := os.Lstat(filepath.Join(dir, "shared"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&(fs.ModeSetuid|fs.ModeSetgid|fs.ModeSticky) != 0 {
		t.Errorf("shared: %v", info.Mode())
	}
}

func TestExtractRefusesWhatLeadsOutside(t *testing.T) {
	cases := []struct {
		name    string
		entries []tarEntry
		want    error
		entry   string
	}{
		{"climbing", []tarEntry{file("ok.txt", "ok"), file("../escape.txt", "x")}, ErrUnsafePath, "../escape.txt"},
		{"climbing inside", []tarEntry{file("a/../../escape.txt", "x")}, ErrUnsafePath, "a/../../escape.txt"},
		{"absolute", []tarEntry{file("/tmp/escape.txt", "x")}, ErrUnsafePath, "/tmp/escape.txt"},
		{"through a link", []tarEntry{folder("sub/"), symlink("l", "sub"), file("l/x.txt", "x")}, ErrUnsafePath, "l/x.txt"},
		{"absolute link", []tarEntry{symlink("etc", "/etc")}, ErrUnsafeLink, "etc"},
		{"climbing link", []tarEntry{symlink("up", "../outside")}, ErrUnsafeLink, "up"},
		{"link out through a link", []tarEntry{folder("d/"), symlink("d/t", ".."), symlink("d/u", "t/../..")}, ErrUnsafeLink, "d/u"},
		{"hard link out", []tarEntry{hardlink("h", "../../etc/passwd")}, ErrUnsafeLink, "h"},
		{"hard link to nothing", []tarEntry{hardlink("h", "missing")}, ErrUnsafeLink, "h"},
		{"hard link through a link", []tarEntry{folder("sub/"), file("sub/f", "f"), symlink("l", "sub"), hardlink("h", "l/f")}, ErrUnsafeLink, "h"},
		{"file where a link is", []tarEntry{symlink("l", "x"), file("l", "f")}, ErrDuplicate, "l"},
		{"folder where a file is", []tarEntry{file("f", "f"), folder("f/")}, ErrDuplicate, "f/"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			outer := t.TempDir()
			path := filepath.Join(outer, "evil.tar")
			if err := os.WriteFile(path, tarOf(t, c.entries...), 0o600); err != nil {
				t.Fatal(err)
			}
			a, err := Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = a.Close() }()
			dir := filepath.Join(outer, "in", "target")
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			err = Extract(context.Background(), a, dir, Options{Limits: DefaultLimits, Free: 1 << 30})
			var ee *EntryError
			if !errors.Is(err, c.want) || !errors.As(err, &ee) || ee.Name != c.entry {
				t.Fatalf("%v, want %v naming %s", err, c.want, c.entry)
			}
			for _, p := range []string{filepath.Join(outer, "escape.txt"), filepath.Join(outer, "in", "escape.txt"), "/tmp/escape.txt"} {
				if _, err := os.Lstat(p); err == nil {
					t.Errorf("%s was written", p)
				}
			}
		})
	}
}

func TestExtractStopsBeforeItFillsTheDisk(t *testing.T) {
	zeros := compressed(t, Gzip, tarOf(t, file("a", strings.Repeat("\x00", 3<<20)), file("b", strings.Repeat("\x00", 3<<20))))
	path := put(t, "bomb.tar.gz", zeros)
	t.Run("free space", func(t *testing.T) {
		dir, err := extract(t, path, 4<<20, DefaultLimits)
		if !errors.Is(err, ErrNoSpace) {
			t.Fatalf("%v, want ErrNoSpace", err)
		}
		if n := written(t, dir); n > 4<<20 {
			t.Errorf("%d bytes written past the %d free", n, 4<<20)
		}
	})
	t.Run("ratio", func(t *testing.T) {
		dir, err := extract(t, path, 1<<40, Limits{Entries: 10, Ratio: 100, Floor: 1 << 20})
		if !errors.Is(err, ErrBomb) {
			t.Fatalf("%v, want ErrBomb", err)
		}
		if n, limit := written(t, dir), max(int64(len(zeros))*100, 1<<20); n > limit {
			t.Errorf("%d bytes written past the %d allowed", n, limit)
		}
	})
	t.Run("entries", func(t *testing.T) {
		_, err := extract(t, put(t, "many.tar", tarOf(t, file("1", "1"), file("2", "2"), file("3", "3"))), 1<<40, Limits{Entries: 2, Ratio: 1000, Floor: 1 << 30})
		var ee *EntryError
		if !errors.Is(err, ErrBomb) || !errors.As(err, &ee) || ee.Name != "3" {
			t.Fatalf("%v, want ErrBomb naming 3", err)
		}
	})
	t.Run("within", func(t *testing.T) {
		if _, err := extract(t, path, 7<<20, Limits{Entries: 10, Ratio: 1 << 20, Floor: 1 << 20}); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("a zip's declared size", func(t *testing.T) {
		data := zipOf(t, zipEntry{h: zip.FileHeader{Name: "big", Method: zip.Deflate}, body: strings.Repeat("\x00", 2<<20)})
		dir, err := extract(t, put(t, "big.zip", data), 1<<20, DefaultLimits)
		if !errors.Is(err, ErrNoSpace) {
			t.Fatalf("%v, want ErrNoSpace", err)
		}
		if n := written(t, dir); n != 0 {
			t.Errorf("%d bytes written of an entry declared past the free space", n)
		}
	})
}

// noise is n bytes no codec compresses.
func noise(n int) string {
	var b []byte
	sum := sha256.Sum256(nil)
	for len(b) < n {
		sum = sha256.Sum256(sum[:])
		b = append(b, sum[:]...)
	}
	return string(b[:n])
}

// written is how many bytes the files under dir hold.
func written(t *testing.T, dir string) int64 {
	t.Helper()
	var n int64
	err := filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		info, err := d.Info()
		n += info.Size()
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestACorruptArchiveFailsNamingTheEntry(t *testing.T) {
	gz := compressed(t, Gzip, tarOf(t, file("first.txt", "1"), file("second.txt", noise(30000))))
	_, err := extract(t, put(t, "cut.tar.gz", gz[:len(gz)-200]), 1<<40, DefaultLimits)
	var ee *EntryError
	if !errors.Is(err, ErrCorrupt) || !errors.As(err, &ee) || ee.Name != "second.txt" {
		t.Errorf("a truncated tar.gz: %v, want ErrCorrupt naming second.txt", err)
	}
	z := zipOf(t, zipEntry{h: zip.FileHeader{Name: "ok.txt", Method: zip.Store}, body: "fine"}, zipEntry{h: zip.FileHeader{Name: "bad.txt", Method: zip.Store}, body: "will be flipped"})
	i := bytes.Index(z, []byte("will be flipped"))
	z[i] ^= 0xff
	_, err = extract(t, put(t, "flipped.zip", z), 1<<40, DefaultLimits)
	if !errors.Is(err, ErrCorrupt) || !errors.As(err, &ee) || ee.Name != "bad.txt" {
		t.Errorf("a flipped zip entry: %v, want ErrCorrupt naming bad.txt", err)
	}
	_, err = extract(t, put(t, "cut.zip", z[:len(z)/2]), 1<<40, DefaultLimits)
	if !errors.Is(err, ErrCorrupt) {
		t.Errorf("a zip cut in half: %v, want ErrCorrupt", err)
	}
}

// An xz block asking for a dictionary past Window is refused: the header
// of a small stream is made to declare 512 MiB, its checksum with it.
func TestAnXzDictionaryPastTheWindowIsRefused(t *testing.T) {
	const blockHeader, dictAt, dict512MiB = 12, 16, 34
	data := compressed(t, Xz, []byte("small"))
	data[dictAt] = dict512MiB
	sumAt := blockHeader + int(data[blockHeader])*4
	binary.LittleEndian.PutUint32(data[sumAt:], crc32.ChecksumIEEE(data[blockHeader:sumAt]))
	_, err := extract(t, put(t, "notes.txt.xz", data), 1<<40, DefaultLimits)
	var tooLarge *lzma.ErrDictSize
	if !errors.Is(err, ErrCorrupt) || !errors.As(err, &tooLarge) {
		t.Errorf("a 512 MiB dictionary: %v, want ErrCorrupt for its size", err)
	}
}

func TestExtractStopsOnceCancelled(t *testing.T) {
	path := put(t, "big.tar", tarOf(t, file("a", strings.Repeat("a", 3<<20))))
	a, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = a.Close() }()
	ctx, cancel := context.WithCancel(context.Background())
	reports := 0
	err = Extract(ctx, a, t.TempDir(), Options{Limits: DefaultLimits, Free: 1 << 40, Progress: func(Progress) {
		reports++
		cancel()
	}})
	if !errors.Is(err, context.Canceled) || reports != 1 {
		t.Errorf("%v after %d reports, want context.Canceled after 1", err, reports)
	}
}

func TestCreateRoundTripsEveryTarget(t *testing.T) {
	src := t.TempDir()
	files := map[string]string{
		"docs/readme.md":        "# readme\n",
		"docs/deep/ünïcode.txt": "names in UTF-8\n",
		"docs/empty":            "",
		"big.bin":               strings.Repeat("0123456789abcdef", 1<<17),
		"skip.txt":              "not selected",
	}
	for name, body := range files {
		p := filepath.Join(src, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("readme.md", filepath.Join(src, "docs", "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(src, "docs/readme.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	want := treeOf(t, src)
	delete(want, "skip.txt")
	for _, target := range Targets {
		t.Run(target.String(), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "out"+target.Extension())
			out, err := os.Create(path)
			if err != nil {
				t.Fatal(err)
			}
			var last Progress
			err = Create(context.Background(), out, target, src, []string{"docs", "big.bin"}, func(p Progress) { last = p })
			if cerr := out.Close(); err == nil {
				err = cerr
			}
			if err != nil {
				t.Fatal(err)
			}
			if last.Done != last.Total || last.Total != int64(len(files["big.bin"])+len(files["docs/readme.md"])+len(files["docs/deep/ünïcode.txt"])) {
				t.Errorf("progress ended at %d of %d", last.Done, last.Total)
			}
			a, err := Open(path)
			if err != nil {
				t.Fatal(err)
			}
			if a.Kind() != target.Kind() {
				t.Errorf("created %v, want %v", a.Kind(), target.Kind())
			}
			_ = a.Close()
			sameTree(t, treeOf(t, extractAll(t, path)), want)
		})
	}
}

func TestCreateRefusesANameOutsideItsFolder(t *testing.T) {
	for _, name := range []string{"", ".", "..", "a/b"} {
		if err := Create(context.Background(), io.Discard, TargetZip, t.TempDir(), []string{name}, nil); err == nil {
			t.Errorf("%q: created", name)
		}
	}
}

func TestWalkStopsAtSkipAll(t *testing.T) {
	a, err := Open(put(t, "three.tar", tarOf(t, file("1", "1"), file("2", "2"), file("3", "3"))))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = a.Close() }()
	var seen []string
	err = a.Walk(context.Background(), func(e Entry, _ io.Reader) error {
		seen = append(seen, e.Name)
		if len(seen) == 2 {
			return fs.SkipAll
		}
		return nil
	})
	if err != nil || strings.Join(seen, ",") != "1,2" {
		t.Errorf("%v after %v, want nil after 1,2", err, seen)
	}
}

func TestKindOfType(t *testing.T) {
	if k, ok := KindOfType("application/x-compressed-tar"); !ok || k != (Kind{Format: Tar, Codec: Gzip}) {
		t.Errorf("a compressed tar: %v %v", k, ok)
	}
	if _, ok := KindOfType(mediatype.Text); ok {
		t.Error("text/plain names an archive")
	}
}

func TestAnEncryptedZipEntryNeedsAPassword(t *testing.T) {
	data := zipOf(t, zipEntry{h: zip.FileHeader{Name: "secret.txt", Method: zip.Store, Flags: zipFlagEncrypted}, body: "x", raw: []byte("ciphertext")})
	dir, err := extract(t, put(t, "secret.zip", data), 1<<40, DefaultLimits)
	var ee *EntryError
	if !errors.Is(err, ErrEncrypted) || !errors.As(err, &ee) || ee.Name != "secret.txt" {
		t.Fatalf("%v, want ErrEncrypted naming secret.txt", err)
	}
	if n := written(t, dir); n != 0 {
		t.Errorf("%d bytes written of an encrypted entry", n)
	}
}

func TestWalkListsASevenZipArchive(t *testing.T) {
	a, err := Open(filepath.Join("..", "sevenzip", "testdata", "listing.7z"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = a.Close() }()
	if a.Kind() != (Kind{Format: SevenZip}) {
		t.Errorf("%v, want 7z", a.Kind())
	}
	var names []string
	if err := a.Walk(context.Background(), func(e Entry, _ io.Reader) error {
		names = append(names, e.Name)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(names, ","); got != "empty,src,empty.txt,readme.txt,src/main.go" {
		t.Errorf("listed %s", got)
	}
}

func TestStem(t *testing.T) {
	for name, want := range map[string]string{
		"a.tar.gz": "a", "a.tgz": "a", "a.TAR.XZ": "a", "a.zip": "a", "photos.2026.7z": "photos.2026",
		"notes.txt.gz": "notes.txt", "a": "a", ".zip": ".zip", "a.txt": "a.txt",
	} {
		if got := Stem(name); got != want {
			t.Errorf("Stem(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestOpensAsArchive(t *testing.T) {
	for typ, want := range map[string]bool{
		mediatype.Zip: true, "application/x-compressed-tar": true, mediatype.Gzip: true,
		mediatype.EPUB: false, mediatype.JavaArchive: false, mediatype.Text: false,
	} {
		if got := OpensAsArchive(typ); got != want {
			t.Errorf("OpensAsArchive(%q) = %v, want %v", typ, got, want)
		}
	}
}

func TestExtractWritesASevenZipArchive(t *testing.T) {
	dir := extractAll(t, filepath.Join("..", "sevenzip", "testdata", "lzma2.7z"))
	got := treeOf(t, dir)
	if got["sub/hello.txt"] != "-rw-r--r-- hello from 7-Zip\n" || got["empty.txt"] != "-rw-r--r-- " || got["emptydir"] != "dir -rwxr-xr-x" || len(got["words.txt"]) != len("-rw-r--r-- ")+4390 {
		t.Errorf("extracted %v", got)
	}
	info, err := os.Stat(filepath.Join(dir, "words.txt"))
	if err != nil || !info.ModTime().Equal(stamp()) {
		t.Errorf("words.txt: %v, %v", info, err)
	}
}

func TestEncryptedSevenZipContentsFailNamingTheEntry(t *testing.T) {
	_, err := extract(t, filepath.Join("..", "sevenzip", "testdata", "encrypted-contents.7z"), 1<<40, DefaultLimits)
	var ee *EntryError
	if !errors.Is(err, ErrEncrypted) || !errors.As(err, &ee) || ee.Name != "sub/hello.txt" {
		t.Errorf("%v, want ErrEncrypted naming sub/hello.txt", err)
	}
	_, err = extract(t, filepath.Join("..", "sevenzip", "testdata", "encrypted.7z"), 1<<40, DefaultLimits)
	if !errors.Is(err, ErrEncrypted) {
		t.Errorf("an encrypted header: %v, want ErrEncrypted", err)
	}
}

// The fixtures the tier 2 codecs' tools made: words.txt as 7-Zip's
// fixtures hold it, mixed.txt words and letters for compress -b10, which clears its table, rep.txt lines
// for lz4's linked and checked blocks.
const (
	wordsSum = "672b35ba3b1cfe1cd94bce34d0a59b2cc9b33b74dc83ac872c278b082173e683"
	mixedSum = "3741336098df00a8f24fcf0fe8e97eebdd3d39d6611d220695947466fe2644e4"
	repSum   = "6ccf726e92154641774919c1551dcd49a04fc0e4cbb704a6bcc1a78e731f9548"
)

func TestExtractDecompressesEveryTier2Codec(t *testing.T) {
	for name, want := range map[string]struct {
		file, sum string
		kind      Kind
	}{
		"words.txt.lz":        {"words.txt", wordsSum, Kind{Format: Stream, Codec: Lzip}},
		"words.txt.lz4":       {"words.txt", wordsSum, Kind{Format: Stream, Codec: Lz4}},
		"words.txt.Z":         {"words.txt", wordsSum, Kind{Format: Stream, Codec: Compress}},
		"mixed10.txt.Z":       {"mixed10.txt", mixedSum, Kind{Format: Stream, Codec: Compress}},
		"rep-linked.txt.lz4":  {"rep-linked.txt", repSum, Kind{Format: Stream, Codec: Lz4}},
		"rep-checked.txt.lz4": {"rep-checked.txt", repSum, Kind{Format: Stream, Codec: Lz4}},
	} {
		path := filepath.Join("testdata", name)
		a, err := Open(path)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if a.Kind() != want.kind {
			t.Errorf("%s: %v, want %v", name, a.Kind(), want.kind)
		}
		_ = a.Close()
		data, err := os.ReadFile(filepath.Join(extractAll(t, path), want.file))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if sum := sha256.Sum256(data); hex.EncodeToString(sum[:]) != want.sum {
			t.Errorf("%s: %d bytes that do not match", name, len(data))
		}
	}
}

func TestTier2CodecsRefuseDamage(t *testing.T) {
	for _, name := range []string{"words.txt.lz", "words.txt.lz4", "rep-checked.txt.lz4", "words.txt.Z"} {
		data, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		for _, damaged := range [][]byte{data[:len(data)*2/3], flip(data, len(data)/2)} {
			_, err := extract(t, put(t, name, damaged), 1<<40, DefaultLimits)
			if err == nil && !strings.HasSuffix(name, ".Z") {
				t.Errorf("damaged %s extracted", name)
			}
			if err != nil && !errors.Is(err, ErrCorrupt) {
				t.Errorf("damaged %s: %v, want ErrCorrupt", name, err)
			}
		}
	}
}

// flip is data with the byte at i inverted.
func flip(data []byte, i int) []byte {
	out := bytes.Clone(data)
	out[i] ^= 0xff
	return out
}

// tier2Tree is the tree the cpio, ar and ISO 9660 fixtures hold, as
// cpio, ar and xorriso stored it.
func tier2Tree() map[string]string {
	return map[string]string{
		"sub":           "dir -rwxr-xr-x",
		"sub/hello.txt": "-rw-r--r-- hello, tier two\n",
		"top.txt":       "-rw-r--r-- top\n",
		"hard.txt":      "-rw-r--r-- top\n",
		"link":          "link sub/hello.txt",
	}
}

func TestExtractReadsEveryCpioFormat(t *testing.T) {
	for _, name := range []string{"tree.newc.cpio", "tree.odc.cpio", "tree.crc.cpio", "tree.bin.cpio"} {
		t.Run(name, func(t *testing.T) {
			a, err := Open(filepath.Join("testdata", name))
			if err != nil {
				t.Fatal(err)
			}
			if a.Kind() != (Kind{Format: Cpio}) {
				t.Errorf("%v, want cpio", a.Kind())
			}
			_ = a.Close()
			sameTree(t, treeOf(t, extractAll(t, filepath.Join("testdata", name))), tier2Tree())
		})
	}
}

func TestACpioArchiveCompressedIsOneToo(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "tree.newc.cpio"))
	if err != nil {
		t.Fatal(err)
	}
	path := put(t, "tree.cpio.gz", compressed(t, Gzip, data))
	a, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if a.Kind() != (Kind{Format: Cpio, Codec: Gzip}) {
		t.Errorf("%v, want cpio.gz", a.Kind())
	}
	_ = a.Close()
	sameTree(t, treeOf(t, extractAll(t, path)), tier2Tree())
}

func TestADamagedCpioArchiveFails(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "tree.crc.cpio"))
	if err != nil {
		t.Fatal(err)
	}
	i := bytes.Index(data, []byte("hello, tier two"))
	for name, damaged := range map[string][]byte{"flipped": flip(data, i), "cut": data[:i+5]} {
		_, err := extract(t, put(t, "tree.cpio", damaged), 1<<40, DefaultLimits)
		var ee *EntryError
		if !errors.Is(err, ErrCorrupt) || !errors.As(err, &ee) || ee.Name != "sub/hello.txt" {
			t.Errorf("%s: %v, want ErrCorrupt naming sub/hello.txt", name, err)
		}
	}
}

// arOf is an ar archive of one member named member.txt of body, its mode
// field mode, padded to an even length as ar writes one.
func arOf(mode, body string) []byte {
	d := []byte(body)
	if len(d)%2 == 1 {
		d = append(d, '\n')
	}
	h := fmt.Sprintf("%-16s%-12d%-6d%-6d%-8s%-10d`\n", "member.txt/", stamp().Unix(), 0, 0, mode, len(body))
	return append(append([]byte(arMagic), h...), d...)
}

// An ar member's mode field reads as its permission bits, the widest an
// eight-character field of octal can be one of them; a field that is no
// octal number is corrupt, naming the member.
func TestAnArMemberModeReads(t *testing.T) {
	for mode, want := range map[string]string{"100644": "-rw-r--r--", "77777777": "-rwxrwxrwx"} {
		sameTree(t, treeOf(t, extractAll(t, put(t, "member.a", arOf(mode, "hi")))), map[string]string{"member.txt": want + " hi"})
	}
	_, err := extract(t, put(t, "bad.a", arOf("100648", "hi")), 1<<40, DefaultLimits)
	var ee *EntryError
	if !errors.Is(err, ErrCorrupt) || !errors.As(err, &ee) || ee.Name != "member.txt" {
		t.Errorf("a mode of 100648: %v, want ErrCorrupt naming member.txt", err)
	}
}

func TestExtractReadsArArchivesAndDebianPackages(t *testing.T) {
	sameTree(t, treeOf(t, extractAll(t, filepath.Join("testdata", "lib.a"))), map[string]string{
		"top.txt":   "-rw-r--r-- top\n",
		"hello.txt": "-rw-r--r-- hello, tier two\n",
	})
	got := treeOf(t, extractAll(t, filepath.Join("testdata", "lys-test.deb")))
	if got["debian-binary"] != "-rw-r--r-- 2.0\n" || !strings.HasPrefix(got["control.tar.xz"], "-rw-r--r-- \xfd7zXZ") || !strings.HasPrefix(got["data.tar.xz"], "-rw-r--r-- \xfd7zXZ") || len(got) != 3 {
		t.Errorf("the package holds %q", got)
	}
}

func TestExtractReadsAnRPMsPayload(t *testing.T) {
	got := treeOf(t, extractAll(t, filepath.Join("testdata", "lys-test.rpm")))
	if got["usr/share/lys-test/readme.txt"] != "-rw-r--r-- rpm payload\n" {
		t.Errorf("the package holds %q", got)
	}
	data, err := os.ReadFile(filepath.Join("testdata", "lys-test.rpm"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = extract(t, put(t, "cut.rpm", data[:len(data)-40]), 1<<40, DefaultLimits)
	if !errors.Is(err, ErrCorrupt) {
		t.Errorf("a cut package: %v, want ErrCorrupt", err)
	}
}

// gunzipped is the fixture name, which is gzipped, decompressed into a
// file of its own.
func gunzipped(t *testing.T, name string) string {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", name+".gz"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	r, err := decoder(Gzip, f)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return put(t, name, data)
}

func TestExtractReadsISO9660Images(t *testing.T) {
	t.Run("rock ridge", func(t *testing.T) {
		path := gunzipped(t, "tree.iso")
		a, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		if a.Kind() != (Kind{Format: ISO}) {
			t.Errorf("%v, want iso", a.Kind())
		}
		_ = a.Close()
		dir := extractAll(t, path)
		sameTree(t, treeOf(t, dir), tier2Tree())
		info, err := os.Stat(filepath.Join(dir, "top.txt"))
		if err != nil || !info.ModTime().Equal(stamp()) {
			t.Errorf("top.txt: %v, %v", info, err)
		}
	})
	t.Run("joliet", func(t *testing.T) {
		got := treeOf(t, extractAll(t, gunzipped(t, "joliet.iso")))
		for _, name := range []string{"top.txt", "hard.txt", "sub/hello.txt"} {
			if _, ok := got[name]; !ok {
				t.Errorf("no %s in %v", name, got)
			}
		}
	})
	t.Run("plain", func(t *testing.T) {
		got := treeOf(t, extractAll(t, gunzipped(t, "plain.iso")))
		if got["top.txt"] != "-rw-r--r-- top\n" || got["sub/hello.txt"] != "-rw-r--r-- hello, tier two\n" {
			t.Errorf("extracted %v", got)
		}
	})
}

// The files the RAR fixtures hold, as rar 7 was given them: the tier 2
// tree, 7-Zip's words, and its x86 code and table for the filters.
const (
	codeSum  = "7af90a4d9c72ad1f3273ebd4e54c4983beccd8d29b7377809c16c44affe3dce9"
	tableSum = "d6df4ea366fa4ff305d8c91d84aee4e8f3b4e0e1bfeb4fb0bb03db7997301412"
)

// summed is the tree at dir with the contents of files past 64 bytes
// as their SHA-256.
func summed(t *testing.T, dir string) map[string]string {
	t.Helper()
	got := treeOf(t, dir)
	for k, v := range got {
		if mode, body, ok := strings.Cut(v, " "); ok && len(body) > 64 {
			sum := sha256.Sum256([]byte(body))
			got[k] = mode + " " + hex.EncodeToString(sum[:])
		}
	}
	return got
}

func TestExtractReadsRar5Archives(t *testing.T) {
	cases := map[string]map[string]string{
		"rar5.rar": {
			"sub": "dir -rwxr-xr-x", "sub/hello.txt": "-rw-r--r-- hello, tier two\n", "top.txt": "-rw-r--r-- top\n",
			"link": "link sub/hello.txt", "words.txt": "-rw-r--r-- " + wordsSum,
		},
		"rar5-solid.rar": {
			"sub": "dir -rwxr-xr-x", "sub/hello.txt": "-rw-r--r-- hello, tier two\n", "top.txt": "-rw-r--r-- top\n",
			"words.txt": "-rw-r--r-- " + wordsSum, "table.bin": "-rw-r--r-- " + tableSum,
		},
		"rar5-store.rar":      {"sub": "dir -rwx------", "sub/hello.txt": "-rw-r--r-- hello, tier two\n"},
		"rar5-filters.rar":    {"code.bin": "-rw-r--r-- " + codeSum, "table.bin": "-rw-r--r-- " + tableSum},
		"rar5-vol.part01.rar": {"words.txt": "-rw-r--r-- " + wordsSum, "code.bin": "-rw-r--r-- " + codeSum},
		"rar5-vol.part03.rar": {"words.txt": "-rw-r--r-- " + wordsSum, "code.bin": "-rw-r--r-- " + codeSum},
	}
	for name, want := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join("testdata", name)
			a, err := Open(path)
			if err != nil {
				t.Fatal(err)
			}
			if a.Kind() != (Kind{Format: Rar}) {
				t.Errorf("%v, want rar", a.Kind())
			}
			_ = a.Close()
			dir := extractAll(t, path)
			sameTree(t, summed(t, dir), want)
		})
	}
}

func TestRar5FailsAsItShould(t *testing.T) {
	for name, want := range map[string]error{"rar5-enc.rar": ErrEncrypted, "rar5-enchead.rar": ErrEncrypted} {
		if _, err := extract(t, filepath.Join("testdata", name), 1<<40, DefaultLimits); !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", name, err, want)
		}
	}
	dir := t.TempDir()
	for _, n := range []string{"rar5-vol.part01.rar", "rar5-vol.part02.rar", "rar5-vol.part04.rar"} {
		data, err := os.ReadFile(filepath.Join("testdata", n))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, n), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	a, err := Open(filepath.Join(dir, "rar5-vol.part01.rar"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = a.Close() }()
	err = Extract(context.Background(), a, t.TempDir(), Options{Limits: DefaultLimits, Free: 1 << 40})
	if !errors.Is(err, ErrMissingVolume) || !strings.Contains(err.Error(), "rar5-vol.part03.rar") {
		t.Errorf("a missing volume: %v, want ErrMissingVolume naming rar5-vol.part03.rar", err)
	}
	data, err := os.ReadFile(filepath.Join("testdata", "rar5.rar"))
	if err != nil {
		t.Fatal(err)
	}
	i := bytes.Index(data, []byte("words.txt")) + 60
	_, err = extract(t, put(t, "flipped.rar", flip(data, i)), 1<<40, DefaultLimits)
	if !errors.Is(err, ErrCorrupt) {
		t.Errorf("a flipped byte: %v, want ErrCorrupt", err)
	}
}

// extractWith extracts the archive at path with password into a new
// folder.
func extractWith(t *testing.T, path, password string) (string, error) {
	t.Helper()
	a, err := OpenWithPassword(path, password)
	if err != nil {
		return "", err
	}
	defer func() { _ = a.Close() }()
	dir := t.TempDir()
	return dir, Extract(context.Background(), a, dir, Options{Limits: DefaultLimits, Free: 1 << 40})
}

func TestEncryptedZipsOpenWithTheirPasswordAlone(t *testing.T) {
	for _, name := range []string{"zipcrypto-7z.zip", "zipcrypto-infozip.zip", "aes128.zip", "aes256.zip"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join("testdata", name)
			dir, err := extractWith(t, path, "secret")
			if err != nil {
				t.Fatal(err)
			}
			got := summed(t, dir)
			if !strings.HasSuffix(got["words.txt"], wordsSum) || !strings.HasSuffix(got["sub/hello.txt"], " hello from 7-Zip\n") {
				t.Errorf("extracted %v", got)
			}
			for password, want := range map[string]error{"": ErrEncrypted, "wrong": ErrPassword, "secreT": ErrPassword} {
				dir, err := extractWith(t, path, password)
				if !errors.Is(err, want) {
					t.Errorf("password %q: %v, want %v", password, err, want)
				}
				if n := written(t, dir); n != 0 {
					t.Errorf("password %q: %d bytes written", password, n)
				}
			}
		})
	}
	dir, err := extractWith(t, filepath.Join("testdata", "zipcrypto-stream.zip"), "secret")
	if err != nil {
		t.Fatal(err)
	}
	if got := treeOf(t, dir); !strings.HasSuffix(got["-"], " piped\n") {
		t.Errorf("a ZipCrypto entry with a data descriptor: %v", got)
	}
}

func TestATamperedAESEntryFailsItsAuthentication(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "aes256.zip"))
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(zr.File, func(f *zip.File) bool { return f.Name == "words.txt" })
	off, err := zr.File[i].DataOffset()
	if err != nil {
		t.Fatal(err)
	}
	_, err = extractWith(t, put(t, "tampered.zip", flip(data, int(off)+40)), "secret")
	if !errors.Is(err, ErrCorrupt) {
		t.Errorf("%v, want ErrCorrupt", err)
	}
}

func TestExtractReadsRar4Archives(t *testing.T) {
	cases := map[string]map[string]string{
		"rar4.rar": {
			"sub": "dir -rwxr-xr-x", "sub/hello.txt": "-rw-r--r-- hello, tier two\n", "top.txt": "-rw-r--r-- top\n",
			"link": "link sub/hello.txt", "words.txt": "-rw-r--r-- " + wordsSum,
		},
		"rar4-solid.rar": {
			"sub": "dir -rwxr-xr-x", "sub/hello.txt": "-rw-r--r-- hello, tier two\n", "top.txt": "-rw-r--r-- top\n",
			"words.txt": "-rw-r--r-- " + wordsSum, "table.bin": "-rw-r--r-- " + tableSum,
		},
		"rar4-store.rar":      {"sub": "dir -rwx------", "sub/hello.txt": "-rw-r--r-- hello, tier two\n"},
		"rar4-ppmd.rar":       {"words.txt": "-rw-r--r-- " + wordsSum},
		"rar4-filters.rar":    {"code.bin": "-rw-r--r-- " + codeSum, "table.bin": "-rw-r--r-- " + tableSum},
		"rar4-vol.part02.rar": {"words.txt": "-rw-r--r-- " + wordsSum, "code.bin": "-rw-r--r-- " + codeSum},
		"rar4-old.r00":        {"words.txt": "-rw-r--r-- " + wordsSum, "code.bin": "-rw-r--r-- " + codeSum},
	}
	for name, want := range cases {
		t.Run(name, func(t *testing.T) {
			sameTree(t, summed(t, extractAll(t, filepath.Join("testdata", name))), want)
		})
	}
}

// The fixtures rar 6 made with its audio and colour filters forced,
// and with a PPMd model of 1 MiB the text overflows, so it restarts.
func TestExtractRunsRar4sFiltersAndPPMdRestarts(t *testing.T) {
	for name, want := range map[string][2]string{
		"rar4-audio.rar":        {"audio.raw", "fcc4d4e4ae6b53905c5b1b814c5c3dc6b61c0012a6920d1078126bd56bd3e7c2"},
		"rar4-rgb.rar":          {"image.rgb", "d1da53da0ec157341cf8dee5e475fab51258a0b679e12aa53feb2232c438f5f5"},
		"rar4-ppmd-restart.rar": {"prose.txt", "6ffb17a41af983b39039c7c9aa45e4dd12a8784ee0ed5fbab2bcba2e59ff5a9a"},
	} {
		data, err := os.ReadFile(filepath.Join(extractAll(t, filepath.Join("testdata", name)), want[0]))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if sum := sha256.Sum256(data); hex.EncodeToString(sum[:]) != want[1] {
			t.Errorf("%s: %d bytes that do not match", name, len(data))
		}
	}
}

func TestRar4FailsAsItShould(t *testing.T) {
	for name, want := range map[string]error{"rar4-enc.rar": ErrEncrypted, "rar4-enchead.rar": ErrEncrypted} {
		if _, err := extract(t, filepath.Join("testdata", name), 1<<40, DefaultLimits); !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", name, err, want)
		}
	}
	for _, name := range []string{"rar4.rar", "rar4-ppmd.rar", "rar4-filters.rar"} {
		data, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		for _, damaged := range [][]byte{flip(data, len(data)-60), data[:len(data)-60]} {
			if _, err := extract(t, put(t, name, damaged), 1<<40, DefaultLimits); !errors.Is(err, ErrCorrupt) {
				t.Errorf("a damaged %s: %v, want ErrCorrupt", name, err)
			}
		}
	}
}

func TestEncryptedSevenZipsOpenWithTheirPasswordAlone(t *testing.T) {
	for _, name := range []string{"encrypted-contents.7z", "enchead-secret.7z", "aes-solid.7z"} {
		path := filepath.Join("..", "sevenzip", "testdata", name)
		dir, err := extractWith(t, path, "secret")
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if got := treeOf(t, dir); got["sub/hello.txt"] != "-rw-r--r-- hello from 7-Zip\n" {
			t.Errorf("%s: %v", name, got)
		}
		for password, want := range map[string]error{"": ErrEncrypted, "wrong": ErrPassword} {
			if _, err := extractWith(t, path, password); !errors.Is(err, want) {
				t.Errorf("%s with %q: %v, want %v", name, password, err, want)
			}
		}
	}
}

func TestEncryptedRarsOpenWithTheirPasswordAlone(t *testing.T) {
	cases := map[string]map[string]string{
		"rar5-aes.rar":       {"sub/hello.txt": "-rw-r--r-- hello, tier two\n", "words.txt": "-rw-r--r-- " + wordsSum},
		"rar5-aes-store.rar": {"sub/hello.txt": "-rw-r--r-- hello, tier two\n"},
		"rar5-aes-head.rar":  {"sub/hello.txt": "-rw-r--r-- hello, tier two\n", "words.txt": "-rw-r--r-- " + wordsSum, "table.bin": "-rw-r--r-- " + tableSum},
		"rar4-aes.rar":       {"sub/hello.txt": "-rw-r--r-- hello, tier two\n", "words.txt": "-rw-r--r-- " + wordsSum},
		"rar4-aes-store.rar": {"sub/hello.txt": "-rw-r--r-- hello, tier two\n"},
		"rar4-aes-head.rar":  {"sub/hello.txt": "-rw-r--r-- hello, tier two\n", "words.txt": "-rw-r--r-- " + wordsSum, "table.bin": "-rw-r--r-- " + tableSum},
	}
	for name, want := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join("testdata", name)
			dir, err := extractWith(t, path, "secret")
			if err != nil {
				t.Fatal(err)
			}
			got := summed(t, dir)
			delete(got, "sub")
			sameTree(t, got, want)
			for password, wantErr := range map[string]error{"": ErrEncrypted, "wrong": ErrPassword, "Secret": ErrPassword} {
				dir, err := extractWith(t, path, password)
				if !errors.Is(err, wantErr) {
					t.Errorf("password %q: %v, want %v", password, err, wantErr)
				}
				if n := written(t, dir); n != 0 && errors.Is(wantErr, ErrEncrypted) && strings.Contains(name, "head") {
					t.Errorf("password %q: %d bytes written of an archive whose headers are encrypted", password, n)
				}
			}
		})
	}
}

func TestRarKeyDerivationsMatchTheirFormats(t *testing.T) {
	k := rar5KDF("secret", bytes.Repeat([]byte{1}, rar5SaltSize), 0)
	if len(k.key) != 32 || len(k.macKey) != 32 || len(k.check) != rar5CheckSize || bytes.Equal(k.key, k.macKey) {
		t.Errorf("RAR 5 keys %x %x %x", k.key, k.macKey, k.check)
	}
	a, b := rar4KDF("secret", []byte("saltsalt")), rar4KDF("secreT", []byte("saltsalt"))
	if len(a.key) != 16 || len(a.iv) != 16 || bytes.Equal(a.key, b.key) {
		t.Errorf("RAR 4 keys %x %x, another password's %x", a.key, a.iv, b.key)
	}
}

// blake2sOf is plain BLAKE2s-256 of data, the compression this
// package's BLAKE2sp is built on, set up as a lone node.
func blake2sOf(data []byte) [blake2sSize]byte {
	var s blake2s
	s.h = blake2sIV
	s.h[0] ^= 0x01010000 | blake2sSize
	s.write(data)
	return s.sum()
}

func TestBlake2sAndBlake2spMatchTheirReferences(t *testing.T) {
	if got := blake2sOf([]byte("abc")); hex.EncodeToString(got[:]) != "508c5e8c327c14e2e1a72ba34eeb452f37458b209ed63a294d999b4c86675982" {
		t.Errorf("BLAKE2s(abc) = %x", got)
	}
	if got := newBlake2sp().Sum(); hex.EncodeToString(got[:]) != "dd0e891776933f43c7d032b08a917e25741f8aa9a12c12e1cac8801500f2ca4f" {
		t.Errorf("BLAKE2sp() = %x", got)
	}
	data := []byte(noise(5000))
	whole := newBlake2sp()
	_, _ = whole.Write(data)
	parts := newBlake2sp()
	for i := 0; i < len(data); i += 7 {
		_, _ = parts.Write(data[i:min(i+7, len(data))])
	}
	if whole.Sum() != parts.Sum() {
		t.Error("BLAKE2sp differs by how its input is split")
	}
}

func TestRar5ChecksFilesByTheirBlake2spHash(t *testing.T) {
	want := map[string]string{"sub/hello.txt": "-rw-r--r-- hello, tier two\n", "words.txt": "-rw-r--r-- " + wordsSum, "table.bin": "-rw-r--r-- " + tableSum}
	got := summed(t, extractAll(t, filepath.Join("testdata", "rar5-blake2.rar")))
	delete(got, "sub")
	sameTree(t, got, want)
	dir, err := extractWith(t, filepath.Join("testdata", "rar5-blake2-aes.rar"), "secret")
	if err != nil {
		t.Fatal(err)
	}
	got = summed(t, dir)
	delete(got, "sub")
	delete(want, "table.bin")
	sameTree(t, got, want)
	data, err := os.ReadFile(filepath.Join("testdata", "rar5-blake2.rar"))
	if err != nil {
		t.Fatal(err)
	}
	i := bytes.Index(data, []byte("hello, tier two"))
	if i < 0 {
		t.Skip("the fixture stores hello.txt compressed")
	}
	_, err = extract(t, put(t, "flipped.rar", flip(data, i)), 1<<40, DefaultLimits)
	var ee *EntryError
	if !errors.Is(err, ErrCorrupt) || !errors.As(err, &ee) || ee.Name != "sub/hello.txt" {
		t.Errorf("a flipped stored byte: %v, want ErrCorrupt naming sub/hello.txt", err)
	}
}

// gunzipInto writes the gzipped fixture name, decompressed, to dir
// under its name without ".gz".
func gunzipInto(t *testing.T, dir, name string) {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	r, err := decoder(Gzip, f)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, strings.TrimSuffix(name, ".gz")), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// copyFixtures copies the fixtures names into a folder of their own.
func copyFixtures(t *testing.T, names ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, n := range names {
		data, err := os.ReadFile(filepath.Join("testdata", n))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, n), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestA7zSplitInVolumesOpensFromAnyOfThem(t *testing.T) {
	dir := copyFixtures(t, "vol.7z.001", "vol.7z.002", "vol.7z.003")
	for _, part := range []string{"vol.7z.001", "vol.7z.002", "vol.7z.003"} {
		got := summed(t, extractAll(t, filepath.Join(dir, part)))
		if !strings.HasSuffix(got["words.txt"], wordsSum) || !strings.HasSuffix(got["code.bin"], codeSum) || got["sub/hello.txt"] != "-rw-r--r-- hello from 7-Zip\n" {
			t.Errorf("from %s: %v", part, got)
		}
	}
	gap := copyFixtures(t, "vol.7z.001", "vol.7z.003")
	if _, err := Open(filepath.Join(gap, "vol.7z.001")); !errors.Is(err, ErrMissingVolume) || !strings.Contains(err.Error(), "vol.7z.002") {
		t.Errorf("a volume missing between two: %v, want ErrMissingVolume naming vol.7z.002", err)
	}
	short := copyFixtures(t, "vol.7z.001", "vol.7z.002")
	if _, err := Open(filepath.Join(short, "vol.7z.002")); !errors.Is(err, ErrMissingVolume) || !strings.Contains(err.Error(), "vol.7z.003") {
		t.Errorf("the last volume missing: %v, want ErrMissingVolume naming vol.7z.003", err)
	}
	if _, err := Open(filepath.Join(copyFixtures(t, "vol.7z.002", "vol.7z.003"), "vol.7z.002")); !errors.Is(err, ErrMissingVolume) || !strings.Contains(err.Error(), "vol.7z.001") {
		t.Errorf("the first volume missing: %v, want ErrMissingVolume naming vol.7z.001", err)
	}
}

// linesSum is the SHA-256 of the 103890 bytes of lines the split zip
// fixture stores.
const linesSum = "a857566d7e9fd1871e107869bd1463d6a77e20aed9f0c9e225aabfaec9f75053"

func TestASplitZipOpensFromAnyOfItsDisks(t *testing.T) {
	dir := t.TempDir()
	gunzipInto(t, dir, "split.z01.gz")
	gunzipInto(t, dir, "split.zip.gz")
	for _, part := range []string{"split.zip", "split.z01"} {
		got := summed(t, extractAll(t, filepath.Join(dir, part)))
		if !strings.HasSuffix(got["lines.txt"], linesSum) || !strings.HasSuffix(got["words.txt"], wordsSum) || !strings.HasSuffix(got["sub/hello.txt"], "hello, split\n") {
			t.Errorf("from %s: %v", part, got)
		}
	}
	missing := t.TempDir()
	gunzipInto(t, missing, "split.zip.gz")
	data, err := os.ReadFile(filepath.Join(missing, "split.zip"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(missing, "split.z02"), data[:10], 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := extract(t, filepath.Join(missing, "split.zip"), 1<<40, DefaultLimits); !errors.Is(err, ErrMissingVolume) || !strings.Contains(err.Error(), "split.z01") {
		t.Errorf("a disk missing: %v, want ErrMissingVolume naming split.z01", err)
	}
}

func TestArchiveTypesAreSortedAndOneEach(t *testing.T) {
	for i := 1; i < len(archiveTypes); i++ {
		if archiveTypes[i-1].name >= archiveTypes[i].name {
			t.Fatalf("%q sorts at or after %q", archiveTypes[i-1].name, archiveTypes[i].name)
		}
	}
	for _, e := range archiveTypes {
		if got, ok := KindOfType(e.name); !ok || got != e.kind {
			t.Errorf("KindOfType(%q) = %v, %v; want %v", e.name, got, ok, e.kind)
		}
		if OpensAsArchive(e.name) == e.ownApp {
			t.Errorf("OpensAsArchive(%q) = %v, want %v", e.name, !e.ownApp, !e.ownApp)
		}
	}
	if _, ok := KindOfType(mediatype.Text); ok {
		t.Error("text/plain names an archive kind")
	}
	if OpensAsArchive(mediatype.Text) {
		t.Error("text/plain opens as an archive")
	}
}

func TestVolumeNamesParseAsTheirNumberingSays(t *testing.T) {
	for base, want := range map[string]string{"a.001": "a", "a.b.999": "a.b", "a.01": "", "a.0011": "", ".001": "", "a.0x1": ""} {
		if got, ok := numberedStem(base); ok != (want != "") || got != want && ok {
			t.Errorf("numberedStem(%q) = %q, %v; want %q", base, got, ok, want)
		}
	}
	for base, want := range map[string][2]string{"a.z01": {"a", "split"}, "a.zip": {"a", "whole"}, "a.z1": {}, "a.Zip": {}, ".zip": {}, "a.z0x": {}} {
		got, split, ok := zipStem(base)
		kind := map[bool]string{true: "split", false: "whole"}[split]
		if ok != (want[0] != "") || ok && (got != want[0] || kind != want[1]) {
			t.Errorf("zipStem(%q) = %q, %v, %v; want %v", base, got, split, ok, want)
		}
	}
	for base, want := range map[string][2]string{"a.part1.rar": {"a.part", "1"}, "a.part1.part07.rar": {"a.part1.part", "07"}, "a.part.rar": {}, "a1.rar": {}, "a.part1.zip": {}} {
		stem, digits, ok := partName(base)
		if ok != (want[0] != "") || ok && (stem != want[0] || digits != want[1]) {
			t.Errorf("partName(%q) = %q, %q, %v; want %v", base, stem, digits, ok, want)
		}
	}
	for base, want := range map[string]string{"a.rar": "a", "a.r00": "a", "a.z99": "a", ".rar": "", "a.q00": "-", "a.r0": "-", "a.r0x": "-"} {
		got, ok := oldName(base)
		if ok != (want != "-") || ok && got != want {
			t.Errorf("oldName(%q) = %q, %v; want %q", base, got, ok, want)
		}
	}
}
