package demuxtest

import (
	"encoding/binary"
	"fmt"
	"math"
	"time"

	"github.com/stubbedev/lys/lib/intconv"
)

// The types of an FLV tag.
const (
	FLVAudio  = 8
	FLVVideo  = 9
	FLVScript = 18
)

// FLVTag is a tag of an FLV file: its type, its time and its data, whose
// first bytes say what the rest is.
type FLVTag struct {
	Type byte
	Time time.Duration
	Data []byte
}

// FLVProperty is a property of script data: a float64, string, bool,
// []float64 or []FLVProperty of a name.
type FLVProperty struct {
	Name  string
	Value any
}

// FLVMetaData is the data of the script tag that describes a file.
func FLVMetaData(properties ...FLVProperty) []byte {
	return append(amfValue(nil, "onMetaData"), amfValue(nil, properties)...)
}

func amfValue(b []byte, v any) []byte {
	be := binary.BigEndian
	name := func(b []byte, s string) []byte {
		return append(be.AppendUint16(b, intconv.Must[uint16](len(s))), s...)
	}
	switch v := v.(type) {
	case float64:
		return be.AppendUint64(append(b, 0), math.Float64bits(v))
	case bool:
		if v {
			return append(b, 1, 1)
		}
		return append(b, 1, 0)
	case string:
		return name(append(b, 2), v)
	case []float64:
		b = be.AppendUint32(append(b, 10), intconv.Must[uint32](len(v)))
		for _, n := range v {
			b = amfValue(b, n)
		}
		return b
	case []FLVProperty:
		b = append(b, 3)
		for _, p := range v {
			b = amfValue(name(b, p.Name), p.Value)
		}
		return append(b, 0, 0, 9)
	}
	panic(fmt.Sprintf("demuxtest: script data of type %T", v))
}

// FLV is an FLV file of tags, its header announcing the kinds flags says:
// 1 video, 4 sound.
func FLV(flags byte, tags []FLVTag) []byte {
	be := binary.BigEndian
	b := []byte{'F', 'L', 'V', 1, flags, 0, 0, 0, 9, 0, 0, 0, 0}
	for _, t := range tags {
		start := len(b)
		ms := uint32(int32(t.Time.Milliseconds())) //nolint:gosec // 32 bits of milliseconds, signed
		b = be.AppendUint32(b, uint32(t.Type)<<24|intconv.Must[uint32](len(t.Data)))
		b = be.AppendUint32(b, ms<<8|ms>>24)
		b = append(append(b, 0, 0, 0), t.Data...)
		b = be.AppendUint32(b, intconv.Must[uint32](len(b)-start))
	}
	return b
}
