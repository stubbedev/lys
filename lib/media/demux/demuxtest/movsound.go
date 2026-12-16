package demuxtest

import (
	"encoding/binary"
	"math"

	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/media/lpcm"
)

// Audio is a sound track of a MOV file to build: its sample entry type
// and layout version, its sample coding, rate, channels and samples, the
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
	// Packets, when non-empty, are pre-encoded syncframes of the
	// track; Samples and Coding are ignored. Durations gives each
	// packet's ticks, or nil infers them from an AC-3/E-AC-3 header.
	Packets   [][]byte
	Durations []uint32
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
	ima4 := entryType == "ima4"
	if ima4 {
		coding = lpcm.IMA4
	}
	version := a.Version
	channels := max(a.Channels, 1)
	bits := 8 * coding.Size()
	if ima4 {
		bits = 16
	}
	entry := make([]byte, 0, 96)
	entry = append(entry, make([]byte, 6)...)
	entry = binary.BigEndian.AppendUint16(entry, 1)
	entry = binary.BigEndian.AppendUint16(entry, intconv.Must[uint16](version))
	entry = binary.BigEndian.AppendUint16(entry, 0)
	entry = binary.BigEndian.AppendUint32(entry, 0)
	entry = binary.BigEndian.AppendUint16(entry, intconv.Must[uint16](channels))
	entry = binary.BigEndian.AppendUint16(entry, intconv.Must[uint16](bits))
	entry = binary.BigEndian.AppendUint16(entry, 0)
	entry = binary.BigEndian.AppendUint16(entry, 0)
	entry = binary.BigEndian.AppendUint32(entry, intconv.Must[uint32](min(a.Rate, 0xffff)<<16))
	bytesPerFrame := coding.Size() * channels
	if ima4 {
		bytesPerFrame = 34 * channels
	}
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
		entry = binary.BigEndian.AppendUint32(entry, intconv.Must[uint32](bits))
		entry = binary.BigEndian.AppendUint32(entry, a.Flags)
		entry = binary.BigEndian.AppendUint32(entry, intconv.Must[uint32](bytesPerFrame))
		entry = binary.BigEndian.AppendUint32(entry, 1)
	}
	if a.LittleEndian {
		wave := append(box("frma", []byte(entryType)), box("enda", []byte{0, 1})...)
		entry = append(entry, box("wave", wave)...)
	}
	entry = append(entry, a.Extensions...)
	var packets [][]byte
	var durations []uint32
	if len(a.Packets) > 0 {
		packets = a.Packets
		if a.Durations != nil {
			durations = a.Durations
		} else {
			durations = make([]uint32, len(packets))
			for i, p := range packets {
				durations[i] = packetSamples(entryType, p)
			}
		}
	} else if ima4 {
		packets, durations = encodeIMA4(a.Samples, channels)
	} else {
		frameBytes := coding.Size() * channels
		encoded := Encode(coding, a.Samples)
		n := len(encoded) / frameBytes
		packets = make([][]byte, n)
		durations = make([]uint32, n)
		for i := range packets {
			packets[i] = encoded[i*frameBytes : (i+1)*frameBytes]
			durations[i] = 1
		}
	}
	return mp4Track{handler: "soun", entry: box(entryType, entry), timescale: intconv.Must[uint32](a.Rate), durations: durations, packets: packets}
}

// packetSamples is the samples a pre-encoded packet of entryType
// lasts: 1536 for AC-3, and 256 times an E-AC-3 header's blocks.
func packetSamples(entryType string, packet []byte) uint32 {
	if entryType == "ec-3" && len(packet) >= 5 {
		fscod := packet[4] >> 6
		if fscod == 3 {
			return 1536
		}
		numblkscod := packet[4] >> 4 & 3
		return uint32([4]int{256, 512, 768, 1536}[numblkscod]) //nolint:gosec // the block count is at most 1536
	}
	return 1536
}

// AudioTrack is a as a track to compose into a file.
func AudioTrack(a Audio) Track {
	t := a.track()
	return Track{Handler: t.handler, Entry: t.entry, Timescale: t.timescale, Durations: t.durations, Packets: t.packets}
}
