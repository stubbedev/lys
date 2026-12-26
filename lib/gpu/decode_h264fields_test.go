package gpu

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/internal/nal"
	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/third_party/vk"
)

// x264Interlaced is ffmpeg's arguments for x264 coding the test pattern
// interlaced, two of its frames a frame's fields in the order first
// says, with args: frames whose macroblock pairs are each coded as
// frame or field macroblocks (MBAFF), which is the interlaced coding
// x264 has.
func x264Interlaced(first FieldOrder, args ...string) []string {
	scan := "interlace=scan=tff"
	if first == BottomFieldFirst {
		scan = "interlace=scan=bff"
	}
	return append([]string{"-vf", scan, "-c:v", "libx264", "-flags", "+ilme+ildct"}, args...)
}

// Frames x264 codes interlaced, their macroblock pairs frame or field
// macroblocks, decode bit for bit as ffmpeg decodes them, the fields
// woven as they are coded: with B-frames and CABAC, bottom field first,
// CAVLC, more reference frames than a field picture could name on the
// device, and sizes that crop. A device that decodes a size otherwise
// than H.264 does refuses its first packet instead.
func TestDecodeH264MBAFFMatchesFFmpeg(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		w, h int
		args []string
	}{
		{"B-frames, CABAC", 192, 128, x264Interlaced(TopFieldFirst, "-bf", "2", "-x264-params", "keyint=12")},
		{"bottom field first", 192, 128, x264Interlaced(BottomFieldFirst, "-bf", "2", "-x264-params", "keyint=12")},
		{"CAVLC, Main", 192, 128, x264Interlaced(TopFieldFirst, "-profile:v", "main", "-coder", "0", "-bf", "1", "-x264-params", "keyint=12")},
		{"12 reference frames", 192, 128, x264Interlaced(TopFieldFirst, "-bf", "0", "-refs", "12", "-x264-params", "keyint=50")},
		{"cropped 270x152", 270, 152, x264Interlaced(TopFieldFirst, "-bf", "2", "-x264-params", "keyint=12")},
		{"cropped 270x120", 270, 120, x264Interlaced(TopFieldFirst, "-bf", "2", "-x264-params", "keyint=12")},
		{"cropped 286x152", 286, 152, x264Interlaced(TopFieldFirst, "-bf", "2", "-x264-params", "keyint=12")},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			d := decodingDevice(t, demux.H264)
			cl := ffmpegClip(t, "a.mp4", c.w, c.h, 2, c.args...)
			track, pkts := packets(t, cl.path)
			v, err := d.NewVideoDecoder(track)
			if err != nil {
				t.Fatal(err)
			}
			defer v.Close()
			if !d.decode.decodesMBAFF((c.w+15)/16, (c.h+31)/32*2) {
				if err := v.Decode(pkts[0]); !errors.Is(err, ErrNoVideoDecoder) || !strings.Contains(err.Error(), "MBAFF") {
					t.Fatalf("the first packet: %v, want ErrNoVideoDecoder naming MBAFF", err)
				}
				return
			}
			checkFrames(t, cl, decodeAll(t, v, pkts), 0)
			if sps := v.codec.(*h264Decoder).active; sps.FrameMbsOnly || !sps.MbAdaptiveFrameField {
				t.Errorf("x264 coded frames only: %v, macroblock-adaptive frames: %v; want the latter", sps.FrameMbsOnly, sps.MbAdaptiveFrameField)
			}
		})
	}
}

// RADV decodes MBAFF at every size but the ones an RX 9070 gets wrong,
// each here measured on one against ffmpeg's software decoder; other
// drivers decode it at them all.
func TestDecodesMBAFFAtTheSizesTheDeviceGetsRight(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		w, h int
		radv bool
	}{
		{272, 128, true},
		{272, 160, false},
		{272, 512, false},
		{80, 320, true},
		{80, 352, false},
		{208, 192, true},
		{208, 224, false},
		{400, 96, false},
		{240, 512, true},
		{256, 512, true},
		{288, 512, true},
		{304, 512, true},
		{144, 512, true},
		{336, 512, true},
		{720, 576, true},
		{1920, 1088, true},
	} {
		for driver, want := range map[vk.DriverId]bool{vk.DriverIdMesaRadv: c.radv, vk.DriverIdIntelOpenSourceMesa: true} {
			q := decodeQueue{driver: driver}
			if got := q.decodesMBAFF(c.w/16, c.h/16); got != want {
				t.Errorf("driver %d at %dx%d: decodes MBAFF %v, want %v", driver, c.w, c.h, got, want)
			}
		}
	}
}

// The sizes of the streams of fields: the frames', and a field's, which
// the streams they are cut of are coded at.
const (
	fieldsW, fieldsH = 192, 128
	fieldH           = fieldsH / 2
)

