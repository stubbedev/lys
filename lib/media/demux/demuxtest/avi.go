package demuxtest

import (
	"bytes"
	"encoding/binary"

	"github.com/stubbedev/lys/lib/intconv"
)

// AVIOptions are how an AVI file is laid out: Sound, when set, is a
// second stream of uncompressed sound, its samples split among the
// frames; Records groups each frame with its sound in a rec list; and
// Extended puts the frames past the second in an OpenDML RIFF AVIX
// chunk of their own.
type AVIOptions struct {
	Sound    *Sound
	Records  bool
	Extended bool
	// Keyframes, when set, writes an idx1 index after the first movi
	// list flagging the frames it holds keyframes as it says, the sound
	// all of them; AbsoluteIndex counts its offsets from the file's
	// start, as some writers did, not from the movi list.
	Keyframes     []bool
	AbsoluteIndex bool
	// MP3, when set and Sound is not, is a second stream of MPEG audio
	// Layer III, its bytes split among the frames with no regard for
	// its own frames, as writers did.
	MP3 *MP3Sound
}

// MP3Sound is an MPEG audio stream of Layer III frames at a rate and of
// channels.
type MP3Sound struct {
	Data           []byte
	Rate, Channels int
}

// bitmapInfo is the BITMAPINFOHEADER of v, its Codec a FourCC, with v's
// Extensions behind it.
func bitmapInfo(v Video) []byte {
	le := binary.LittleEndian
	b := le.AppendUint32(nil, 40)
	b = le.AppendUint32(b, intconv.Must[uint32](v.Width))
	b = le.AppendUint32(b, intconv.Must[uint32](v.Height))
	b = le.AppendUint16(b, 1)
	b = le.AppendUint16(b, 24)
	b = append(b, v.Codec...)
	b = append(b, make([]byte, 20)...)
	return append(b, v.Extensions...)
}

