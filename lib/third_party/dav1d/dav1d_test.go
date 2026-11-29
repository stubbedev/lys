package dav1d

import (
	"bytes"
	"crypto/md5"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// md5Of hashes pictures as dav1d's md5 muxer does: each plane's rows,
// little-endian 16-bit samples above 8 bits.
func md5Sum(pics []*Picture) string {
	h := md5.New()
	var row []byte
	for _, p := range pics {
		n := 1
		if p.Layout != I400 {
			n = 3
		}
		for pl := range n {
			w, ht := p.Width, p.Height
			if pl > 0 {
				ssHor := p.Layout != I444
				ssVer := p.Layout == I420
				if ssHor {
					w = (w + 1) >> 1
				}
				if ssVer {
					ht = (ht + 1) >> 1
				}
			}
			for y := range ht {
				src := p.Planes[pl][y*p.Stride[pl] : y*p.Stride[pl]+w]
				row = row[:0]
				for _, v := range src {
					if p.BitDepth > 8 {
						row = binary.LittleEndian.AppendUint16(row, v)
					} else {
						row = append(row, byte(v))
					}
				}
				h.Write(row)
			}
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

// temporalUnits splits a low-overhead stream at its temporal delimiters.
func temporalUnits(t *testing.T, data []byte) [][]byte {
	var units [][]byte
	start := -1
	for i := 0; i < len(data); {
		hdr := data[i]
		typ := (hdr >> 3) & 15
		ext := hdr&4 != 0
		j := i + 1
		if ext {
			j++
		}
		if hdr&2 == 0 {
			t.Fatalf("OBU at %d has no length field", i)
		}
		n, k := 0, 0
		for {
			b := data[j]
			j++
			n |= int(b&0x7f) << (7 * k)
			k++
			if b&0x80 == 0 {
				break
			}
		}
		if typ == 2 {
			if start >= 0 {
				units = append(units, data[start:i])
			}
			start = i
		}
		i = j + n
	}
	if start >= 0 {
		units = append(units, data[start:])
	}
	if len(units) == 0 {
		units = append(units, data)
	}
	return units
}

// ivfFrames splits an IVF file into its frames, one temporal unit each.
func ivfFrames(t *testing.T, data []byte) [][]byte {
	if len(data) < 32 || string(data[:4]) != "DKIF" {
		t.Fatal("not an IVF file")
	}
	var units [][]byte
	for i := int(binary.LittleEndian.Uint16(data[6:])); i+12 <= len(data); {
		n := int(binary.LittleEndian.Uint32(data[i:]))
		units = append(units, data[i+12:i+12+n])
		i += 12 + n
	}
	return units
}

type fixture struct {
	name     string
	md5      string
	settings Settings
	desc     string
}

func readFixtures(t *testing.T, list string) []fixture {
	b, err := os.ReadFile(filepath.Join("testdata", list))
	if err != nil {
		t.Fatal(err)
	}
	var fs []fixture
	for _, line := range bytes.Split(bytes.TrimSpace(b), []byte("\n")) {
		f := bytes.Fields(line)
		if len(f) < 2 {
			t.Fatalf("bad %s line %q", list, line)
		}
		fx := fixture{name: string(f[1]), md5: string(f[0]), settings: Settings{AllLayers: true}, desc: string(f[1])}
		for _, kv := range f[2:] {
			k, v, _ := bytes.Cut(kv, []byte("="))
			n, err := strconv.Atoi(string(v))
			if err != nil {
				t.Fatalf("bad setting %q in %s", kv, list)
			}
			switch string(k) {
			case "oppoint":
				fx.settings.OperatingPoint = n
			case "alllayers":
				fx.settings.AllLayers = n != 0
			default:
				t.Fatalf("unknown setting %q in %s", k, list)
			}
			fx.desc += "/" + string(kv)
		}
		fs = append(fs, fx)
	}
	return fs
}

func decodeAll(t *testing.T, data []byte) []*Picture {
	return decodeWith(t, data, Settings{AllLayers: true}, false)
}

func decodeWith(t *testing.T, data []byte, s Settings, ivf bool) []*Picture {
	d := NewDecoder(s)
	units := ivfFrames
	if !ivf {
		units = temporalUnits
	}
	var pics []*Picture
	for _, tu := range units(t, data) {
		p, err := d.Decode(tu)
		for ; p != nil && err == nil; p, err = d.Next() {
			pics = append(pics, p)
		}
		if err != nil {
			t.Fatalf("picture %d: %v", len(pics), err)
		}
	}
	return pics
}

// isRaceFixture reports the streams the race detector decodes, which between
// them take every path that runs concurrently: tile columns in parallel,
// and the pipelined deblocking, CDEF, superres and loop restoration at 8
// and 16 bits. The plain run decodes every stream.
func isRaceFixture(name string) bool {
	switch name {
	case "tiles8.obu", "superres8.obu", "inter8.obu", "intra10.obu":
		return true
	}
	return false
}

// checkFixture decodes a stream on one goroutine and on four, and holds
// both to dav1d's md5; under the race detector only on four.
func checkFixture(t *testing.T, dir string, fx fixture) {
	data, err := os.ReadFile(filepath.Join(dir, fx.name))
	if err != nil {
		t.Fatal(err)
	}
	threadCounts := []int{1, 4}
	if raceEnabled {
		threadCounts = threadCounts[1:]
	}
	for _, threads := range threadCounts {
		s := fx.settings
		s.Threads = threads
		pics := decodeWith(t, data, s, strings.HasSuffix(fx.name, ".ivf"))
		if len(pics) == 0 {
			t.Fatal("no pictures")
		}
		if got := md5Sum(pics); got != fx.md5 {
			t.Errorf("%d threads: md5 of %d pictures is %s, dav1d gives %s", threads, len(pics), got, fx.md5)
		}
		for _, p := range pics {
			p.Release()
		}
	}
}

func TestBitExactWithDav1d(t *testing.T) {
	for _, fx := range readFixtures(t, "md5.txt") {
		t.Run(fx.desc, func(t *testing.T) {
			if raceEnabled && !isRaceFixture(fx.name) {
				t.Skip("not one of the race fixtures")
			}
			checkFixture(t, "testdata", fx)
		})
	}
}

// TestAOMVectors holds AOMedia's test vectors, the ones libaom's test suite
// decodes, to dav1d's output. The small ones are in testdata/aom; the
// others are read from the directory LYS_DAV1D_AOM_VECTORS names.
func TestAOMVectors(t *testing.T) {
	if raceEnabled {
		t.Skip("the race fixtures of TestBitExactWithDav1d take every concurrent path")
	}
	ext := os.Getenv("LYS_DAV1D_AOM_VECTORS")
	for _, fx := range readFixtures(t, "aom.txt") {
		t.Run(fx.desc, func(t *testing.T) {
			dir := filepath.Join("testdata", "aom")
			if _, err := os.Stat(filepath.Join(dir, fx.name)); err != nil {
				if ext == "" {
					t.Skipf("%s is not committed: set LYS_DAV1D_AOM_VECTORS to a directory holding it, from https://storage.googleapis.com/aom-test-data/%s", fx.name, fx.name)
				}
				dir = ext
			}
			checkFixture(t, dir, fx)
		})
	}
}