// pFields is a stream of P pictures at a field's size, its picture
// order counts following frame_num, with refs reference frames.
func pFields(t *testing.T, secs float64, refs int) *h264Source {
	t.Helper()
	return x264Source(t, fieldsW, fieldH, secs, "-bf", "0", "-refs", strconv.Itoa(refs), "-x264-params", "keyint=250")
}

// unmarkShort is the memory management control operation by which a
// field of picture number curr marks the short-term field of picture
// number picNum unused, each worked out as 8.2.4.1 does for the field
// that codes the operation: twice the frame's FrameNumWrap, plus one
// for a field of its own parity.
func unmarkShort(curr, picNum uint32) nal.H264MMCO {
	return nal.H264MMCO{Op: 1, DifferenceOfPicNumsMinus1: curr - picNum - 1}
}

// fieldCuts are the streams of fields the tests decode, each cut of
// pictures x264 coded: see h264cut_test.go.
var fieldCuts = []struct {
	name string
	cut  func(t *testing.T) *h264Cut
}{
	{"P fields, top first", func(t *testing.T) *h264Cut {
		src := x264Source(t, fieldsW, fieldH, 2, "-bf", "0", "-x264-params", "keyint=12")
		cut := newH264Cut(t, fieldSPS(t, src.sps, false), src.pps)
		cut.fieldPairs(src, h264Top)
		return cut
	}},
	{"P fields, bottom first", func(t *testing.T) *h264Cut {
		src := x264Source(t, fieldsW, fieldH, 2, "-bf", "0", "-x264-params", "keyint=12")
		cut := newH264Cut(t, fieldSPS(t, src.sps, false), src.pps)
		cut.fieldPairs(src, h264Bottom)
		return cut
	}},
	{"B fields, pairs that are no references", func(t *testing.T) *h264Cut {
		src := x264Source(t, fieldsW, fieldH, 2, "-bf", "2", "-x264-params", "keyint=12:b-pyramid=none")
		cut := newH264Cut(t, fieldSPS(t, src.sps, false), src.pps)
		cut.fieldPairs(src, h264Top)
		pairs := 0
		for i, p := range cut.made {
			if p.second && !p.ref && !cut.made[i-1].ref {
				pairs++
			}
		}
		if pairs == 0 || cut.seq.PicOrderCntType != 0 {
			t.Fatalf("%d pairs of fields that are no references, picture order count type %d; want some, and type 0", pairs, cut.seq.PicOrderCntType)
		}
		return cut
	}},
	{"B fields, bottom first", func(t *testing.T) *h264Cut {
		src := x264Source(t, fieldsW, fieldH, 2, "-bf", "2", "-x264-params", "keyint=12:b-pyramid=none")
		cut := newH264Cut(t, fieldSPS(t, src.sps, false), src.pps)
		cut.fieldPairs(src, h264Bottom)
		return cut
	}},
	{"two slices a field", func(t *testing.T) *h264Cut {
		src := x264Source(t, fieldsW, fieldH, 1, "-bf", "0", "-x264-params", "keyint=12:slices=2")
		if n := len(src.pics[1].slices); n != 2 {
			t.Fatalf("x264 coded %d slices a picture, want 2", n)
		}
		cut := newH264Cut(t, fieldSPS(t, src.sps, false), src.pps)
		cut.fieldPairs(src, h264Top)
		return cut
	}},
	{"fields without their frame's other", func(t *testing.T) *h264Cut {
		src := pFields(t, 0.52, 10)
		cut := newH264Cut(t, fieldSPS(t, src.sps, false), src.pps)
		cut.field(src, 0, h264Top, false)
		for i := 1; i+6 <= len(src.pics); i += 6 {
			cut.field(src, i, h264Top, false)
			cut.field(src, i+1, h264Bottom, true)
			cut.field(src, i+2, h264Bottom, false)
			cut.field(src, i+3, h264Bottom, false)
			cut.field(src, i+4, h264Top, true)
			cut.field(src, i+5, h264Top, false)
		}
		if len(cut.units) != 13 || cut.seq.MaxNumRefFrames < 9 {
			t.Fatalf("%d fields with %d reference frames, want 13 and room for the 9 frames they are of: ffmpeg fails where a field without its frame's other slides out of the reference frames", len(cut.units), cut.seq.MaxNumRefFrames)
		}
		return cut
	}},
	{"frames and fields", func(t *testing.T) *h264Cut {
		frames := x264Source(t, fieldsW, fieldsH, 0.6, "-bf", "0", "-refs", "3", "-x264-params", "keyint=250")
		fields := pFields(t, 1.2, 3)
		cut := newH264Cut(t, fieldSPS(t, fields.sps, false), fields.pps)
		cut.frame(frames, 0)
		for i := 1; i < len(frames.pics); i++ {
			cut.field(fields, 2*i-1, h264Top, false)
			cut.field(fields, 2*i, h264Bottom, true)
			cut.frame(frames, i)
			if i%4 == 0 {
				cut.frame(frames, i)
			}
		}
		return cut
	}},
	{"macroblock-adaptive frames and fields", func(t *testing.T) *h264Cut {
		frames := x264Source(t, fieldsW, fieldsH, 1.2, "-vf", "interlace", "-flags", "+ilme+ildct", "-bf", "0", "-refs", "3", "-x264-params", "keyint=250")
		fields := pFields(t, 1.2, 3)
		if frames.seq.FrameMbsOnly || !frames.seq.MbAdaptiveFrameField {
			t.Fatal("x264 coded no macroblock-adaptive frames")
		}
		cut := newH264Cut(t, frames.sps, frames.pps)
		cut.frame(frames, 0)
		for i := 1; i < len(frames.pics); i++ {
			cut.field(fields, 2*i-1, h264Bottom, false)
			cut.field(fields, 2*i, h264Top, true)
			cut.frame(frames, i)
		}
		return cut
	}},
	{"a PPS changed between a frame's fields", func(t *testing.T) *h264Cut {
		src := pFields(t, 0.8, 3)
		cut := newH264Cut(t, fieldSPS(t, src.sps, false), src.pps)
		const qp = 3
		coarser := ppsWithQP(t, src.pps, qp)
		for i := 0; i+1 < len(src.pics); i += 2 {
			cut.picture(cutPicture{src: src, index: i, fields: h264Top, ref: true, pps: src.pps})
			cut.picture(cutPicture{src: src, index: i + 1, fields: h264Bottom, second: true, ref: true, pps: coarser, qp: qp})
		}
		return cut
	}},
	{"fields and frames marked by memory management control operations", func(t *testing.T) *h264Cut {
		frames := x264Source(t, fieldsW, fieldsH, 0.2, "-bf", "0", "-refs", "4", "-x264-params", "keyint=250")
		fields := pFields(t, 0.8, 4)
		if fields.seq.MaxNumRefFrames != 4 {
			t.Fatalf("x264 keeps %d reference frames, want 4", fields.seq.MaxNumRefFrames)
		}
		cut := newH264Cut(t, fieldSPS(t, fields.sps, false), fields.pps)
		same, other := func(frame uint32) uint32 { return 2*frame + 1 }, func(frame uint32) uint32 { return 2 * frame }
		cut.frame(frames, 0)
		cut.field(fields, 1, h264Top, false)
		cut.field(fields, 2, h264Bottom, true)
		cut.frame(frames, 1, nal.H264MMCO{Op: 4, MaxLongTermFrameIdxPlus1: 2}, nal.H264MMCO{Op: 6, LongTermFrameIdx: 0})
		cut.field(fields, 3, h264Top, false, unmarkShort(same(3), other(1)))
		cut.field(fields, 4, h264Bottom, true)
		cut.field(fields, 5, h264Top, false, nal.H264MMCO{Op: 2, LongTermPicNum: other(0)}, nal.H264MMCO{Op: 2, LongTermPicNum: same(0)})
		cut.field(fields, 6, h264Bottom, true)
		cut.field(fields, 7, h264Top, false, nal.H264MMCO{Op: 6, LongTermFrameIdx: 1}, unmarkShort(same(5), same(1)))
		cut.field(fields, 8, h264Bottom, false)
		cut.field(fields, 9, h264Top, true)
		cut.field(fields, 10, h264Top, false, nal.H264MMCO{Op: 4, MaxLongTermFrameIdxPlus1: 1})
		cut.field(fields, 11, h264Bottom, true)
		cut.frame(frames, 2)
		for i := 12; i+1 < len(fields.pics); i += 2 {
			cut.field(fields, i, h264Top, false)
			cut.field(fields, i+1, h264Bottom, true)
		}
		return cut
	}},
}

