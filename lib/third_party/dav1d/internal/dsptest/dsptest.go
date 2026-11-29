// Package dsptest checks the dav1d DSP ports against golden vectors from
// dav1d's C. A C harness (testdata/README) seeds an Rng per case, generates
// the kernel's inputs from it, runs dav1d's C kernel and records the case's
// parameters, its seed and the Hash of its inputs and of its outputs, one
// line per case in a gzipped text file. A Go test regenerates the same
// inputs from the seed, checks their hash against the recorded one (a
// mismatch there is a bug in the test's generator, not in the kernel), runs
// the Go kernel and compares the output hash.
//
// It is imported by tests only.
package dsptest

import (
	"bufio"
	"compress/gzip"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
)

// Rng is splitmix64, seeded as the harness's rng_new seeds it.
type Rng struct{ s uint64 }

// NewRng returns the generator the harness starts a case with.
func NewRng(seed uint64) Rng {
	return Rng{seed*0x9E3779B97F4A7C15 ^ 0xD1B54A32D192ED03}
}

// Next is rng_next.
func (r *Rng) Next() uint64 {
	r.s += 0x9E3779B97F4A7C15
	z := r.s
	z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
	z = (z ^ (z >> 27)) * 0x94D049BB133111EB
	return z ^ (z >> 31)
}

// Intn is rng_int: Next modulo n, for n > 0.
func (r *Rng) Intn(n int) int {
	return int(r.Next() % uint64(n))
}

// Hash is 64-bit FNV-1a over the bytes the harness feeds it.
type Hash uint64

// NewHash is hash_new.
func NewHash() Hash { return 0xcbf29ce484222325 }

// Byte is hash_byte.
func (h *Hash) Byte(b uint8) {
	*h = (*h ^ Hash(b)) * 0x100000001b3
}

// U16 is hash_u16: v's low and high byte. Pixels of every bitdepth are
// hashed this way.
func (h *Hash) U16(v uint16) {
	h.Byte(uint8(v))
	h.Byte(uint8(v >> 8))
}

// I32 is hash_i32: v's four bytes, least significant first.
func (h *Hash) I32(v int32) {
	u := uint32(v)
	for i := range 4 {
		h.Byte(uint8(u >> (8 * i)))
	}
}

// Pixels hashes each of p with U16.
func Pixels[P uint8 | uint16](h *Hash, p []P) {
	for _, v := range p {
		h.U16(uint16(v))
	}
}

// Fold is the 32-bit digest the fixtures record: fold().
func (h Hash) Fold() uint32 {
	return uint32(h ^ h>>32)
}

// Line is one case of a golden vector file: its whitespace-separated fields
// and where it is, for failure messages.
type Line struct {
	Fields []string
	Where  string
}

// Int parses field i as a decimal integer.
func (l Line) Int(t testing.TB, i int) int {
	t.Helper()
	v, err := strconv.ParseInt(l.field(t, i), 10, 64)
	if err != nil {
		t.Fatalf("%s: field %d: %v", l.Where, i, err)
	}
	return int(v)
}

// Uint64 parses field i as a decimal uint64, as seeds are written.
func (l Line) Uint64(t testing.TB, i int) uint64 {
	t.Helper()
	v, err := strconv.ParseUint(l.field(t, i), 10, 64)
	if err != nil {
		t.Fatalf("%s: field %d: %v", l.Where, i, err)
	}
	return v
}

// Hex32 parses field i as the hexadecimal digest of a Hash.
func (l Line) Hex32(t testing.TB, i int) uint32 {
	t.Helper()
	v, err := strconv.ParseUint(l.field(t, i), 16, 32)
	if err != nil {
		t.Fatalf("%s: field %d: %v", l.Where, i, err)
	}
	return uint32(v)
}

func (l Line) field(t testing.TB, i int) string {
	t.Helper()
	if i >= len(l.Fields) {
		t.Fatalf("%s: has %d fields, want more than %d", l.Where, len(l.Fields), i)
	}
	return l.Fields[i]
}

// Check compares a case's input and output hashes with the ones recorded in
// fields inField and inField+1, naming the case on a mismatch.
func (l Line) Check(t testing.TB, inField int, in, out Hash) {
	t.Helper()
	wantIn, wantOut := l.Hex32(t, inField), l.Hex32(t, inField+1)
	if in.Fold() != wantIn {
		t.Fatalf("%s: %s: the test generated other inputs than the harness (hash %08x, want %08x)",
			l.Where, strings.Join(l.Fields[:inField], " "), in.Fold(), wantIn)
	}
	if out.Fold() != wantOut {
		t.Errorf("%s: %s: output hash %08x, dav1d's C gives %08x",
			l.Where, strings.Join(l.Fields[:inField], " "), out.Fold(), wantOut)
	}
}

// Lines reads the gzipped golden vector file at path, which must hold at
// least one case.
func Lines(t testing.TB, path string) []Line {
	t.Helper()
	lines, err := readLines(path)
	if err != nil {
		t.Fatal(err)
	}
	return lines
}

func readLines(path string) ([]Line, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("read golden vectors: %w", err)
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		return nil, fmt.Errorf("read golden vectors %s: %w", path, err)
	}
	var lines []Line
	sc := bufio.NewScanner(zr)
	for n := 1; sc.Scan(); n++ {
		lines = append(lines, Line{
			Fields: strings.Fields(sc.Text()),
			Where:  fmt.Sprintf("%s:%d", path, n),
		})
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("read golden vectors %s: %w", path, err)
	}
	if len(lines) == 0 {
		return nil, fmt.Errorf("golden vectors %s hold no case", path)
	}
	return lines, nil
}
