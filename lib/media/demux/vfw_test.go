package demux_test

import (
	"bytes"
	"encoding/binary"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/internal/nal"
	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/media/demux/demuxtest"
	"github.com/stubbedev/lys/lib/media/lpcm"
	"github.com/stubbedev/lys/lib/testbuild"
)

const vfwFrame = 40 * time.Millisecond

// h264Clip is a fixture's H.264, its packets in decoding order with their
// places in display order.
type h264Clip struct {
	track   demux.Track
	packets []demux.Packet
	shown   []int
}

func readH264Clip(t *testing.T, name string) h264Clip {
	t.Helper()
	f := openFLVOrASF(t, fixture(t, name))
	i := slices.IndexFunc(f.Tracks(), func(tr demux.Track) bool { return tr.Codec == demux.H264 })
	if err := f.Select(i); err != nil {
		t.Fatal(err)
	}
	c := h264Clip{track: f.Tracks()[i], packets: packets(t, f)}
	for _, p := range c.packets {
		n := 0
		for _, q := range c.packets {
			if q.PTS < p.PTS {
				n++
			}
		}
		c.shown = append(c.shown, n)
	}
	if slices.IsSorted(c.shown) {
		t.Fatalf("%s has no B-frame", name)
	}
	return c
}

// sets are the parameter sets of c's avcC record.
func (c h264Clip) sets() (units [][]byte) {
	b := c.track.Config[5:]
	for range 2 {
		n := int(b[0] & 0x1f)
		b = b[1:]
		for range n {
			size := int(binary.BigEndian.Uint16(b))
			units = append(units, b[2:2+size])
			b = b[2+size:]
		}
	}
	return units
}

// video is c as Video for Windows stores it: start codes for the lengths,
// and the parameter sets in each keyframe, or where inConfig is set before
// the packets.
func (c h264Clip) video(inConfig bool) (v demuxtest.Video, keyframes []bool) {
	v = demuxtest.Video{Codec: "H264", Width: c.track.Width, Height: c.track.Height, Duration: 1, Timescale: uint32(time.Second / vfwFrame)}
	sets := c.sets()
	if inConfig {
		v.Extensions = nal.AnnexB(sets...)
	}
	for _, p := range c.packets {
		var units [][]byte
		if p.Key && !inConfig {
			units = append(units, sets...)
		}
		for b := p.Data; len(b) > 0; {
			size := 4 + int(binary.BigEndian.Uint32(b))
			units = append(units, b[4:size])
			b = b[size:]
		}
		v.Frames = append(v.Frames, nal.AnnexB(units...))
		keyframes = append(keyframes, p.Key)
	}
	return v, keyframes
}

func (c h264Clip) avcC() (v demuxtest.Video, keyframes []bool) {
	v, keyframes = c.video(true)
	v.Codec, v.Extensions, v.Frames = "avc1", c.track.Config, nil
	for _, p := range c.packets {
		v.Frames = append(v.Frames, p.Data)
	}
	return v, keyframes
}

func (c h264Clip) files() map[string][]byte {
	inBand, keys := c.video(false)
	inConfig, _ := c.video(true)
	lengths, _ := c.avcC()
	sound := &demuxtest.Sound{Coding: lpcm.S16LE, Rate: demuxtest.ToneRate, Channels: 1, Samples: demuxtest.Tone()[:4000]}
	return map[string][]byte{
		"AVI":                              demuxtest.AVI(inBand, demuxtest.AVIOptions{Keyframes: keys}),
		"AVI with sound":                   demuxtest.AVI(inBand, demuxtest.AVIOptions{Keyframes: keys, Sound: sound}),
		"AVI without an index":             demuxtest.AVI(inBand, demuxtest.AVIOptions{Sound: sound}),
		"AVI with sets in its format":      demuxtest.AVI(inConfig, demuxtest.AVIOptions{Keyframes: keys}),
		"AVI with lengths":                 demuxtest.AVI(lengths, demuxtest.AVIOptions{Keyframes: keys}),
		"Matroska":                         demuxtest.VFWMKV(inBand, keys),
		"Matroska with sets in its format": demuxtest.VFWMKV(inConfig, keys),
	}
}

// H.264 of AVI and of Matroska's VFW tracks, stored in decoding order,
// has the packets of a container with presentation times, at those times,
// and a seek to any time lands on the last keyframe presented by then.
func TestH264StoredInDecodingOrderPresentsInOrder(t *testing.T) {
	c := readH264Clip(t, "flv-h264-aac.flv")
	for name, b := range c.files() {
		t.Run(name, func(t *testing.T) {
			f := open(t, b, name)
			tr := f.Tracks()[0]
			if tr.Codec != demux.H264 || tr.Width != c.track.Width || tr.Height != c.track.Height || !bytes.Equal(tr.Config, c.track.Config) {
				t.Fatalf("track %+v, want %+v", tr, c.track)
			}
			check := func(what string, first int) {
				t.Helper()
				i := first
				for _, p := range packets(t, f) {
					if p.Track != 0 {
						continue
					}
					want := c.packets[i]
					if at := time.Duration(c.shown[i]) * vfwFrame; p.PTS != at || p.Key != want.Key || !bytes.HasSuffix(p.Data, want.Data) {
						t.Errorf("%s: packet %d at %v, key %v, %d bytes; want %v, %v, %d", what, i, p.PTS, p.Key, len(p.Data), at, want.Key, len(want.Data))
					}
					i++
				}
				if i != len(c.packets) {
					t.Errorf("%s: %d packets, want %d", what, i-first, len(c.packets)-first)
				}
			}
			check("from the start", 0)
			for at := -vfwFrame; at < time.Duration(len(c.packets)+2)*vfwFrame; at += vfwFrame / 2 {
				key := 0
				for i, p := range c.packets {
					if p.Key && time.Duration(c.shown[i])*vfwFrame <= at {
						key = i
					}
				}
				if err := f.Seek(at); err != nil {
					t.Fatal(err)
				}
				check("after a seek to "+at.String(), key)
			}
		})
	}
}