// AVI is an AVI file of v, its video stream's compression v's Codec, a
// FourCC, its frames chunks of stream 00 of a movi list, and of o's
// sound if any.
func AVI(v Video, o AVIOptions) []byte {
	le := binary.LittleEndian
	streams := uint32(1)
	if o.Sound != nil || o.MP3 != nil {
		streams = 2
	}
	avih := le.AppendUint32(nil, intconv.Must[uint32](uint64(v.Duration)*1_000_000/uint64(v.Timescale)))
	avih = append(avih, make([]byte, 12)...)
	avih = le.AppendUint32(avih, intconv.Must[uint32](len(v.Frames)))
	avih = le.AppendUint32(avih, 0)
	avih = le.AppendUint32(avih, streams)
	avih = le.AppendUint32(avih, 0)
	avih = le.AppendUint32(avih, intconv.Must[uint32](v.Width))
	avih = le.AppendUint32(avih, intconv.Must[uint32](v.Height))
	avih = append(avih, make([]byte, 16)...)
	strh := func(kind, handler string, scale, rate, length, sampleSize uint32) []byte {
		h := append([]byte(kind), handler...)
		h = append(h, make([]byte, 12)...)
		h = le.AppendUint32(h, scale)
		h = le.AppendUint32(h, rate)
		h = le.AppendUint32(h, 0)
		h = le.AppendUint32(h, length)
		h = append(h, make([]byte, 8)...)
		h = le.AppendUint32(h, sampleSize)
		return append(h, make([]byte, 8)...)
	}
	hdrl := append([]byte("hdrl"), chunk(le, "avih", avih)...)
	hdrl = append(hdrl, chunk(le, "LIST", bytes.Join([][]byte{[]byte("strl"), chunk(le, "strh", strh("vids", v.Codec, v.Duration, v.Timescale, intconv.Must[uint32](len(v.Frames)), 0)), chunk(le, "strf", bitmapInfo(v))}, nil))...)
	var sound [][]byte
	if s := o.Sound; s != nil {
		size := s.Coding.Size()
		align := size * s.Channels
		fmtChunk := le.AppendUint16(nil, 1)
		fmtChunk = le.AppendUint16(fmtChunk, intconv.Must[uint16](s.Channels))
		fmtChunk = le.AppendUint32(fmtChunk, intconv.Must[uint32](s.Rate))
		fmtChunk = le.AppendUint32(fmtChunk, intconv.Must[uint32](s.Rate*align))
		fmtChunk = le.AppendUint16(fmtChunk, intconv.Must[uint16](align))
		fmtChunk = le.AppendUint16(fmtChunk, intconv.Must[uint16](8*size))
		fmtChunk = le.AppendUint16(fmtChunk, 0)
		frames := len(s.Samples) / s.Channels
		hdrl = append(hdrl, chunk(le, "LIST", bytes.Join([][]byte{[]byte("strl"), chunk(le, "strh", strh("auds", "\x00\x00\x00\x00", 1, intconv.Must[uint32](s.Rate), intconv.Must[uint32](frames), intconv.Must[uint32](align))), chunk(le, "strf", fmtChunk)}, nil))...)
		coded := Encode(s.Coding, s.Samples)
		for i := range v.Frames {
			lo, hi := frames*i/len(v.Frames)*align, frames*(i+1)/len(v.Frames)*align
			sound = append(sound, coded[lo:hi])
		}
	}
	var idx1 []byte
	if m := o.MP3; m != nil && o.Sound == nil {
		wf := le.AppendUint16(nil, 0x55)
		wf = le.AppendUint16(wf, intconv.Must[uint16](m.Channels))
		wf = le.AppendUint32(wf, intconv.Must[uint32](m.Rate))
		wf = le.AppendUint32(wf, 2000)
		wf = le.AppendUint16(wf, 1)
		wf = le.AppendUint16(wf, 0)
		wf = le.AppendUint16(wf, 12)
		wf = append(wf, 1, 0, 2, 0, 0, 0, 0x80, 1, 1, 0, 0x71, 5)
		hdrl = append(hdrl, chunk(le, "LIST", bytes.Join([][]byte{[]byte("strl"), chunk(le, "strh", strh("auds", "\x55\x00\x00\x00", 1, 2000, intconv.Must[uint32](len(m.Data)), 1)), chunk(le, "strf", wf)}, nil))...)
		for i := range v.Frames {
			sound = append(sound, m.Data[len(m.Data)*i/len(v.Frames):len(m.Data)*(i+1)/len(v.Frames)])
		}
	}
	movi := func(from, to int) []byte {
		list := []byte("movi")
		for i := from; i < to; i++ {
			if o.Records {
				list = append(list, "LIST"...)
				list = le.AppendUint32(list, 0)
				list = append(list, "rec "...)
			}
			rec := len(list) - 12
			add := func(id string, data []byte, key bool) {
				if o.Keyframes != nil && from == 0 {
					flags := uint32(0)
					if key {
						flags = 0x10
					}
					idx1 = append(idx1, id...)
					idx1 = le.AppendUint32(le.AppendUint32(le.AppendUint32(idx1, flags), intconv.Must[uint32](len(list))), intconv.Must[uint32](len(data)))
				}
				list = append(list, chunk(le, id, data)...)
			}
			add("00dc", v.Frames[i], o.Keyframes != nil && o.Keyframes[i])
			if sound != nil {
				add("01wb", sound[i], true)
			}
			if o.Records {
				le.PutUint32(list[rec+4:], intconv.Must[uint32](len(list)-rec-8))
			}
		}
		return chunk(le, "LIST", list)
	}
	split := len(v.Frames)
	if o.Extended {
		split = min(2, split)
	}
	head := bytes.Join([][]byte{[]byte("AVI "), chunk(le, "LIST", hdrl), chunk(le, "JUNK", make([]byte, 13))}, nil)
	riff := append(head, movi(0, split)...)
	if o.Keyframes != nil {
		if o.AbsoluteIndex {
			for e := idx1; len(e) > 0; e = e[16:] {
				le.PutUint32(e[8:], le.Uint32(e[8:])+intconv.Must[uint32](8+len(head)+8))
			}
		}
		riff = append(riff, chunk(le, "idx1", idx1)...)
	}
	out := chunk(le, "RIFF", riff)
	if split < len(v.Frames) {
		out = append(out, chunk(le, "RIFF", append([]byte("AVIX"), movi(split, len(v.Frames))...))...)
	}
	return out
}
