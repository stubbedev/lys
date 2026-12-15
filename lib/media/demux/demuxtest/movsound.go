package demuxtest

import (
	"encoding/binary"
	"math"

	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/media/lpcm"
)

// Audio is a sound track of a MOV file to build: its sample entry type
// and layout version, its PCM coding, rate, channels and samples, the
// format flags of a version 2 sound description, whether it ends in a
// wave atom naming an endian and any further child atoms.
type Audio struct {
	Entry        string
	Coding       lpcm.Format
	Rate         int
	Channels     int
	Samples      []float64
	Version      int
	Flags        uint32
	LittleEndian bool
	Extensions   []byte
}

func (a Audio) track() mp4Track {
	entryType := a.Entry
	if entryType == "" {
		entryType = "sowt"
	}
	coding := a.Coding
	if !coding.Valid() {
		coding = lpcm.S16BE
	}
	version := a.Version
	channels := max(a.Channels, 1)
	entry := make([]byte, 0, 96)
	entry = append(entry, make([]byte, 6)...)
	entry = binary.BigEndian.AppendUint16(entry, 1)
	entry = binary.BigEndian.AppendUint16(entry, intconv.Must[uint16](version))
	entry = binary.BigEndian.AppendUint16(entry, 0)
	entry = binary.BigEndian.AppendUint32(entry, 0)
	entry = binary.BigEndian.AppendUint16(entry, intconv.Must[uint16](channels))
	entry = binary.BigEndian.AppendUint16(entry, intconv.Must[uint16](8*coding.Size()))
	entry = binary.BigEndian.AppendUint16(entry, 0)
	entry = binary.BigEndian.AppendUint16(entry, 0)
	entry = binary.BigEndian.AppendUint32(entry, intconv.Must[uint32](min(a.Rate, 0xffff)<<16))
	bytesPerFrame := coding.Size() * channels
	switch version {
	case 1:
		entry = binary.BigEndian.AppendUint32(entry, 1)
		entry = binary.BigEndian.AppendUint32(entry, intconv.Must[uint32](bytesPerFrame))
		entry = binary.BigEndian.AppendUint32(entry, intconv.Must[uint32](bytesPerFrame))
		entry = binary.BigEndian.AppendUint32(entry, intconv.Must[uint32](coding.Size()))
	case 2:
		entry = binary.BigEndian.AppendUint32(entry, 72)
		entry = binary.BigEndian.AppendUint64(entry, math.Float64bits(float64(a.Rate)))
		entry = binary.BigEndian.AppendUint32(entry, intconv.Must[uint32](channels))
		entry = binary.BigEndian.AppendUint32(entry, 0x7f000000)
		entry = binary.BigEndian.AppendUint32(entry, intconv.Must[uint32](8*coding.Size()))
		entry = binary.BigEndian.AppendUint32(entry, a.Flags)
		entry = binary.BigEndian.AppendUint32(entry, intconv.Must[uint32](bytesPerFrame))
		entry = binary.BigEndian.AppendUint32(entry, 1)
	}
	if a.LittleEndian {
		wave := append(box("frma", []byte(entryType)), box("enda", []byte{0, 1})...)
		entry = append(entry, box("wave", wave)...)
	}
	entry = append(entry, a.Extensions...)
	frameBytes := coding.Size() * channels
	encoded := Encode(coding, a.Samples)
	n := len(encoded) / frameBytes
	packets := make([][]byte, n)
	durations := make([]uint32, n)
	for i := range packets {
		packets[i] = encoded[i*frameBytes : (i+1)*frameBytes]
		durations[i] = 1
	}
	return mp4Track{handler: "soun", entry: box(entryType, entry), timescale: intconv.Must[uint32](a.Rate), durations: durations, packets: packets}
}

// AudioTrack is a as a track to compose into a file.
func AudioTrack(a Audio) Track {
	t := a.track()
	return Track{Handler: t.handler, Entry: t.entry, Timescale: t.timescale, Durations: t.durations, Packets: t.packets}
}
