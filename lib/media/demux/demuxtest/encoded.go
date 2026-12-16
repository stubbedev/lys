package demuxtest

import (
	"embed"
	"encoding/binary"
)

//go:embed testdata/tone-ac3.pkts testdata/tone-eac3.pkts
var tonePackets embed.FS

// TonePackets returns the pre-encoded packets of 0.25 seconds of a
// 440 Hz stereo tone at 48 kHz in entry "ac-3" or "ec-3": eight
// syncframes of 1536 samples each, four bytes of little-endian length
// ahead of each packet in testdata.
func TonePackets(entry string) [][]byte {
	var name string
	switch entry {
	case "ac-3":
		name = "testdata/tone-ac3.pkts"
	case "ec-3":
		name = "testdata/tone-eac3.pkts"
	default:
		return nil
	}
	data, err := tonePackets.ReadFile(name)
	if err != nil {
		panic(err)
	}
	var packets [][]byte
	for len(data) >= 4 {
		n := int(binary.LittleEndian.Uint32(data))
		data = data[4:]
		if n < 0 || n > len(data) {
			panic("demuxtest: bad packet fixture")
		}
		p := make([]byte, n)
		copy(p, data[:n])
		packets = append(packets, p)
		data = data[n:]
	}
	return packets
}