// Field pictures decode bit for bit as ffmpeg decodes them, a frame's
// two fields woven into one frame, whether a packet holds a frame's two
// fields, as MP4 does, or one, as a transport stream does: P fields
// predicting from fields of both parities and of several frames, top
// field first and bottom field first, their picture order counts
// following frame_num; B fields, with pairs that are no references;
// fields of several slices; fields whose frame's other field never
// comes, which are references and never shown; frames, and frames of
// field and frame macroblock pairs, between the field pairs, each
// predicting from the other kind; and memory management control
// operations: a frame made a long-term reference that fields predict
// from, fields that mark single fields of short-term and of long-term
// frames unused, and a field without its frame's other made a
// long-term reference; and a PPS that another of its ID replaces
// between a frame's two fields, each field decoding with the one
// before it. (ffmpeg loses a first field's marking where the
// second field of its frame is made a long-term reference, and counts
// a frame twice where its fields are made long-term one by one: what
// the decoder marks there is tested against the standard,
// decode_h264dpb_test.go, not against ffmpeg.)
func TestDecodeH264FieldsMatchFFmpeg(t *testing.T) {
	t.Parallel()
	for _, c := range fieldCuts {
		for _, apart := range []bool{false, true} {
			name := c.name + ", a packet a frame"
			if apart {
				name = c.name + ", a packet a field"
			}
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				d := decodingDevice(t, demux.H264)
				cut := c.cut(t)
				v, err := d.NewVideoDecoder(cut.track())
				if err != nil {
					t.Fatal(err)
				}
				defer v.Close()
				checkFrames(t, cut.reference(fieldsW, fieldsH), decodeAll(t, v, cut.packets(apart)), 0)
			})
		}
	}
}

