package mpeg4

import (
	"encoding/binary"
	"sync"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

func TestEveryVLCReadsBackForDecodersOpenedTogether(t *testing.T) {
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			NewDecoder("")
			for name, c := range map[string]struct {
				table *lut
				codes []vlcCode
			}{
				"MCBPC of intra":  {&lutMCBPCI, mcbpcI},
				"MCBPC of inter":  {&lutMCBPCP, mcbpcP},
				"CBPY":            {&lutCBPY, cbpyCodes},
				"DC size, luma":   {&lutDCLuma, dcSizeLuma},
				"DC size, chroma": {&lutDCChroma, dcSizeChroma},
				"motion vector":   {&lutMVD, mvdCodes[:]},
			} {
				for _, code := range c.codes {
					br := codeReader(code.code, code.len)
					if got, ok := c.table.read(br); !ok || got != int(code.val) || br.pos != int(code.len) {
						t.Errorf("%s code %0*b reads %d in %d bits (%t), want %d", name, code.len, code.code, got, br.pos, ok, code.val)
					}
				}
			}
			for table, codes := range [2][]tcoefCode{tcoefIntra[:], tcoefInter[:]} {
				for _, code := range codes {
					last, run, level, ok := readTcoef(codeReader(code.code, code.len), table)
					if !ok || last != (code.last == 1) || run != int(code.run) || level != int(code.level) {
						t.Errorf("coefficient code %0*b of table %d reads %t %d %d (%t), want %+v", code.len, code.code, table, last, run, level, ok, code)
					}
				}
			}
			for table, codes := range [2][]tcoefCode{rvlcIntra[:], rvlcInter[:]} {
				for _, code := range codes {
					last, run, level, err := readRVLCEvent(codeReader(code.code, code.len), table)
					if err != nil || last != (code.last == 1) || run != int(code.run) || level != int(code.level) {
						t.Errorf("reversible code %0*b of table %d reads %t %d %d (%v), want %+v", code.len, code.code, table, last, run, level, err, code)
					}
				}
			}
		})
	}
	wg.Wait()
}

func TestOnlyTheFirstDecoderComputesTheTables(t *testing.T) {
	const decoderBytes = 4 << 10
	NewDecoder("")
	if got := testbuild.Allocated(func() { NewDecoder("") }).Bytes; got > decoderBytes {
		t.Errorf("a second decoder allocates %d bytes, want at most %d", got, decoderBytes)
	}
}

func codeReader(code uint16, length uint8) *bitReader {
	br := &bitReader{}
	br.init(binary.BigEndian.AppendUint64(nil, uint64(code)<<(64-length)))
	return br
}
