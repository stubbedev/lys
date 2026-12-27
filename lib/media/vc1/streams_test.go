package vc1_test

import (
	"bufio"
	"crypto/md5"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/media/vc1"
	"github.com/stubbedev/lys/lib/media/yuv"
)

// streamsEnv names a directory of streams, each a sequence layer file of
// Annex L (.rcv) or an elementary stream (.vc1) beside the framemd5 that
// ffmpeg makes of it.
const streamsEnv = "LYS_VC1_STREAMS"

const (
	sumsSuffix       = ".framemd5"
	sequenceSuffix   = ".rcv"
	elementarySuffix = ".vc1"
)

type packet struct {
	data []byte
	pts  time.Duration
}

type stream struct {
	fourcc        string
	config        []byte
	width, height int
	packets       []packet
}

func readRCV(t testing.TB, b []byte) stream {
	t.Helper()
	const header = 36
	if len(b) < header {
		t.Fatalf("a file of %d bytes", len(b))
	}
	u32 := func(at int) uint32 { return binary.LittleEndian.Uint32(b[at:]) }
	n := int(u32(4))
	s := stream{fourcc: "WMV3", config: b[8:][:n], height: int(u32(8 + n)), width: int(u32(12 + n))}
	if b[8] == 0xc0 {
		s.fourcc, s.config = "WVC1", nil
	}
	for b = b[header-4+n:]; len(b) >= 8; {
		n := int(u32(0) & 0xffffff)
		pts := time.Duration(u32(4)) * time.Millisecond
		b = b[8:]
		n = min(n, len(b))
		s.packets = append(s.packets, packet{b[:n], pts})
		b = b[n:]
	}
	return s
}

// readElementary cuts an elementary stream before each frame and the
// headers in front of it.
func readElementary(b []byte) stream {
	s := stream{fourcc: "WVC1"}
	from, framed := 0, false
	for i := 0; i+3 < len(b); i++ {
		if b[i] != 0 || b[i+1] != 0 || b[i+2] != 1 {
			continue
		}
		if k := b[i+3]; k == 0x0d || k == 0x0e || k == 0x0f {
			if framed {
				s.packets = append(s.packets, packet{data: b[from:i]})
				from = i
			}
			framed = k == 0x0d
		}
		i += 3
	}
	s.packets = append(s.packets, packet{data: b[from:]})
	return s
}

// readStream reads the stream base names without its extension.
func readStream(t testing.TB, base string) stream {
	t.Helper()
	b, err := os.ReadFile(base + sequenceSuffix)
	if err == nil {
		return readRCV(t, b)
	}
	if b, err = os.ReadFile(base + elementarySuffix); err != nil {
		t.Fatal(err)
	}
	return readElementary(b)
}

func readSums(t *testing.T, path string) []string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var sums []string
	for sc := bufio.NewScanner(f); sc.Scan(); {
		if line := sc.Text(); !strings.HasPrefix(line, "#") {
			fields := strings.Split(line, ",")
			sums = append(sums, strings.TrimSpace(fields[len(fields)-1]))
		}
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

func TestStreamsDecodeAsFFmpegDoes(t *testing.T) {
	streams := fixtures(t)
	if dir := os.Getenv(streamsEnv); dir != "" {
		streams = append(streams, listed(t, dir)...)
	}
	for _, base := range streams {
		t.Run(filepath.Base(base), func(t *testing.T) {
			s := readStream(t, base)
			want := readSums(t, base+sumsSuffix)
			d, err := vc1.NewDecoder(s.fourcc, s.config, s.width, s.height)
			if errors.Is(err, errors.ErrUnsupported) {
				t.Skip(err)
			}
			if err != nil {
				t.Fatal(err)
			}
			d.FollowFFmpeg()
			var buf []byte
			var got []string
			take := func(pics []*yuv.Picture) {
				for _, p := range pics {
					buf = pack(buf, p)
					sum := md5.Sum(buf)
					got = append(got, hex.EncodeToString(sum[:]))
				}
			}
			for i, pkt := range s.packets {
				pics, err := d.Decode(pkt.data, pkt.pts)
				if err != nil {
					t.Errorf("packet %d: %v", i, err)
				}
				take(pics)
			}
			take(d.Flush())
			if len(got) != len(want) {
				t.Errorf("%d pictures, want %d", len(got), len(want))
			}
			for i := range min(len(got), len(want)) {
				if got[i] != want[i] {
					t.Fatalf("picture %d of %d differs", i, len(want))
				}
			}
		})
	}
}