// A stream that names the Extended profile and says it obeys Main's
// constraints decodes as the Main profile stream it is.
func TestDecodeH264ExtendedWithinMain(t *testing.T) {
	t.Parallel()
	d := decodingDevice(t, demux.H264)
	src := x264Source(t, fieldsW, fieldH, 1, "-bf", "2", "-x264-params", "keyint=12:b-pyramid=none")
	cut := newH264Cut(t, extendedSPS(src.sps), src.pps)
	for i := range src.pics {
		cut.add(cutPicture{src: src, index: i, fields: h264Frame, ref: src.pics[i].ref, order: int32(src.pics[i].display)})
	}
	if cut.seq.ProfileIdc != h264Extended {
		t.Fatalf("the stream is profile_idc %d", cut.seq.ProfileIdc)
	}
	v, err := d.NewVideoDecoder(cut.track())
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	checkFrames(t, cut.reference(fieldsW, fieldH), decodeAll(t, v, cut.packets(false)), 0)
}

// ffmpegFieldOrders are the field orders of the frames ffmpeg decodes
// from the stream at path, by the flags ffprobe prints of each.
func ffmpegFieldOrders(t *testing.T, path string) []FieldOrder {
	t.Helper()
	cmd := runCommand(t, "ffprobe", "-v", "error", "-select_streams", "v:0", "-show_entries", "frame=interlaced_frame,top_field_first", "-of", "csv=p=0", path)
	var out []FieldOrder
	for line := range strings.FieldsSeq(string(cmd)) {
		switch {
		case strings.HasPrefix(line, "0,"):
			out = append(out, Progressive)
		case strings.HasPrefix(line, "1,1"):
			out = append(out, TopFieldFirst)
		case strings.HasPrefix(line, "1,0"):
			out = append(out, BottomFieldFirst)
		default:
			t.Fatalf("ffprobe says %q of a frame", line)
		}
	}
	return out
}

// A frame says whether it is two fields woven and which is the earlier,
// as ffmpeg says of it: progressive frames, x264's interlaced frames
// top and bottom field first, and field pairs of both orders.
func TestDecodeH264FieldOrder(t *testing.T) {
	t.Parallel()
	d := decodingDevice(t, demux.H264)
	orders := func(v *VideoDecoder, pkts []demux.Packet) []FieldOrder {
		var out []FieldOrder
		take := func() {
			for f := v.Next(); f != nil; f = v.Next() {
				out = append(out, f.FieldOrder())
				f.Release()
			}
		}
		for _, p := range pkts {
			if err := v.Decode(p); err != nil {
				t.Fatal(err)
			}
			take()
		}
		v.Flush()
		take()
		return out
	}
	check := func(t *testing.T, track demux.Track, pkts []demux.Packet, path string, all FieldOrder) {
		t.Helper()
		v, err := d.NewVideoDecoder(track)
		if err != nil {
			t.Fatal(err)
		}
		defer v.Close()
		got, want := orders(v, pkts), ffmpegFieldOrders(t, path)
		if !slices.Equal(got, want) {
			t.Errorf("frames are %v, ffmpeg says %v", got, want)
		}
		if len(got) == 0 || slices.ContainsFunc(got, func(o FieldOrder) bool { return o != all }) {
			t.Errorf("frames are %v, want every one %v", got, all)
		}
	}
	for _, c := range []struct {
		name string
		args []string
		want FieldOrder
	}{
		{"progressive", []string{"-c:v", "libx264", "-bf", "2"}, Progressive},
		{"macroblock-adaptive frames, top field first", x264Interlaced(TopFieldFirst, "-bf", "2"), TopFieldFirst},
		{"macroblock-adaptive frames, bottom field first", x264Interlaced(BottomFieldFirst, "-bf", "2"), BottomFieldFirst},
	} {
		t.Run(c.name, func(t *testing.T) {
			cl := ffmpegClip(t, "a.mp4", 192, 128, 1, c.args...)
			track, pkts := packets(t, cl.path)
			check(t, track, pkts, cl.path, c.want)
		})
	}
	for _, c := range []struct {
		name string
		cut  int
		want FieldOrder
	}{
		{"field pairs of one picture order count", 0, TopFieldFirst},
		{"field pairs, top field first", 2, TopFieldFirst},
		{"field pairs, bottom field first", 3, BottomFieldFirst},
	} {
		t.Run(c.name, func(t *testing.T) {
			cut := fieldCuts[c.cut].cut(t)
			check(t, cut.track(), cut.packets(false), cut.annexB(), c.want)
		})
	}
}

