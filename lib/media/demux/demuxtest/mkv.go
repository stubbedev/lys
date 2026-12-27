package demuxtest

import (
	"bytes"
	"encoding/binary"
	"math"

	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/internal/matroska"
	"github.com/stubbedev/lys/lib/media/internal/proresframe"
)

const (
	// mkvTimestampScale is the nanoseconds a block timestamp counts.
	mkvTimestampScale = 1_000_000
)

// ProResMKV is a Matroska file of v, ProRes frames whose profile v's
// Codec names as MOV does: one V_PRORES track whose CodecPrivate is
// that FourCC, its frames stored without the 8-byte frame header as the
// codec mapping says, or with it if keepHeader.
func ProResMKV(v Video, keepHeader bool) []byte {
	if !keepHeader {
		frames := make([][]byte, len(v.Frames))
		for i, f := range v.Frames {
			frames[i] = f[proresframe.HeaderSize:]
		}
		v.Frames = frames
	}
	return mkv(v, matroska.CodecProRes, []byte(v.Codec), nil)
}

// MotionJPEGMKV is a Matroska file of v, Motion JPEG frames: one
// V_MJPEG track.
func MotionJPEGMKV(v Video) []byte { return mkv(v, matroska.CodecMJPEG, nil, nil) }

// VFWMKV is a Matroska file of v as Video for Windows stores it, its Codec
// a FourCC: one V_MS/VFW/FOURCC track, each frame at its place in decoding
// order, the keyframes those keyframes says.
func VFWMKV(v Video, keyframes []bool) []byte {
	return mkv(v, matroska.CodecVFW, bitmapInfo(v), keyframes)
}

// mkv is a Matroska file of v: one video track of codecID and private
// for its CodecPrivate, v's frames one SimpleBlock each in one cluster,
// keyframes but where keyframes, if any, says not.
func mkv(v Video, codecID string, private []byte, keyframes []bool) []byte {
	frameNs := uint64(v.Duration) * uint64(time1s) / uint64(v.Timescale)
	entry := bytes.Join([][]byte{
		ebml(matroska.TrackNumber, uintBytes(1)),
		ebml(matroska.TrackUID, uintBytes(1)),
		ebml(matroska.TrackType, uintBytes(matroska.TrackVideo)),
		ebml(matroska.CodecID, []byte(codecID)),
		ebml(matroska.CodecPrivate, private),
		ebml(matroska.DefaultDuration, uintBytes(frameNs)),
		ebml(matroska.Video, append(ebml(matroska.PixelWidth, uintBytes(uint64(intconv.Must[uint32](v.Width)))), ebml(matroska.PixelHeight, uintBytes(uint64(intconv.Must[uint32](v.Height))))...)),
	}, nil)
	duration := float64(frameNs) * float64(len(v.Frames)) / mkvTimestampScale
	info := append(ebml(matroska.TimestampScale, uintBytes(mkvTimestampScale)), ebml(matroska.Duration, binary.BigEndian.AppendUint64(nil, math.Float64bits(duration)))...)
	cluster := ebml(matroska.Timestamp, uintBytes(0))
	for i, f := range v.Frames {
		block := []byte{0x81}
		block = binary.BigEndian.AppendUint16(block, intconv.Must[uint16](uint64(i)*frameNs/mkvTimestampScale))
		var flags byte
		if keyframes == nil || keyframes[i] {
			flags = matroska.FlagKeyframe
		}
		block = append(block, flags)
		cluster = append(cluster, ebml(matroska.SimpleBlock, append(block, f...))...)
	}
	segment := bytes.Join([][]byte{
		ebml(matroska.Info, info),
		ebml(matroska.Tracks, ebml(matroska.TrackEntry, entry)),
		ebml(matroska.Cluster, cluster),
	}, nil)
	header := bytes.Join([][]byte{
		ebml(matroska.EBMLVersion, uintBytes(1)),
		ebml(matroska.EBMLReadVersion, uintBytes(1)),
		ebml(matroska.EBMLMaxIDLength, uintBytes(4)),
		ebml(matroska.EBMLMaxSizeLength, uintBytes(8)),
		ebml(matroska.DocType, []byte("matroska")),
		ebml(matroska.DocTypeVersion, uintBytes(4)),
		ebml(matroska.DocTypeReadVersion, uintBytes(2)),
	}, nil)
	return append(ebml(matroska.EBML, header), ebml(matroska.Segment, segment)...)
}

const time1s = 1_000_000_000

// ebml is an element of id holding payload, its size eight bytes long.
func ebml(id matroska.ID, payload []byte) []byte {
	b := binary.BigEndian.AppendUint32(nil, uint32(id))
	for len(b) > 1 && b[0] == 0 {
		b = b[1:]
	}
	b = append(b, 0x01)
	b = append(b, binary.BigEndian.AppendUint64(nil, intconv.Must[uint64](len(payload)))[1:]...)
	return append(b, payload...)
}

// uintBytes is v as an EBML unsigned integer, eight bytes long.
func uintBytes(v uint64) []byte { return binary.BigEndian.AppendUint64(nil, v) }
