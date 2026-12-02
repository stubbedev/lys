package dsptest

import (
	"bytes"
	"compress/gzip"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestRngMatchesTheHarness(t *testing.T) {
	r := NewRng(1)
	for i, want := range []uint64{2208346188470886325, 12895639517224068341, 8672369133767061117} {
		if got := r.Next(); got != want {
			t.Fatalf("Next %d = %d, the harness gives %d", i, got, want)
		}
	}
	r = NewRng(34359738368)
	if a, b := r.Intn(7), r.Intn(1000); a != 2 || b != 477 {
		t.Fatalf("Intn = %d, %d, the harness gives 2, 477", a, b)
	}
}

func TestHashMatchesTheHarness(t *testing.T) {
	h := NewHash()
	h.U16(0x3ff)
	h.I32(-5)
	h.Byte(0x61)
	if h != 0x9bac8806b3369bba || h.Fold() != 0x289a13bc {
		t.Fatalf("hash = %016x (fold %08x), the harness gives 9bac8806b3369bba (289a13bc)", uint64(h), h.Fold())
	}
}

func writeGzip(t *testing.T, text string) string {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write([]byte(text)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "v.txt.gz")
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLinesParsesCases(t *testing.T) {
	lines := Lines(t, writeGzip(t, "itx 8 18446744073709551615 0000abcd ffffffff\n\nx\n"))
	if len(lines) != 3 {
		t.Fatalf("got %d lines, want 3", len(lines))
	}
	l := lines[0]
	if l.Int(t, 1) != 8 || l.Uint64(t, 2) != 1<<64-1 || l.Hex32(t, 3) != 0xabcd || l.Hex32(t, 4) != 0xffffffff {
		t.Fatalf("fields parsed wrong: %q", l.Fields)
	}
	if !strings.HasSuffix(l.Where, "v.txt.gz:1") {
		t.Fatalf("Where = %q, want the file and line 1", l.Where)
	}
}

func TestReadLinesRejectsBadFiles(t *testing.T) {
	if _, err := readLines(filepath.Join(t.TempDir(), "missing.txt.gz")); err == nil {
		t.Fatal("a missing file read without error")
	}
	if _, err := readLines(writeGzip(t, "")); err == nil || !strings.Contains(err.Error(), "no case") {
		t.Fatalf("an empty file gave %v, want a no-case error", err)
	}
	plain := filepath.Join(t.TempDir(), "plain.txt.gz")
	if err := os.WriteFile(plain, []byte("not gzip"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readLines(plain); err == nil {
		t.Fatal("a file that is not gzip read without error")
	}
}

type recorder struct {
	testing.TB
	errs, fatals []string
}

func (r *recorder) Helper() {}

func (r *recorder) Errorf(format string, args ...any) {
	r.errs = append(r.errs, format)
}

func (r *recorder) Fatalf(format string, args ...any) {
	r.fatals = append(r.fatals, format)
}

func TestIntHoldsEveryIntAndRefusesOnePast(t *testing.T) {
	maxInt := strconv.Itoa(math.MaxInt)
	minInt := strconv.Itoa(math.MinInt)
	l := Line{Fields: []string{"k", maxInt, minInt, maxInt + "0", "x"}, Where: "f:1"}
	if got := l.Int(t, 1); got != math.MaxInt {
		t.Fatalf("Int(%s) = %d", maxInt, got)
	}
	if got := l.Int(t, 2); got != math.MinInt {
		t.Fatalf("Int(%s) = %d", minInt, got)
	}
	for _, i := range []int{3, 4} {
		r := &recorder{TB: t}
		l.Int(r, i)
		if len(r.fatals) != 1 {
			t.Fatalf("Int(%q) gave fatals %v, want one", l.Fields[i], r.fatals)
		}
	}
}

func TestCheckNamesTheFailure(t *testing.T) {
	in, out := NewHash(), NewHash()
	out.Byte(1)
	l := Line{Fields: []string{"k", "1", "", ""}, Where: "f:1"}
	l.Fields[2] = hex32(in.Fold())
	l.Fields[3] = hex32(out.Fold())

	r := &recorder{TB: t}
	l.Check(r, 2, in, out)
	if len(r.errs)+len(r.fatals) != 0 {
		t.Fatalf("matching hashes failed: %v %v", r.errs, r.fatals)
	}
	l.Check(r, 2, in, in)
	if len(r.errs) != 1 || !strings.Contains(r.errs[0], "dav1d's C gives") {
		t.Fatalf("an output mismatch gave %v, want one error", r.errs)
	}
	l.Check(r, 2, out, out)
	if len(r.fatals) != 1 || !strings.Contains(r.fatals[0], "other inputs") {
		t.Fatalf("an input mismatch gave %v, want a fatal", r.fatals)
	}
}

func hex32(v uint32) string {
	const digits = "0123456789abcdef"
	b := make([]byte, 8)
	for i := range b {
		b[7-i] = digits[v>>(4*i)&0xf]
	}
	return string(b)
}