// After a seek, Reset and the packets from a keyframe decode the frames
// from it on as a decode from the start does, though the field decoded
// last before the reset waited for its frame's other.
func TestDecodeH264FieldsResetAtAKeyframe(t *testing.T) {
	t.Parallel()
	d := decodingDevice(t, demux.H264)
	cut := fieldCuts[0].cut(t)
	pkts := cut.packets(true)
	v, err := d.NewVideoDecoder(cut.track())
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	decodeSome(t, v, pkts[:9])
	if err := v.Reset(); err != nil {
		t.Fatal(err)
	}
	key := slices.IndexFunc(pkts[1:], func(p demux.Packet) bool { return p.Key }) + 1
	if key == 0 || key%2 != 0 {
		t.Fatalf("the second keyframe is packet %d, want one that starts a frame", key)
	}
	checkFrames(t, cut.reference(fieldsW, fieldsH), decodeAll(t, v, pkts[key-3:]), key/2)
}

// A packet of a frame's two fields whose second field finds every frame
// held fails, leaving the decoder as it was before the packet: retried
// once the frames are released, it decodes as though it had not failed,
// and so do the packets after it, though its first field had decoded.
// That holds where a PPS sent between the fields replaces the one of
// its ID the first field decodes with: retried, the first field decodes
// with the PPS before the packet again, not the one its second field
// sent. On a device that decodes into output pictures apart from its
// reference pictures, the first field takes the frame both fields
// decode into, so the packet fails there, before either decodes, and
// decodes all the same once retried.
func TestDecodeH264RetriesAPacketWhoseSecondFieldFailed(t *testing.T) {
	t.Parallel()
	d := decodingDevice(t, demux.H264)
	for _, c := range []struct {
		name string
		cut  func(t *testing.T) *h264Cut
	}{
		{fieldCuts[0].name, fieldCuts[0].cut},
		{"a PPS sent before each second field alone", func(t *testing.T) *h264Cut {
			src := pFields(t, 0.8, 3)
			cut := newH264Cut(t, fieldSPS(t, src.sps, false), src.pps)
			const qp = 3
			sets := [2][]byte{src.pps, ppsWithQP(t, src.pps, qp)}
			for i := 0; i+1 < len(src.pics); i += 2 {
				k := i / 2 % 2
				cut.picture(cutPicture{src: src, index: i, fields: h264Top, ref: true, qp: int32(k) * qp})
				cut.picture(cutPicture{src: src, index: i + 1, fields: h264Bottom, second: true, ref: true, pps: sets[1-k], qp: int32(1-k) * qp})
			}
			return cut
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			cut := c.cut(t)
			pkts := cut.packets(false)
			v, err := d.NewVideoDecoder(cut.track())
			if err != nil {
				t.Fatal(err)
			}
			defer v.Close()
			var (
				out  []decoded
				held []*VideoFrame
			)
			failed := -1
			for i := 0; i < len(pkts); i++ {
				err := v.Decode(pkts[i])
				if err == nil {
					if failed >= 0 {
						out = takeFrames(t, v, out)
						continue
					}
					for f := v.Next(); f != nil; f = v.Next() {
						held = append(held, f)
					}
					continue
				}
				if failed >= 0 || !strings.Contains(err.Error(), "frames are held") {
					t.Fatalf("packet %d: %v", i, err)
				}
				want := 2
				if !v.output.copies() {
					want = 1
				}
				if part := v.codec.(*h264Decoder).part; part != want {
					t.Fatalf("packet %d failed at its picture %d, want %d: %v", i, part, want, err)
				}
				failed = i
				for _, f := range held {
					out = append(out, decoded{f.PTS(), f.Size(), readPicture(t, f)})
					f.Release()
				}
				held = nil
				i--
			}
			if failed < 0 {
				t.Fatalf("holding every frame, all %d packets decoded", len(pkts))
			}
			v.Flush()
			checkFrames(t, cut.reference(fieldsW, fieldsH), takeFrames(t, v, out), 0)
		})
	}
}

// lengthPrefixed is units, each after its length in four bytes, as a
// packet holds them.
func lengthPrefixed(units ...[]byte) []byte {
	var out []byte
	for _, u := range units {
		out = append(out, byte(len(u)>>24), byte(len(u)>>16), byte(len(u)>>8), byte(len(u)))
		out = append(out, u...)
	}
	return out
}

