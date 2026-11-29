package dav1d

import (
	"bytes"
	"crypto/md5"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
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

type fixture struct {
	name string
	md5  string
}

func readFixtures(t *testing.T) []fixture {
	b, err := os.ReadFile(filepath.Join("testdata", "md5.txt"))
	if err != nil {
		t.Fatal(err)
	}
	var fs []fixture
	for _, line := range bytes.Split(bytes.TrimSpace(b), []byte("\n")) {
		f := bytes.Fields(line)
		if len(f) != 2 {
			t.Fatalf("bad md5.txt line %q", line)
		}
		fs = append(fs, fixture{name: string(f[1]), md5: string(f[0])})
	}
	return fs
}

func decodeAll(t *testing.T, data []byte) []*Picture {
	d := NewDecoder(Settings{AllLayers: true})
	var pics []*Picture
	for _, tu := range temporalUnits(t, data) {
		p, err := d.Decode(tu)
		for ; p != nil && err == nil; p, err = d.Next() {
			pics = append(pics, p)
		}
		if err != nil {
			t.Fatalf("frame %d: %v", len(pics), err)
		}
	}
	return pics
}

func TestBitExactWithDav1d(t *testing.T) {
	for _, fx := range readFixtures(t) {
		t.Run(fx.name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("testdata", fx.name))
			if err != nil {
				t.Fatal(err)
			}
			pics := decodeAll(t, data)
			if len(pics) == 0 {
				t.Fatal("no pictures")
			}
			if got := md5Sum(pics); got != fx.md5 {
				t.Errorf("md5 of %d pictures is %s, dav1d gives %s", len(pics), got, fx.md5)
			}
			for _, p := range pics {
				p.Release()
			}
		})
	}
}
