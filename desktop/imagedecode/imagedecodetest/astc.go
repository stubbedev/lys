package imagedecodetest

import (
	"encoding/binary"

	"github.com/stubbedev/lys/lib/intconv"
)

// ASTC is an .astc file of a w x h picture in blocks of bw x bh texels.
func ASTC(bw, bh, w, h int, blocks []byte) []byte {
	out := binary.LittleEndian.AppendUint32(nil, 0x5ca1ab13)
	out = append(out, intconv.Must[byte](bw), intconv.Must[byte](bh), 1)
	for _, v := range []int{w, h, 1} {
		out = append(out, intconv.Must[byte](v&0xff), intconv.Must[byte](v>>8&0xff), intconv.Must[byte](v>>16))
	}
	return append(out, blocks...)
}

// ASTCWeights writes weights of bits each into an ASTC block, as ASTC
// lays them: from its last bit down, each value's lowest bit first.
func ASTCWeights(b *BitBlock, bits int, weights ...int) *BitBlock {
	for i, w := range weights {
		for k := range bits {
			b.PutAt(127-i*bits-k, 1, w>>k&1)
		}
	}
	return b
}