// A packet that holds more than a frame or the two fields of one, or a
// parameter set that does not parse after its pictures, fails before
// any of its pictures decodes: no frame of it comes out, and the
// packets it was made of, given after it, decode as though it had never
// been given.
func TestDecodeH264RefusesAMalformedPacketBeforeDecodingIt(t *testing.T) {
	t.Parallel()
	d := decodingDevice(t, demux.H264)
	joined := func(pkts []demux.Packet, extra ...[]byte) demux.Packet {
		p := pkts[0]
		p.Data = nil
		for _, q := range pkts {
			p.Data = append(p.Data, q.Data...)
		}
		p.Data = append(p.Data, lengthPrefixed(extra...)...)
		return p
	}
	frames := func(t *testing.T) (demux.Track, []demux.Packet, stream) {
		cl := ffmpegClip(t, "a.mp4", fieldsW, fieldsH, 1, "-c:v", "libx264", "-bf", "0", "-x264-params", "keyint=250")
		track, pkts := packets(t, cl.path)
		return track, pkts, cl
	}
	fields := func(t *testing.T) (demux.Track, []demux.Packet, stream) {
		cut := fieldCuts[0].cut(t)
		return cut.track(), cut.packets(true), cut.reference(fieldsW, fieldsH)
	}
	for _, c := range []struct {
		name   string
		stream func(t *testing.T) (demux.Track, []demux.Packet, stream)
		at, n  int
		extra  [][]byte
		want   string
	}{
		{"two frames", frames, 3, 2, nil, "a frame and another picture"},
		{"a frame's two fields and another", fields, 4, 3, nil, "3 pictures"},
		{"a frame and a PPS that does not parse", frames, 3, 1, [][]byte{{0x68}}, "parameter set of 1 bytes"},
		{"a frame's two fields and a PPS that does not parse", fields, 4, 2, [][]byte{{0x68}}, "parameter set of 1 bytes"},
	} {
		t.Run(c.name, func(t *testing.T) {
			track, pkts, ref := c.stream(t)
			v, err := d.NewVideoDecoder(track)
			if err != nil {
				t.Fatal(err)
			}
			defer v.Close()
			out := decodeSome(t, v, pkts[:c.at])
			err = v.Decode(joined(pkts[c.at:c.at+c.n], c.extra...))
			if !errors.Is(err, nal.ErrH264) || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("the joined packet: %v, want nal.ErrH264 saying %q", err, c.want)
			}
			if f := v.Next(); f != nil {
				t.Fatalf("the packet that failed completed the frame at %v", f.PTS())
			}
			out = append(out, decodeSome(t, v, pkts[c.at:])...)
			v.Flush()
			checkFrames(t, ref, takeFrames(t, v, out), 0)
		})
	}
}

// Decoding fields, handing their frames out and releasing them
// allocates nothing once the decoder has its frames: fields of 3
// reference frames, and fields of 12, more reference fields than the
// device decodes from, which name the ones their slices' reference
// picture lists hold, some moving the oldest to the front.
func TestDecodeH264FieldsDoNotAllocate(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	for _, c := range []struct {
		name     string
		modified bool
		cut      func(t *testing.T) *h264Cut
	}{
		{"3 reference frames", false, func(t *testing.T) *h264Cut {
			src := pFields(t, 6, 3)
			cut := newH264Cut(t, fieldSPS(t, src.sps, false), src.pps)
			cut.fieldPairs(src, h264Top)
			return cut
		}},
		{"12 reference frames, lists modified", true, func(t *testing.T) *h264Cut {
			return modifiedPairs(t, pFields(t, 6, 12), 12, 0)
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := decodingDevice(t, demux.H264)
			cut := c.cut(t)
			if c.modified && !d.decode.decodesModifiedListsFromListedFields() {
				t.Skipf("%s refuses fields that modify their lists with more reference fields than it decodes from, which TestDecodeH264FieldsNameTheReferencesTheirListsHold checks", d.Name())
			}
			pkts := cut.packets(true)
			v, err := d.NewVideoDecoder(cut.track())
			if err != nil {
				t.Fatal(err)
			}
			defer v.Close()
			i := 0
			step := func() {
				for range 2 {
					if err := v.Decode(pkts[i]); err != nil {
						t.Fatal(err)
					}
					i++
				}
				for f := v.Next(); f != nil; f = v.Next() {
					f.Release()
				}
			}
			for range 20 {
				step()
			}
			if n := testbuild.AllocsPerRun((len(pkts)-i)/2-1, step); n != 0 {
				t.Errorf("%.1f allocations a frame of two fields, want 0", n)
			}
		})
	}
}

// modifiedPairs cuts src's pictures in as pairs of reference fields,
// top first, the first field of each frame from the refs-th on, when
// the oldest field of the reference frames is refs frames before it,
// moving that field, of the other parity, to the front of reference
// picture list 0 of its slices from the from-th on, past the fields
// x264's num_ref_idx_l0_active leaves in it.
func modifiedPairs(t *testing.T, src *h264Source, refs, from int) *h264Cut {
	t.Helper()
	cut := newH264Cut(t, fieldSPS(t, src.sps, false), src.pps)
	if int(cut.seq.MaxNumRefFrames) != refs || len(src.pics) < 2*refs+4 {
		t.Fatalf("%d reference frames and %d pictures, want %d and %d", cut.seq.MaxNumRefFrames, len(src.pics), refs, 2*refs+4)
	}
	oldest := [2][]nal.H264ListModification{{{Idc: 0, Arg: uint32(2 * refs)}}}
	for i := 0; i+1 < len(src.pics); i += 2 {
		first := cutPicture{src: src, index: i, fields: h264Top, ref: true}
		if i/2 >= refs {
			first.modify = make([][2][]nal.H264ListModification, len(src.pics[i].slices))
			for j := from; j < len(first.modify); j++ {
				first.modify[j] = oldest
			}
		}
		cut.picture(first)
		cut.picture(cutPicture{src: src, index: i + 1, fields: h264Bottom, second: true, ref: true})
	}
	return cut
}

