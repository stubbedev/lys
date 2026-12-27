// SPDX-License-Identifier: LGPL-2.1-or-later

package msmpeg4_test

import (
	"bytes"
	"crypto/md5"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/media/third_party/ffmpeg/msmpeg4"
	"github.com/stubbedev/lys/lib/media/yuv"
)

// streamsEnv names a directory of more streams, AVI files of a video track
// alone beside the framemd5 that ffmpeg makes of each.
const streamsEnv = "LYS_MSMPEG4_STREAMS"

const (
	streamSuffix = ".avi"
	sumsSuffix   = ".framemd5"
)

type stream struct {
	tag           string
	config        []byte
	width, height int
	packets       [][]byte
}

// readStream reads the AVI file base names without its extension.
func readStream(t testing.TB, base string) stream {
	t.Helper()
	b, err := os.ReadFile(base + streamSuffix)
	if err != nil {
		t.Fatal(err)
	}
	var s stream
	s.walk(b)
	if s.tag == "" || len(s.packets) == 0 {
		t.Fatalf("%s: no video", base)
	}
	return s
}

// walk takes what a decoder needs from the chunks of an AVI file.
func (s *stream) walk(b []byte) {
	const (
		chunkHeader = 8
		listType    = 4
		infoSize    = 40
	)
	for len(b) >= chunkHeader {
		id, size := string(b[:4]), int(binary.LittleEndian.Uint32(b[4:]))
		b = b[chunkHeader:]
		data := b[:min(size, len(b))]
		b = b[min(size+size&1, len(b)):]
		switch id {
		case "RIFF", "LIST":
			s.walk(data[listType:])
		case "strf":
			s.width, s.height = int(binary.LittleEndian.Uint32(data[4:])), int(binary.LittleEndian.Uint32(data[8:]))
			s.tag, s.config = string(data[16:20]), data[infoSize:]
		case "00dc", "00db":
			s.packets = append(s.packets, data)
		}
	}
}

// readSums reads the sums ffmpeg made of a stream's pictures, by packet.
func readSums(t *testing.T, path string) map[int]string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sums := map[int]string{}
	for line := range strings.Lines(string(b)) {
		if strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, ",")
		at, err := strconv.Atoi(strings.TrimSpace(fields[2]))
		if err != nil {
			t.Fatal(err)
		}
		sums[at] = strings.TrimSpace(fields[len(fields)-1])
	}
	return sums
}

func pack(dst []byte, p *yuv.Picture) []byte {
	dst = dst[:0]
	for y := range p.Height {
		dst = append(dst, p.Y[y*p.StrideY:][:p.Width]...)
	}
	for _, c := range [][]uint8{p.Cb, p.Cr} {
		for y := range (p.Height + 1) / 2 {
			dst = append(dst, c[y*p.StrideC:][:(p.Width+1)/2]...)
		}
	}
	return dst
}

func sumOf(p *yuv.Picture) string {
	sum := md5.Sum(pack(nil, p))
	return hex.EncodeToString(sum[:])
}

// listed are the streams of a directory that have a framemd5 beside them,
// without their extensions.
func listed(t testing.TB, dir string) []string {
	t.Helper()
	lists, err := filepath.Glob(filepath.Join(dir, "*"+sumsSuffix))
	if err != nil {
		t.Fatal(err)
	}
	for i, list := range lists {
		lists[i] = strings.TrimSuffix(list, sumsSuffix)
	}
	return lists
}

func fixtures(t testing.TB) []string {
	t.Helper()
	bases := listed(t, "testdata")
	if len(bases) == 0 {
		t.Fatal("no streams in testdata")
	}
	return bases
}

// more are the streams of streamsEnv, if it is set.
func more(t testing.TB) []string {
	t.Helper()
	dir := os.Getenv(streamsEnv)
	if dir == "" {
		return nil
	}
	return listed(t, dir)
}

func open(t testing.TB, s stream) *msmpeg4.Decoder {
	t.Helper()
	d, err := msmpeg4.NewDecoder(s.tag, s.config, s.width, s.height)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// TestStreamsDecodeAsFFmpegDoes compares every picture. ffmpeg returns none
// for a packet that repeats the last, where the decoder returns that again.
func TestStreamsDecodeAsFFmpegDoes(t *testing.T) {
	for _, base := range slices.Concat(fixtures(t), more(t)) {
		t.Run(filepath.Base(base), func(t *testing.T) {
			s := readStream(t, base)
			want := readSums(t, base+sumsSuffix)
			if len(want) == 0 {
				t.Fatal("no sums")
			}
			d := open(t, s)
			var last []byte
			failed, repeated, differing := 0, 0, 0
			for i, b := range s.packets {
				pics, err := d.Decode(b, time.Duration(i))
				if err != nil {
					failed++
					t.Errorf("packet %d: %v", i, err)
				}
				for _, p := range pics {
					if p.PTS != time.Duration(i) || p.Width != s.width || p.Height != s.height {
						t.Fatalf("packet %d: a %dx%d picture at %d", i, p.Width, p.Height, p.PTS)
					}
					sum, ok := want[i]
					switch {
					case !ok:
						repeated++
						if !bytes.Equal(pack(nil, p), last) {
							t.Errorf("packet %d is no repetition", i)
						}
					case sum != sumOf(p):
						if differing++; differing == 1 {
							t.Errorf("packet %d of %d differs", i, len(s.packets))
						}
					}
					last = pack(last, p)
					delete(want, i)
				}
			}
			t.Logf("%s %dx%d: %d packets, %d failed, %d repeated, %d differing, %d pictures missing",
				s.tag, s.width, s.height, len(s.packets), failed, repeated, differing, len(want))
			if len(want) != 0 {
				t.Errorf("%d pictures missing", len(want))
			}
		})
	}
}