// A picture is shown on through the empty chunks after it, those stored
// after another in decoding order too.
func TestAPictureLastsThroughTheEmptyChunksAfterIt(t *testing.T) {
	const tick = 10 * time.Millisecond
	c := readH264Clip(t, "flv-h264-aac.flv")
	h264, keys := c.video(false)
	mjpeg := demuxtest.Video{Codec: "MJPG", Width: 32, Height: 16, Frames: aviFrames(len(keys))}
	for _, v := range []demuxtest.Video{h264, mjpeg} {
		var frames [][]byte
		for _, f := range v.Frames {
			frames = append(frames, f, nil, nil, nil)
		}
		v.Frames, v.Duration, v.Timescale = frames, 1, uint32(time.Second/tick)
		got := packets(t, open(t, demuxtest.AVI(v, demuxtest.AVIOptions{}), v.Codec))
		if len(got) != len(keys) {
			t.Fatalf("%s: %d packets, want %d", v.Codec, len(got), len(keys))
		}
		for i, p := range got {
			at := time.Duration(i) * 4 * tick
			if v.Codec == h264.Codec {
				at = time.Duration(c.shown[i]) * 4 * tick
			}
			if p.PTS != at || p.Duration != 4*tick {
				t.Errorf("%s: packet %d at %v for %v, want %v for %v", v.Codec, i, p.PTS, p.Duration, at, 4*tick)
			}
		}
	}
}

// Leading pictures follow their keyframe in the file and present before
// it, so a seek to a time among them starts at the keyframe before.
func TestASeekAmongLeadingPicturesStartsAKeyframeEarlier(t *testing.T) {
	c := readH264Clip(t, "open-gop.m2ts")
	v, keys := c.video(false)
	for name, b := range map[string][]byte{"AVI": demuxtest.AVI(v, demuxtest.AVIOptions{Keyframes: keys}), "Matroska": demuxtest.VFWMKV(v, keys)} {
		f := open(t, b, name)
		leading := false
		for i := range c.packets {
			at := time.Duration(c.shown[i]) * vfwFrame
			key := 0
			for k, p := range c.packets {
				if p.Key && c.shown[k] <= c.shown[i] {
					key = k
				}
			}
			leading = leading || slices.Contains(keys[key+1:i+1], true)
			if err := f.Seek(at); err != nil {
				t.Fatal(err)
			}
			p, err := f.ReadPacket()
			if err != nil {
				t.Fatal(err)
			}
			if want := time.Duration(c.shown[key]) * vfwFrame; p.PTS != want || !p.Key {
				t.Errorf("%s: a seek to %v lands at %v, key %v, want %v", name, at, p.PTS, p.Key, want)
			}
		}
		if !leading {
			t.Error("the clip has no leading picture")
		}
	}
}

// H.264 no parameter set comes with is named, and the sound plays.
func TestH264WithoutParameterSetsIsNamed(t *testing.T) {
	v := demuxtest.Video{Codec: "H264", Width: 32, Height: 16, Frames: aviFrames(3), Duration: 1, Timescale: 10}
	sound := &demuxtest.Sound{Coding: lpcm.S16LE, Rate: demuxtest.ToneRate, Channels: 1, Samples: demuxtest.Tone()[:400]}
	f := open(t, demuxtest.AVI(v, demuxtest.AVIOptions{Sound: sound}), "bare")
	tr := f.Tracks()
	if tr[0].Codec != demux.Unknown || tr[0].CodecName != "H.264 without parameter sets" || tr[1].Codec != demux.PCM {
		t.Errorf("tracks %+v", tr)
	}
	if n := len(packets(t, f)); n != 6 {
		t.Errorf("%d packets, want 6", n)
	}
}

func TestH264StoredInDecodingOrderReadsWithoutAllocating(t *testing.T) {
	c := readH264Clip(t, "flv-h264-aac.flv")
	v, keys := c.video(false)
	f := open(t, demuxtest.AVI(v, demuxtest.AVIOptions{Keyframes: keys}), "a.avi")
	read := func() {
		if err := f.Seek(0); err != nil {
			t.Fatal(err)
		}
		for range c.packets {
			if _, err := f.ReadPacket(); err != nil {
				t.Fatal(err)
			}
		}
	}
	read()
	if n := testbuild.AllocsPerRun(10, read); n > 0 {
		t.Errorf("%v allocations for %d packets", n, len(c.packets))
	}
}