// Fields whose reference fields are more than the device decodes a
// picture from decode bit for bit as ffmpeg decodes them where their
// slices' reference picture lists name no more: P fields of 12
// reference frames, top and bottom field first, whose lists x264 cuts
// to 12 fields of the 24; B fields; and P fields that move the oldest
// reference field, which the list would not hold, to its front.
func TestDecodeH264FieldsNameTheReferencesTheirListsHold(t *testing.T) {
	t.Parallel()
	const refs = 12
	for _, c := range []struct {
		name string
		cut  func(t *testing.T) *h264Cut
	}{
		{"P fields, top first", func(t *testing.T) *h264Cut {
			src := pFields(t, 2, refs)
			cut := newH264Cut(t, fieldSPS(t, src.sps, false), src.pps)
			cut.fieldPairs(src, h264Top)
			return cut
		}},
		{"P fields, bottom first", func(t *testing.T) *h264Cut {
			src := pFields(t, 2, refs)
			cut := newH264Cut(t, fieldSPS(t, src.sps, false), src.pps)
			cut.fieldPairs(src, h264Bottom)
			return cut
		}},
		{"B fields", func(t *testing.T) *h264Cut {
			src := x264Source(t, fieldsW, fieldH, 2, "-bf", "2", "-refs", strconv.Itoa(refs), "-x264-params", "keyint=250:b-pyramid=none")
			cut := newH264Cut(t, fieldSPS(t, src.sps, false), src.pps)
			cut.fieldPairs(src, h264Top)
			return cut
		}},
		{"P fields moving the oldest reference field to the front", func(t *testing.T) *h264Cut {
			return modifiedPairs(t, pFields(t, 2, refs), refs, 0)
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			d := decodingDevice(t, demux.H264)
			cut := c.cut(t)
			v, err := d.NewVideoDecoder(cut.track())
			if err != nil {
				t.Fatal(err)
			}
			defer v.Close()
			got := decodeListedFields(t, v, cut.packets(false))
			if limit := v.activeRefs(); limit >= 2*int(cut.seq.MaxNumRefFrames) {
				t.Skipf("the device decodes a picture from %d reference pictures, as many as the %d fields of %d reference frames", limit, 2*cut.seq.MaxNumRefFrames, cut.seq.MaxNumRefFrames)
			}
			checkFrames(t, cut.reference(fieldsW, fieldsH), got, 0)
		})
	}
}

// listedFieldsRefusal is what a device that does not decode a field
// whose slices modify their lists from only the reference fields the
// lists name refuses such a field with.
const listedFieldsRefusal = "modify their reference picture lists, which"

// decodeListedFields is decodeAll for fields with more reference fields
// than the device decodes from. A device that decodes none whose slices
// modify their lists from only the fields the lists name refuses the
// first such field, ErrNoVideoDecoder saying so, and the test skips
// once that holds.
func decodeListedFields(t *testing.T, v *VideoDecoder, pkts []demux.Packet) []decoded {
	t.Helper()
	var out []decoded
	for i, p := range pkts {
		err := v.Decode(p)
		if err == nil {
			out = takeFrames(t, v, out)
			continue
		}
		if v.d.decode.decodesModifiedListsFromListedFields() || !errors.Is(err, ErrNoVideoDecoder) || !strings.Contains(err.Error(), listedFieldsRefusal) {
			t.Fatalf("packet %d: %v, want ErrNoVideoDecoder saying %q, from a device that decodes no such fields", i, err, listedFieldsRefusal)
		}
		t.Skipf("%s refuses fields that modify their lists with more reference fields than it decodes from: %v", v.d.Name(), err)
	}
	v.Flush()
	return takeFrames(t, v, out)
}

