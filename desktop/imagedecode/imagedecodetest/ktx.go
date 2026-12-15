package imagedecodetest

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"

	"github.com/klauspost/compress/zstd"

	"github.com/stubbedev/lys/lib/intconv"
)

// KTX1 is a little-endian KTX 1 file of one w x h level: of the OpenGL
// type and format (a type of 0 a compressed internal format), its
// key-value data, then level's size and level.
func KTX1(w, h int, glType, glFormat, glInternal uint32, keyValues, level []byte) []byte {
	le := binary.LittleEndian
	out := []byte("\xabKTX 11\xbb\r\n\x1a\n")
	for _, v := range []uint32{0x04030201, glType, 1, glFormat, glInternal, glFormat, intconv.Must[uint32](w), intconv.Must[uint32](h), 0, 0, 1, 1, intconv.Must[uint32](len(keyValues))} {
		out = le.AppendUint32(out, v)
	}
	out = append(out, keyValues...)
	out = le.AppendUint32(out, intconv.Must[uint32](len(level)))
	return append(out, level...)
}

// The supercompressions KTX2 writes.
const (
	KTX2None = 0
	KTX2Zstd = 2
	KTX2Zlib = 3
)

// KTX2 is a KTX 2 file of one w x h level of the Vulkan format, its
// level supercompressed by scheme.
func KTX2(w, h int, vkFormat uint32, scheme int, level []byte) []byte {
	le := binary.LittleEndian
	body := level
	switch scheme {
	case KTX2Zstd:
		enc, err := zstd.NewWriter(nil)
		if err != nil {
			panic(err)
		}
		body = enc.EncodeAll(level, nil)
	case KTX2Zlib:
		var z bytes.Buffer
		zw := zlib.NewWriter(&z)
		if _, err := zw.Write(level); err != nil {
			panic(err)
		}
		if err := zw.Close(); err != nil {
			panic(err)
		}
		body = z.Bytes()
	}
	out := []byte("\xabKTX 20\xbb\r\n\x1a\n")
	for _, v := range []uint32{vkFormat, 1, intconv.Must[uint32](w), intconv.Must[uint32](h), 0, 0, 1, 1, intconv.Must[uint32](scheme), 0, 0, 0, 0} {
		out = le.AppendUint32(out, v)
	}
	out = le.AppendUint64(le.AppendUint64(out, 0), 0)
	at := len(out) + 24
	out = le.AppendUint64(out, intconv.Must[uint64](at))
	out = le.AppendUint64(out, intconv.Must[uint64](len(body)))
	out = le.AppendUint64(out, intconv.Must[uint64](len(level)))
	return append(out, body...)
}

// PVR is a version 3 PowerVR texture of one w x h surface: of the pixel
// format (a compressed format's number, or up to four channel names
// and their bits) and channel type, its metadata, then surface.
func PVR(w, h int, format uint64, channelType uint32, meta, surface []byte) []byte {
	le := binary.LittleEndian
	out := []byte("PVR\x03")
	out = le.AppendUint32(out, 0)
	out = le.AppendUint64(out, format)
	for _, v := range []uint32{0, channelType, intconv.Must[uint32](h), intconv.Must[uint32](w), 1, 1, 1, 1, intconv.Must[uint32](len(meta))} {
		out = le.AppendUint32(out, v)
	}
	out = append(out, meta...)
	return append(out, surface...)
}

// PVRChannels is the pixel format of named channels of bits each.
func PVRChannels(names string, bits ...int) uint64 {
	var f uint64
	for i := range len(names) {
		f |= uint64(names[i])<<(8*i) | intconv.Must[uint64](bits[i])<<(32+8*i)
	}
	return f
}