// A field whose slices' reference picture lists name more reference
// fields than the device decodes a picture from is refused, saying how
// many of each: fields of two slices and 16 reference frames, the
// first slice's list x264's 16 fields of the 32, the second's moving
// the oldest to its front, 17 between them.
func TestDecodeH264RefusesMoreListedReferenceFieldsThanTheDeviceDecodesFrom(t *testing.T) {
	t.Parallel()
	const refs = 16
	d := decodingDevice(t, demux.H264)
	src := x264Source(t, fieldsW, fieldH, 2, "-bf", "0", "-refs", strconv.Itoa(refs), "-x264-params", "keyint=250:slices=2")
	if n := len(src.pics[1].slices); n != 2 {
		t.Fatalf("x264 coded %d slices a picture, want 2", n)
	}
	if !d.decode.decodesModifiedListsFromListedFields() {
		t.Skipf("%s refuses fields that modify their lists with more reference fields than it decodes from, which TestDecodeH264FieldsNameTheReferencesTheirListsHold checks", d.Name())
	}
	cut := modifiedPairs(t, src, refs, 1)
	v, err := d.NewVideoDecoder(cut.track())
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	pkts := cut.packets(false)
	decodeSome(t, v, pkts[:refs])
	if limit := v.activeRefs(); limit != refs {
		t.Skipf("the device decodes a picture from %d reference pictures, not the %d the test is made for", limit, refs)
	}
	err = v.Decode(pkts[refs])
	want := fmt.Sprintf("predicts from %d reference pictures, each field decoded as a picture one, of which its slices' reference picture lists name %d, where %s decodes from %d", 2*refs, refs+1, d.Name(), refs)
	if !errors.Is(err, ErrNoVideoDecoder) || !strings.Contains(err.Error(), want) {
		t.Errorf("frame %d: %v, want ErrNoVideoDecoder saying %q", refs, err, want)
	}
}

// What the decoder does not decode of fields is refused, saying what:
// a frame whose fields are a reference and none, as no decoder pairs
// them; a frame with a short-term and a long-term reference field,
// which a Vulkan Video reference picture cannot say; and a gap in
// frame_num after a field without its frame's other, where ffmpeg
// copies that field's frame into the frames the gap leaves
// non-existing and a skip slice would copy the frame before it.
func TestDecodeH264RefusesFieldsItCannotDecode(t *testing.T) {
	t.Parallel()
	d := decodingDevice(t, demux.H264)
	for _, c := range []struct {
		name string
		cut  func(t *testing.T, src *h264Source) *h264Cut
		at   int
		want string
	}{
		{"a reference field and one that is none", func(t *testing.T, src *h264Source) *h264Cut {
			cut := newH264Cut(t, fieldSPS(t, src.sps, false), src.pps)
			cut.field(src, 0, h264Top, false)
			cut.field(src, 1, h264Bottom, true)
			cut.field(src, 2, h264Top, false)
			cut.picture(cutPicture{src: src, index: 3, fields: h264Bottom, second: true})
			return cut
		}, 3, "a reference field and one that is none"},
		{"a short-term and a long-term field", func(t *testing.T, src *h264Source) *h264Cut {
			cut := newH264Cut(t, fieldSPS(t, src.sps, false), src.pps)
			cut.field(src, 0, h264Top, false)
			cut.field(src, 1, h264Bottom, true)
			cut.field(src, 2, h264Top, false, nal.H264MMCO{Op: 6})
			cut.field(src, 3, h264Bottom, true)
			cut.field(src, 4, h264Top, false)
			return cut
		}, 4, "a short-term reference and one that is a long-term reference"},
		{"one field of a frame decoded as one picture", func(t *testing.T, src *h264Source) *h264Cut {
			frames := x264Source(t, fieldsW, fieldsH, 0.2, "-bf", "0", "-refs", "3", "-x264-params", "keyint=250")
			cut := newH264Cut(t, fieldSPS(t, src.sps, false), src.pps)
			cut.frame(frames, 0)
			cut.field(src, 1, h264Top, false, unmarkShort(3, 0))
			cut.field(src, 2, h264Bottom, true)
			return cut
		}, 2, "decoded as one picture, has its top field alone left a reference"},
		{"a gap in frame_num after a field without its frame's other", func(t *testing.T, src *h264Source) *h264Cut {
			cut := newH264Cut(t, fieldSPS(t, src.sps, true), src.pps)
			cut.field(src, 0, h264Top, false)
			cut.field(src, 1, h264Bottom, true)
			cut.field(src, 2, h264Top, false)
			cut.skip(1)
			cut.field(src, 3, h264Top, false)
			return cut
		}, 3, "frame_num skips 1 frames in SPS 0 before frame_num 3, and the latest short-term reference frame is no frame both of whose fields are references"},
	} {
		t.Run(c.name, func(t *testing.T) {
			cut := c.cut(t, pFields(t, 0.4, 3))
			pkts := cut.packets(true)
			v, err := d.NewVideoDecoder(cut.track())
			if err != nil {
				t.Fatal(err)
			}
			defer v.Close()
			for i, p := range pkts {
				err := v.Decode(p)
				if i < c.at && err != nil {
					t.Fatalf("packet %d: %v", i, err)
				}
				if i == c.at && (!errors.Is(err, ErrNoVideoDecoder) || !strings.Contains(err.Error(), c.want)) {
					t.Errorf("packet %d: %v, want ErrNoVideoDecoder saying %q", i, err, c.want)
				}
			}
		})
	}
}
