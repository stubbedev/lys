package archive

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// RAR 1.5's and 2.0's archives, which no current packer writes: the
// tests build streams here, from the formats' own description, to reach
// every code, and read the archives real RAR 1.5 and 2.x wrote that
// testdata/README.md names, so a misreading the packer here shares
// with the reader still fails.

// bitWriter writes bits most significant first, as RAR's coders read
// them.
type bitWriter struct {
	b   []byte
	cur byte
	n   uint
}

func (w *bitWriter) write(v uint32, bits uint) {
	for i := int(bits) - 1; i >= 0; i-- {
		w.cur |= byte(v>>uint(i)&1) << (7 - w.n)
		if w.n++; w.n == 8 {
			w.b, w.cur, w.n = append(w.b, w.cur), 0, 0
		}
	}
}

// bytes is what was written, its last byte padded with zeros.
func (w *bitWriter) bytes() []byte {
	if w.n > 0 {
		w.b, w.cur, w.n = append(w.b, w.cur), 0, 0
	}
	return w.b
}

// completeLengths are the code lengths of a complete code of n symbols:
// the two lengths that leave no code space unused.
func completeLengths(n int) []byte {
	if n == 0 {
		return nil
	}
	if n == 1 {
		return []byte{1}
	}
	l := 1
	for 1<<l < n {
		l++
	}
	lengths := make([]byte, n)
	for i := range lengths {
		if i < 1<<l-n {
			lengths[i] = byte(l - 1)
			continue
		}
		lengths[i] = byte(l)
	}
	return lengths
}

// huffCodes are the codes of a table of lengths, most significant bit
// first, numbered as the decoder's canonical table reads them, and how
// many bits each takes.
func huffCodes(lengths []byte) ([]uint32, []uint) {
	var count, first, next [rarMaxCodeBits + 1]uint32
	for _, l := range lengths {
		count[l&0xf]++
	}
	count[0] = 0
	code := uint32(0)
	for l := 1; l <= rarMaxCodeBits; l++ {
		code = (code + count[l-1]) << 1
		first[l] = code
	}
	codes, bits := make([]uint32, len(lengths)), make([]uint, len(lengths))
	for s, l := range lengths {
		if l&0xf == 0 {
			continue
		}
		codes[s], bits[s] = first[l&0xf]+next[l&0xf], uint(l&0xf)
		next[l&0xf]++
	}
	return codes, bits
}

// tableLengths are the lengths of the table of size symbols that codes
// those used, and no others.
func tableLengths(size int, used map[int]bool) []byte {
	lengths := make([]byte, size)
	coded := make([]int, 0, len(used))
	for s := range used {
		coded = append(coded, s)
	}
	slices.Sort(coded)
	for i, l := range completeLengths(len(coded)) {
		lengths[coded[i]] = l
	}
	return lengths
}

// rarFileHeader is one file of a test archive that the RAR 1.5 to 4
// header format holds.
type rarFileHeader struct {
	name    string
	version byte
	method  byte
	flags   uint16
	packed  []byte
	size    uint32
	crc     uint32
}

// rarTestBlock is a RAR 1.5 to 4 block: its header's CRC16, its type and
// flags, the header's size and its body.
func rarTestBlock(typ byte, flags uint16, body []byte) []byte {
	b := make([]byte, rar4BaseHeader, rar4BaseHeader+len(body))
	b[2] = typ
	binary.LittleEndian.PutUint16(b[3:], flags)
	binary.LittleEndian.PutUint16(b[5:], uint16(rar4BaseHeader+len(body)))
	b = append(b, body...)
	binary.LittleEndian.PutUint16(b, uint16(crc32.ChecksumIEEE(b[2:])))
	return b
}

// rarOf is a RAR 1.5 to 4 archive of files, the main header saying it
// is solid when one of its RAR 1.5 files goes on from the file before
// it, which is where an archive of that version keeps it.
func rarOf(t *testing.T, files ...rarFileHeader) []byte {
	t.Helper()
	var mainFlags uint16
	for _, f := range files {
		if f.flags&rar4Solid != 0 && f.version < rar4Version20 {
			mainFlags |= rar4MainSolid
		}
	}
	return rarOfMain(t, mainFlags, rarClear, files...)
}

// rarOfMain is a RAR 1.5 to 4 archive of files whose main header says
// flags besides the solid one the files themselves ask for, write
// writing each header block as the archive writes it.
func rarOfMain(t *testing.T, flags uint16, write func([]byte) []byte, files ...rarFileHeader) []byte {
	t.Helper()
	b := []byte(rar4Signature)
	b = append(b, rarTestBlock(rar4HeadMain, flags, make([]byte, 6))...)
	for _, f := range files {
		body := binary.LittleEndian.AppendUint32(nil, uint32(len(f.packed)))
		body = binary.LittleEndian.AppendUint32(body, f.size)
		body = append(body, rar4HostUnix)
		body = binary.LittleEndian.AppendUint32(body, f.crc)
		body = binary.LittleEndian.AppendUint32(body, 0)
		body = append(body, f.version, f.method)
		body = binary.LittleEndian.AppendUint16(body, uint16(len(f.name)))
		body = binary.LittleEndian.AppendUint32(body, 0o644)
		body = append(body, f.name...)
		b = append(b, write(rarTestBlock(rar4HeadFile, f.flags, body))...)
		b = append(b, f.packed...)
	}
	return append(b, write(rarTestBlock(rar4HeadEnd, 0, nil))...)
}

// rarClear is a header block as an archive that encrypts none writes
// it.
func rarClear(block []byte) []byte { return block }

// rarFirstBlock is where the first block after the main header of a
// test archive starts.
const rarFirstBlock = len(rar4Signature) + 13

// rar3HeaderBlocks writes the header blocks as RAR 3.0 writes them
// behind a passworded main header: a salt, then the block padded to
// whole AES blocks and encrypted under the key the password and salt
// make.
func rar3HeaderBlocks(t *testing.T, password string) func([]byte) []byte {
	t.Helper()
	n := 0
	return func(block []byte) []byte {
		salt := binary.LittleEndian.AppendUint64(nil, uint64(n))
		n++
		crypted := make([]byte, (len(block)+aes.BlockSize-1)/aes.BlockSize*aes.BlockSize)
		copy(crypted, block)
		key := rar4KDF(password, salt)
		c, err := aes.NewCipher(key.key)
		if err != nil {
			t.Fatal(err)
		}
		cipher.NewCBCEncrypter(c, key.iv).CryptBlocks(crypted, crypted)
		return append(salt, crypted...)
	}
}

// rarSolidFile is a file of a test archive whose packed data is packed
// and whose size and CRC are of plain.
func rarSolidFile(name string, version, method byte, flags uint16, packed, plain []byte) rarFileHeader {
	return rarFileHeader{
		name: name, version: version, method: method, flags: flags, packed: packed,
		size: uint32(len(plain)), crc: crc32.ChecksumIEEE(plain),
	}
}

// The tables a RAR 2.0 stream reads its codes from.
const (
	rar20TableLD = iota
	rar20TableDD
	rar20TableRD
)

// rar20Field is one code of a RAR 2.0 stream: the table it is read
// from, its symbol, and the extra bits that follow it.
type rar20Field struct {
	table uint8
	sym   uint16
	extra uint32
	bits  uint
}

// rarOp is one thing a RAR 1.5 or 2.0 stream says: a literal, a match at a
// distance and length, or that the tables after it are the next
// block's.
type rarOp struct {
	lit          byte
	match        bool
	tables       bool
	dist, length uint32
}

func rarLiteral(b byte) rarOp { return rarOp{lit: b} }

func rarMatch(dist, length uint32) rarOp {
	return rarOp{match: true, dist: dist, length: length}
}

// rarNewTables is the symbol that ends a RAR 2.0 block and the tables
// of the next with it.
var rarNewTables = rarOp{tables: true}

// rarPlain is what ops make of the file they pack: every literal and
// every match, distance back into the file or into what it goes on
// from.
func rarPlain(t *testing.T, before []byte, ops []rarOp) []byte {
	t.Helper()
	out := append([]byte(nil), before...)
	from := len(out)
	for _, op := range ops {
		switch {
		case op.tables:
		case op.match:
			if int(op.dist) > len(out) {
				t.Fatalf("a match %d back after %d bytes", op.dist, len(out))
			}
			for range op.length {
				out = append(out, out[len(out)-int(op.dist)])
			}
		default:
			out = append(out, op.lit)
		}
	}
	return out[from:]
}

// rar20Packer codes the symbols of a RAR 2.0 stream, keeping the
// distances, lengths and tables the codes after repeat.
type rar20Packer struct {
	pos        int
	oldDist    [4]uint64
	oldDistPtr int
	lastLen    uint32
	lastDist   uint64
	tables     [][]byte
	old        [rar20MC * 4]byte
	oldSet     bool
}

// remember keeps dist and length as the match the codes after repeat.
func (p *rar20Packer) remember(dist uint64, length uint32) {
	p.lastDist, p.lastLen = dist, length
	p.oldDist[p.oldDistPtr] = dist
	p.oldDistPtr = (p.oldDistPtr + 1) & 3
}

// slot is the slot of a RAR 2.0 table that codes v on top of its first,
// with how many bits of it follow.
func (p *rar20Packer) slot(decode []uint32, bits []uint, v uint32) (int, uint32, uint, bool) {
	for i := range decode {
		if v >= decode[i] && v-decode[i] < 1<<bits[i] {
			return i, v - decode[i], bits[i], true
		}
	}
	return 0, 0, 0, false
}

// match is the codes of a match at dist, length: a short distance, a
// distance or both repeated, or the slots of both.
func (p *rar20Packer) match(dist, length uint32) ([]rar20Field, error) {
	if int(dist) > p.pos || dist == 0 {
		return nil, errors.New("a match before what the file holds")
	}
	if length == 2 {
		if i, extra, bits, ok := p.slot(rar20SDDecode[:], rar20SDBits[:], dist-1); ok {
			p.remember(uint64(dist), length)
			return []rar20Field{{table: rar20TableLD, sym: uint16(261 + i), extra: extra, bits: bits}}, nil
		}
	}
	if uint64(dist) == p.lastDist && length == p.lastLen {
		p.remember(uint64(dist), length)
		return []rar20Field{{table: rar20TableLD, sym: 256}}, nil
	}
	repeated := uint32(0)
	switch {
	case dist >= 0x40000:
		repeated = 3
	case dist >= 0x2000:
		repeated = 2
	case dist >= 0x101:
		repeated = 1
	}
	if length > repeated+2 {
		for k := 1; k <= 4; k++ {
			if p.oldDist[(p.oldDistPtr-k)&3] != uint64(dist) {
				continue
			}
			i, extra, bits, ok := p.slot(rar20LDecode[:], rar20LBits[:], length-2-repeated)
			if !ok {
				continue
			}
			p.remember(uint64(dist), length)
			return []rar20Field{
				{table: rar20TableLD, sym: uint16(256 + k)},
				{table: rar20TableRD, sym: uint16(i), extra: extra, bits: bits},
			}, nil
		}
	}
	inc := uint32(0)
	if dist >= 0x2000 {
		inc++
		if dist >= 0x40000 {
			inc++
		}
	}
	li, lextra, lbits, ok := p.slot(rar20LDecode[:], rar20LBits[:], length-3-inc)
	if !ok {
		return nil, errors.New("a match length no slot codes")
	}
	di, dextra, dbits, ok := p.slot(rar20DDecode[:], rar20DBits[:], dist-1)
	if !ok {
		return nil, errors.New("a match distance no slot codes")
	}
	p.remember(uint64(dist), length)
	return []rar20Field{
		{table: rar20TableLD, sym: uint16(270 + li), extra: lextra, bits: lbits},
		{table: rar20TableDD, sym: uint16(di), extra: dextra, bits: dbits},
	}, nil
}

// rar20Tables writes the lengths of a block's tables: the lengths of
// the lengths' own table, then every length as what it adds to the one
// the last block had, or as itself when old is nil, in runs.
func rar20Tables(w *bitWriter, channels int, tables, old [][]byte) {
	if channels > 0 {
		w.write(1, 1)
		w.write(0, 1)
		w.write(uint32(channels-1), 2)
	} else {
		w.write(0, 1)
		if old == nil {
			w.write(0, 1)
		} else {
			w.write(1, 1)
		}
	}
	bd := completeLengths(rar20BC)
	for _, l := range bd {
		w.write(uint32(l), 4)
	}
	var lengths []byte
	for _, table := range tables {
		lengths = append(lengths, table...)
	}
	values := make([]byte, len(lengths))
	var flat []byte
	for _, table := range old {
		flat = append(flat, table...)
	}
	for i, l := range lengths {
		values[i] = l
		if old != nil {
			values[i] = (l - flat[i]) & 0xf
		}
	}
	codes, bits := huffCodes(bd)
	for i := 0; i < len(values); {
		run := 1
		for i+run < len(lengths) && lengths[i+run] == lengths[i] {
			run++
		}
		switch {
		case lengths[i] == 0 && run >= 11:
			n := min(run, 138)
			w.write(codes[18], bits[18])
			w.write(uint32(n-11), 7)
			i += n
		case lengths[i] == 0 && run >= 3:
			n := min(run, 10)
			w.write(codes[17], bits[17])
			w.write(uint32(n-3), 3)
			i += n
		case i > 0 && lengths[i] == lengths[i-1] && run >= 3:
			n := min(run, 6)
			w.write(codes[16], bits[16])
			w.write(uint32(n-3), 2)
			i += n
		default:
			w.write(codes[values[i]], bits[values[i]])
			i++
		}
	}
}

// rar20Write writes codes, each with its table's.
func rar20Write(w *bitWriter, tables [][]byte, fields []rar20Field) {
	codes, bits := make([][]uint32, len(tables)), make([][]uint, len(tables))
	for i, table := range tables {
		codes[i], bits[i] = huffCodes(table)
	}
	for _, f := range fields {
		w.write(codes[f.table][f.sym], bits[f.table][f.sym])
		w.write(f.extra, f.bits)
	}
}

// rar20Fields decides the codes of ops, p keeping the distances and
// lengths a solid stream carries on with, and the codes of each block
// of them apart.
func (p *rar20Packer) fields(t *testing.T, ops []rarOp) [][]rar20Field {
	t.Helper()
	blocks := [][]rar20Field{nil}
	for _, op := range ops {
		switch {
		case op.tables:
			blocks[len(blocks)-1] = append(blocks[len(blocks)-1], rar20Field{table: rar20TableLD, sym: 269})
			blocks = append(blocks, nil)
		case op.match:
			fields, err := p.match(op.dist, op.length)
			if err != nil {
				t.Fatal(err)
			}
			blocks[len(blocks)-1] = append(blocks[len(blocks)-1], fields...)
			p.pos += int(op.length)
		default:
			blocks[len(blocks)-1] = append(blocks[len(blocks)-1], rar20Field{table: rar20TableLD, sym: uint16(op.lit)})
			p.pos++
		}
	}
	return blocks
}

// rar20TablesOf are the tables the codes of a block are read from.
func rar20TablesOf(fields []rar20Field, extra ...int) [][]byte {
	used := make([]map[int]bool, 3)
	for i := range used {
		used[i] = map[int]bool{}
	}
	for _, f := range fields {
		used[f.table][int(f.sym)] = true
	}
	for _, s := range extra {
		used[rar20TableLD][s] = true
	}
	sizes := []int{rar20NC, rar20DC, rar20RC}
	tables := make([][]byte, len(used))
	for i, set := range used {
		tables[i] = tableLengths(sizes[i], set)
	}
	return tables
}

// rar20Packed is ops packed as RAR 2.0 wrote them, p keeping the
// distances and lengths a solid stream carries on with, and the tables
// of the first block left out when cont says the stream goes on from
// the file before it.
func rar20Packed(t *testing.T, p *rar20Packer, cont bool, ops []rarOp) []byte {
	t.Helper()
	if !cont {
		p.oldSet = false
	}
	var w bitWriter
	for i, fields := range p.fields(t, ops) {
		tables := rar20TablesOf(fields)
		if i == 0 && cont {
			for _, f := range fields {
				if p.tables[f.table][f.sym] == 0 {
					t.Fatalf("symbol %d of table %d is not in the tables the stream goes on with", f.sym, f.table)
				}
			}
			tables = p.tables
		} else {
			p.writeTables(t, &w, tables)
		}
		rar20Write(&w, tables, fields)
	}
	return w.bytes()
}

// writeTables writes tables for the block after them, against the ones
// the stream's block before had.
func (p *rar20Packer) writeTables(t *testing.T, w *bitWriter, tables [][]byte) {
	t.Helper()
	var old [][]byte
	if p.oldSet {
		old = [][]byte{p.old[:]}
	}
	var flat []byte
	for _, table := range tables {
		flat = append(flat, table...)
	}
	rar20Tables(w, 0, tables, old)
	copy(p.old[:], flat)
	p.oldSet, p.tables = true, tables
}

// rar20Trailing packs a solid file whose last data is the symbol that
// opens the tables the file after it codes with, and that file, which
// has none of its own.
func rar20Trailing(t *testing.T, p *rar20Packer, one, two []rarOp) ([]byte, []byte) {
	t.Helper()
	first := p.fields(t, one)
	second := p.fields(t, two)
	if len(first) != 1 || len(second) != 1 {
		t.Fatal("a file of one block is what trails its tables")
	}
	tables := rar20TablesOf(first[0], 269)
	next := rar20TablesOf(second[0])
	var w bitWriter
	p.writeTables(t, &w, tables)
	rar20Write(&w, tables, first[0])
	rar20Write(&w, tables, []rar20Field{{table: rar20TableLD, sym: 269}})
	p.writeTables(t, &w, next)
	var after bitWriter
	rar20Write(&after, next, second[0])
	return w.bytes(), after.bytes()
}

// rar20AudioSample is a RAR 2.0 audio stream's sample of one channel:
// the difference the stream codes, and what the file holds of it.
type rar20AudioSample struct {
	channel int
	delta   int
}

// rar20AudioState is what one channel of a RAR 2.0 audio stream keeps
// between samples, as the format's own description of it does.
type rar20AudioState struct {
	k         [5]int
	d         [4]int
	lastDelta int
	dif       [11]uint32
	count     uint32
	last      int
}

// audio is the sample the difference delta makes of the channel, and
// the next state of it.
func (s *rar20AudioState) audio(delta, channelDelta int) (byte, int) {
	s.count++
	s.d[3], s.d[2], s.d[1] = s.d[2], s.d[1], s.lastDelta-s.d[0]
	s.d[0] = s.lastDelta
	predicted := (8*s.last + s.k[0]*s.d[0] + s.k[1]*s.d[1] + s.k[2]*s.d[2] + s.k[3]*s.d[3] + s.k[4]*channelDelta) >> 3 & 0xff
	ch := predicted - delta
	diff := int(int8(byte(delta))) << 3
	for i, x := range [11]int{diff, diff - s.d[0], diff + s.d[0], diff - s.d[1], diff + s.d[1], diff - s.d[2], diff + s.d[2], diff - s.d[3], diff + s.d[3], diff - channelDelta, diff + channelDelta} {
		s.dif[i] += uint32(abs(x))
	}
	s.lastDelta = int(int8(byte(ch - s.last)))
	s.last = ch
	if s.count&0x1f == 0 {
		least, at := s.dif[0], 0
		s.dif[0] = 0
		for i := 1; i < len(s.dif); i++ {
			if s.dif[i] < least {
				least, at = s.dif[i], i
			}
			s.dif[i] = 0
		}
		switch k, up := &s.k[(at-1)/2], at%2 == 0; {
		case at == 0:
		case up && *k < 16:
			*k = *k + 1
		case !up && *k >= -16:
			*k = *k - 1
		}
	}
	return byte(ch), s.lastDelta
}

// rar20AudioPlain is what the samples make of a RAR 2.0 audio file,
// channels at a time, the prediction of each its own.
func rar20AudioPlain(t *testing.T, channels int, samples []rar20AudioSample) []byte {
	t.Helper()
	var state [rar20MaxChannels]rar20AudioState
	var out []byte
	delta := 0
	for _, s := range samples {
		b, d := state[s.channel].audio(s.delta, delta)
		out = append(out, b)
		delta = d
	}
	return out
}

// rar20AudioPacked is samples packed as a RAR 2.0 audio block of
// channels channels.
func rar20AudioPacked(t *testing.T, channels int, samples []rar20AudioSample) []byte {
	t.Helper()
	var w bitWriter
	blocks := make([][]byte, channels)
	for i := range blocks {
		blocks[i] = tableLengths(rar20MC, allSymbols(rar20MC))
	}
	rar20Tables(&w, channels, blocks, nil)
	for _, s := range samples {
		codes, bits := huffCodes(blocks[s.channel])
		w.write(codes[s.delta], bits[s.delta])
	}
	return w.bytes()
}

// allSymbols is a set of every symbol of a table of size.
func allSymbols(size int) map[int]bool {
	set := make(map[int]bool, size)
	for s := range size {
		set[s] = true
	}
	return set
}

// rar20Words are the ops a test RAR 2.0 file packs: literals, matches
// at distances and lengths of both of the format's sets of slots, a
// distance repeated and the match before it, and a block of its own.
func rar20Words() []rarOp {
	var ops []rarOp
	literals := func(s string) {
		for _, c := range []byte(s) {
			ops = append(ops, rarLiteral(c))
		}
	}
	const words = "the quick brown fox jumps over the lazy dog. "
	literals(words)
	ops = append(ops, rarMatch(uint32(len(words)), uint32(len(words))))
	ops = append(ops, rarMatch(2*uint32(len(words)), uint32(len(words))))
	ops = append(ops, rarMatch(3, 2), rarMatch(3, 5), rarMatch(3, 5))
	ops = append(ops, rarNewTables)
	const more = "and now for something else. "
	literals(more)
	ops = append(ops, rarMatch(uint32(len(more)), uint32(len(more))))
	return ops
}

// rar20Samples are the differences a test RAR 2.0 audio file codes, two
// channels of them.
func rar20Samples() []rar20AudioSample {
	var samples []rar20AudioSample
	for i := range 200 {
		samples = append(samples, rar20AudioSample{channel: i % 2, delta: (i*37 + 11) % 256})
	}
	return samples
}

// rarExtracted is what the file name of the archive data holds.
func rarExtracted(t *testing.T, data []byte, name string) (string, error) {
	t.Helper()
	return rarExtractedWith(t, data, "", name)
}

// rarExtractedWith is what the file name of the archive data holds,
// read with password.
func rarExtractedWith(t *testing.T, data []byte, password, name string) (string, error) {
	t.Helper()
	dir, err := extractWith(t, put(t, "test.rar", data), password)
	got, readErr := os.ReadFile(filepath.Join(dir, name))
	return string(got), errors.Join(err, readErr)
}

func TestExtractReadsRar2sCompression(t *testing.T) {
	ops := rar20Words()
	plain := rarPlain(t, nil, ops)
	got, err := rarExtracted(t, rarOf(t, rarSolidFile("words.txt", rar4Version20, 0x33, 0, rar20Packed(t, &rar20Packer{}, false, ops), plain)), "words.txt")
	if err != nil {
		t.Fatal(err)
	}
	if got != string(plain) {
		t.Errorf("extracted %q, want %q", got, plain)
	}
}

func TestExtractReadsRar2sAudio(t *testing.T) {
	samples := rar20Samples()
	plain := rar20AudioPlain(t, 2, samples)
	got, err := rarExtracted(t, rarOf(t, rarSolidFile("audio.raw", rar4Version20, 0x33, 0, rar20AudioPacked(t, 2, samples), plain)), "audio.raw")
	if err != nil {
		t.Fatal(err)
	}
	if got != string(plain) {
		t.Errorf("extracted %d bytes that do not match, want %d", len(got), len(plain))
	}
}

// TestExtractReadsRar2sSolidFiles reads a solid stream of RAR 2.0's
// files, the file after the first coded with the tables the first began
// and leaning on the data before it.
func TestExtractReadsRar2sSolidFiles(t *testing.T) {
	const words = "the quick brown fox jumps over  "
	var one []rarOp
	for _, c := range []byte(words) {
		one = append(one, rarLiteral(c))
	}
	for range 3 {
		one = append(one, rarMatch(uint32(len(words)), uint32(len(words))))
	}
	plainOne := rarPlain(t, nil, one)
	p := &rar20Packer{}
	first := rar20Packed(t, p, false, one)
	two := []rarOp{rarMatch(uint32(len(words)), uint32(len(words)))}
	plainTwo := rarPlain(t, plainOne, two)
	data := rarOf(t,
		rarSolidFile("one.txt", rar4Version20, 0x33, 0, first, plainOne),
		rarSolidFile("two.txt", rar4Version20, 0x33, rar4Solid, rar20Packed(t, p, true, two), plainTwo),
	)
	got := treeOf(t, extractAll(t, put(t, "solid.rar", data)))
	if got["one.txt"] != "-rw-r--r-- "+string(plainOne) || got["two.txt"] != "-rw-r--r-- "+string(plainTwo) {
		t.Errorf("extracted %v", got)
	}
}

func TestRar2sCompressionFailsAsItShould(t *testing.T) {
	ops := rar20Words()
	plain := rarPlain(t, nil, ops)
	packed := rar20Packed(t, &rar20Packer{}, false, ops)
	data := rarOf(t, rarSolidFile("words.txt", rar4Version20, 0x33, 0, packed, plain))
	if _, err := rarExtracted(t, data[:len(data)-20], "words.txt"); !errors.Is(err, ErrCorrupt) {
		t.Errorf("cut short: %v, want ErrCorrupt", err)
	}
	longer := rarOf(t, rarSolidFile("words.txt", rar4Version20, 0x33, 0, packed, append(plain, []byte("more")...)))
	if _, err := rarExtracted(t, longer, "words.txt"); !errors.Is(err, ErrCorrupt) {
		t.Errorf("a size past its data: %v, want ErrCorrupt", err)
	}
	reaching := rarOf(t, rarSolidFile("words.txt", rar4Version20, 0x33, 0,
		rar20Packed(t, &rar20Packer{pos: 100}, false, []rarOp{rarMatch(50, 5)}), []byte("hello")))
	if _, err := rarExtracted(t, reaching, "words.txt"); !errors.Is(err, ErrCorrupt) {
		t.Errorf("a match before the file: %v, want ErrCorrupt", err)
	}
}

// TestExtractReadsRar2sVersion26 reads a file that declares unpack
// version 26, the last of RAR 2.0's coder, which decodes as 20 does.
func TestExtractReadsRar2sVersion26(t *testing.T) {
	ops := rar20Words()
	plain := rarPlain(t, nil, ops)
	got, err := rarExtracted(t, rarOf(t, rarSolidFile("words.txt", rar4Version26, 0x33, 0, rar20Packed(t, &rar20Packer{}, false, ops), plain)), "words.txt")
	if err != nil {
		t.Fatal(err)
	}
	if got != string(plain) {
		t.Errorf("extracted %q, want %q", got, plain)
	}
}

func TestRar2sVersion26FailsAsItShould(t *testing.T) {
	ops := rar20Words()
	plain := rarPlain(t, nil, ops)
	data := rarOf(t, rarSolidFile("words.txt", rar4Version26, 0x33, 0, rar20Packed(t, &rar20Packer{}, false, ops), plain))
	if _, err := rarExtracted(t, data[:len(data)-20], "words.txt"); !errors.Is(err, ErrCorrupt) {
		t.Errorf("cut short: %v, want ErrCorrupt", err)
	}
	longer := rarOf(t, rarSolidFile("words.txt", rar4Version26, 0x33, 0, rar20Packed(t, &rar20Packer{}, false, ops), append(plain, []byte("more")...)))
	if _, err := rarExtracted(t, longer, "words.txt"); !errors.Is(err, ErrCorrupt) {
		t.Errorf("a size past its data: %v, want ErrCorrupt", err)
	}
}

// rar15Packer packs ops as RAR 1.5 wrote them: the flag bytes that say
// which of its three codes comes next, the lengths and distances its
// averages choose the tables of, and the characters and distances it
// keeps in order. Nothing of a decode tells it what the flags will say,
// so it packs twice: the first run collects the bytes the flags of the
// ops make, the second writes them ahead of the codes that need them.
type rar15Packer struct {
	nlzb, nhfb                    uint32
	avrPlc, avrPlcB               uint32
	avrLn1, avrLn2, avrLn3        uint32
	numHuf, buf60                 uint32
	maxDist3                      uint32
	chSet, chSetA, chSetB, chSetC [256]uint16
	ntoPl, ntoPlB, ntoPlC         [256]byte
	oldDist                       [4]uint64
	oldDistPtr                    int
	lastLen                       uint32
	lastDist                      uint64
	stMode                        bool
	flagsCnt                      int
	pos                           int
	w                             *bitWriter
	out                           []byte
	files                         [][2]int
	plan, planned                 []byte
	flags                         []uint32
}

// newRar15Packer is a packer of a stream's first file.
func newRar15Packer() *rar15Packer {
	p := &rar15Packer{avrPlc: 0x3500, maxDist3: 0x2001, nlzb: 0x80, nhfb: 0x80, w: &bitWriter{}}
	for i := range 256 {
		p.chSet[i], p.chSetB[i] = uint16(i)<<8, uint16(i)<<8
		p.chSetA[i] = uint16(i)
		p.chSetC[i] = uint16(byte(-i)) << 8
	}
	corrHuff(&p.chSetB, &p.ntoPlB)
	return p
}

// rar15Packed is files packed as RAR 1.5 wrote them.
func rar15Packed(t *testing.T, files ...[]rarOp) [][]byte {
	t.Helper()
	record := newRar15Packer()
	if err := record.pack(files); err != nil {
		t.Fatal(err)
	}
	emit := newRar15Packer()
	emit.plan = record.planned
	if err := emit.pack(files); err != nil {
		t.Fatal(err)
	}
	out := make([][]byte, len(emit.files))
	for i, f := range emit.files {
		out[i] = emit.out[f[0]:f[1]]
	}
	return out
}

// pack packs files one after another, the first as the stream's start
// and the rest going on from it.
func (p *rar15Packer) pack(files [][]rarOp) error {
	for _, ops := range files {
		p.flagsCnt, p.stMode = 8, false
		if err := p.newFlags(); err != nil {
			return err
		}
		start := len(p.out)
		for _, op := range ops {
			if p.stMode {
				if err := p.escape15(); err != nil {
					return err
				}
			}
			var err error
			if op.tables {
				err = errors.New("a RAR 1.5 stream has no tables")
			} else if op.match {
				err = p.match15(op.dist, op.length)
			} else {
				err = p.literal15(op.lit)
			}
			if err != nil {
				return err
			}
		}
		if err := p.endFlags(); err != nil {
			return err
		}
		p.out = append(p.out, p.w.bytes()...)
		p.w = &bitWriter{}
		p.files = append(p.files, [2]int{start, len(p.out)})
	}
	return nil
}

// newFlags starts the byte of flags the codes after it are chosen by.
func (p *rar15Packer) newFlags() error {
	p.flags = p.flags[:0]
	if p.plan == nil {
		return nil
	}
	if len(p.planned) >= len(p.plan) {
		return errors.New("the packed stream wants more flag bytes than it was planned with")
	}
	flags := p.plan[len(p.planned)]
	place := slices.IndexFunc(p.chSetC[:], func(c uint16) bool { return byte(c>>8) == flags })
	if place < 0 {
		return errors.New("no character of the flags is the byte")
	}
	code, bits, ok := rar15Code(rar15StartHF2, rar15DecHF2, rar15PosHF2, uint32(place))
	if !ok {
		return errors.New("a flag byte no place codes")
	}
	p.w.write(code, bits)
	for {
		cur := uint32(p.chSetC[place])
		next := p.ntoPlC[byte(cur)]
		p.ntoPlC[byte(cur)]++
		cur++
		if cur&0xff == 0 {
			corrHuff(&p.chSetC, &p.ntoPlC)
			continue
		}
		p.chSetC[place], p.chSetC[next] = p.chSetC[next], uint16(cur)
		return nil
	}
}

// endFlags keeps the byte the flags the codes asked for make.
func (p *rar15Packer) endFlags() error {
	var byteFlags byte
	for i, b := range p.flags {
		byteFlags |= byte(b) << (7 - i)
	}
	if p.plan != nil && (len(p.planned) >= len(p.plan) || p.plan[len(p.planned)] != byteFlags) {
		return errors.New("the flags of the ops are not the ones planned")
	}
	p.planned = append(p.planned, byteFlags)
	return nil
}

// flagBit is one of a byte of flags, and the byte a new one when the
// bits before it used it up.
func (p *rar15Packer) flagBit(b uint32) error {
	if p.flagsCnt--; p.flagsCnt < 0 {
		if err := p.endFlags(); err != nil {
			return err
		}
		if err := p.newFlags(); err != nil {
			return err
		}
		p.flagsCnt = 7
	}
	p.flags = append(p.flags, b)
	return nil
}

// huffTable is the table of the places of characters the average of the
// places before chooses, and what its codes start at.
func (p *rar15Packer) huffTable() (uint32, []uint32, []uint32) {
	switch {
	case p.avrPlc > 0x75ff:
		return rar15StartHF4, rar15DecHF4, rar15PosHF4
	case p.avrPlc > 0x5dff:
		return rar15StartHF3, rar15DecHF3, rar15PosHF3
	case p.avrPlc > 0x35ff:
		return rar15StartHF2, rar15DecHF2, rar15PosHF2
	case p.avrPlc > 0x0dff:
		return rar15StartHF1, rar15DecHF1, rar15PosHF1
	}
	return rar15StartHF0, rar15DecHF0, rar15PosHF0
}

// moveChar is a character of one of RAR 1.5's sets taken out and put
// back where the set says, as the decoder does it.
func moveChar(set *[256]uint16, ntoPl *[256]byte, at int) {
	for {
		cur := uint32(set[at])
		next := ntoPl[byte(cur)]
		ntoPl[byte(cur)]++
		cur++
		if cur&0xff > 0xa1 {
			corrHuff(set, ntoPl)
			continue
		}
		set[at], set[next] = set[next], uint16(cur)
		return
	}
}

// literal15 codes a literal: the table its place is in, the place of
// the character, and the average the two move on.
func (p *rar15Packer) literal15(b byte) error {
	if p.nlzb > p.nhfb {
		if err := p.flagBit(0); err != nil {
			return err
		}
		if err := p.flagBit(1); err != nil {
			return err
		}
	} else if err := p.flagBit(1); err != nil {
		return err
	}
	place := slices.IndexFunc(p.chSet[:], func(c uint16) bool { return byte(c>>8) == b })
	if place < 0 {
		return errors.New("no place holds the character")
	}
	start, dec, pos := p.huffTable()
	code, bits, ok := rar15Code(start, dec, pos, uint32(place))
	if !ok {
		return fmt.Errorf("the character %q at place %d is past its table", b, place)
	}
	p.w.write(code, bits)
	n := p.numHuf
	p.numHuf++
	if n >= 16 && p.flagsCnt == 0 {
		p.stMode = true
	}
	p.avrPlc += uint32(place)
	p.avrPlc -= p.avrPlc >> 8
	p.nhfb += 16
	if p.nhfb > 0xff {
		p.nlzb, p.nhfb = p.nlzb>>1, 0x90
	}
	moveChar(&p.chSet, &p.ntoPl, place)
	p.pos++
	return nil
}

// escape15 ends stationary mode, which the codes after a run of
// literals that no match broke fall into.
func (p *rar15Packer) escape15() error {
	start, dec, pos := p.huffTable()
	code, bits, ok := rar15Code(start, dec, pos, 0)
	if !ok {
		return errors.New("the end of stationary mode no place codes")
	}
	p.w.write(code, bits)
	p.w.write(1, 1)
	p.numHuf, p.stMode = 0, false
	return nil
}

// match15 codes a match, at a distance of one of the last four or of
// the 255 before it, the length and the distance slots it codes them
// at the averages of those before decide.
func (p *rar15Packer) match15(dist, length uint32) error {
	if dist > 0x7fff {
		return errors.New("a distance past the window")
	}
	if dist <= 256 && length >= 2 && length <= 10 {
		return p.shortMatch15(dist, length)
	}
	if p.nlzb > p.nhfb {
		if err := p.flagBit(1); err != nil {
			return err
		}
	} else {
		if err := p.flagBit(0); err != nil {
			return err
		}
		if err := p.flagBit(1); err != nil {
			return err
		}
	}
	p.numHuf = 0
	p.nlzb += 16
	if p.nlzb > 0xff {
		p.nlzb, p.nhfb = 0x90, p.nhfb>>1
	}
	base := length - 3
	if dist >= p.maxDist3 {
		base--
	}
	if dist <= 256 {
		base -= 8
	}
	avr2 := p.avrLn2
	switch {
	case p.avrLn2 >= 122:
		code, bits, ok := rar15Code(rar15StartL2, rar15DecL2, rar15PosL2, base)
		if !ok {
			return fmt.Errorf("the length %d is past its table", base)
		}
		p.w.write(code, bits)
	case p.avrLn2 >= 64:
		code, bits, ok := rar15Code(rar15StartL1, rar15DecL1, rar15PosL1, base)
		if !ok {
			return fmt.Errorf("the length %d is past its table", base)
		}
		p.w.write(code, bits)
	case base < 0x100:
		p.w.write(base, 16)
	default:
		return fmt.Errorf("the length %d needs a table the average does not choose", base)
	}
	p.avrLn2 += base
	p.avrLn2 -= p.avrLn2 >> 5
	place, err := p.distancePlace(dist >> 7)
	if err != nil {
		return err
	}
	hi := uint32(p.chSetB[place] >> 8)
	if hi != dist>>7 {
		return fmt.Errorf("the distance %d is not the one its place holds", dist)
	}
	p.avrPlcB += uint32(place)
	p.avrPlcB -= p.avrPlcB >> 8
	p.w.write(dist&0x7f, 7)
	for {
		cur := uint32(p.chSetB[place])
		next := p.ntoPlB[byte(cur)]
		p.ntoPlB[byte(cur)]++
		cur++
		if cur&0xff == 0 {
			corrHuff(&p.chSetB, &p.ntoPlB)
			continue
		}
		p.chSetB[place], p.chSetB[next] = p.chSetB[next], uint16(cur)
		break
	}
	avr3 := p.avrLn3
	if base != 1 && base != 4 {
		if base == 0 && dist <= p.maxDist3 {
			p.avrLn3++
			p.avrLn3 -= p.avrLn3 >> 8
		} else if p.avrLn3 > 0 {
			p.avrLn3--
		}
	}
	if avr3 > 0xb0 || p.avrPlc >= 0x2a00 && avr2 < 0x40 {
		p.maxDist3 = 0x7f00
	} else {
		p.maxDist3 = 0x2001
	}
	p.oldDist[p.oldDistPtr], p.oldDistPtr = uint64(dist), (p.oldDistPtr+1)&3
	p.lastLen, p.lastDist = length, uint64(dist)
	p.pos += int(length)
	return nil
}

// distancePlace is the place of the distance, whose high byte of the
// set it keeps the distances in says how far back it is.
func (p *rar15Packer) distancePlace(hi uint32) (int, error) {
	place := slices.IndexFunc(p.chSetB[:], func(c uint16) bool { return uint32(c>>8) == hi })
	if place < 0 {
		return 0, errors.New("no place holds the distance")
	}
	var start uint32
	var dec, pos []uint32
	switch {
	case p.avrPlcB > 0x28ff:
		start, dec, pos = rar15StartHF2, rar15DecHF2, rar15PosHF2
	case p.avrPlcB > 0x6ff:
		start, dec, pos = rar15StartHF1, rar15DecHF1, rar15PosHF1
	default:
		start, dec, pos = rar15StartHF0, rar15DecHF0, rar15PosHF0
	}
	code, bits, ok := rar15Code(start, dec, pos, uint32(place))
	if !ok {
		return 0, fmt.Errorf("the distance place %d is past its table", place)
	}
	p.w.write(code, bits)
	return place, nil
}

// shortMatch15 codes a match of two to ten bytes at a distance of the
// 256 before it, its length one of the codes of its own.
func (p *rar15Packer) shortMatch15(dist, length uint32) error {
	if err := p.flagBit(0); err != nil {
		return err
	}
	if err := p.flagBit(0); err != nil {
		return err
	}
	base := length - 2
	if base > 8 {
		return errors.New("a length past the short codes")
	}
	p.numHuf = 0
	var xor, bits uint32
	if p.avrLn1 < 37 {
		xor = rar15ShortXor1[base]
		if base == 1 {
			bits = p.buf60 + 3
		} else {
			bits = rar15ShortLen1[base]
		}
	} else {
		xor = rar15ShortXor2[base]
		if base == 3 {
			bits = p.buf60 + 3
		} else {
			bits = rar15ShortLen2[base]
		}
	}
	p.w.write(xor>>(8-bits), uint(bits))
	p.avrLn1 += base
	p.avrLn1 -= p.avrLn1 >> 4
	place := slices.IndexFunc(p.chSetA[:], func(c uint16) bool { return uint32(c) == dist-1 })
	if place < 0 {
		return errors.New("no place holds the short distance")
	}
	code, nbits, ok := rar15Code(rar15StartHF2, rar15DecHF2, rar15PosHF2, uint32(place))
	if !ok {
		return fmt.Errorf("the short distance place %d is past its table", place)
	}
	p.w.write(code, nbits)
	cur := uint64(p.chSetA[place])
	if place--; place != -1 {
		p.chSetA[place+1], p.chSetA[place] = p.chSetA[place], uint16(cur)
	}
	p.oldDist[p.oldDistPtr], p.oldDistPtr = cur+1, (p.oldDistPtr+1)&3
	p.lastLen, p.lastDist = length, cur+1
	p.pos += int(length)
	return nil
}

// rar15Code is the code of value v in one of RAR 1.5's tables, and how
// many bits of it go in the stream.
func rar15Code(start uint32, dec, pos []uint32, v uint32) (uint32, uint, bool) {
	for i := range dec {
		s := start + uint32(i)
		var from uint32
		if i > 0 {
			from = dec[i-1]
		}
		if v < pos[s] {
			continue
		}
		code := from + (v-pos[s])<<(16-s)
		if code >= dec[i] {
			continue
		}
		return code >> (16 - s), uint(s), true
	}
	return 0, 0, false
}

// rar15Words are the ops a test RAR 1.5 file packs: literals, matches
// its long codes take a length and distance slot for, and matches its
// short codes take one of the last 256 distances for.
func rar15Words() []rarOp {
	var ops []rarOp
	literals := func(s string) {
		for _, c := range []byte(s) {
			ops = append(ops, rarLiteral(c))
		}
	}
	const words = "the quick brown fox jumps over the lazy dog. "
	literals(words)
	ops = append(ops, rarMatch(uint32(len(words)), uint32(len(words))))
	literals("and g")
	ops = append(ops, rarMatch(9, 4), rarMatch(uint32(len(words))+3, 6))
	literals(" hi")
	ops = append(ops, rarMatch(3, 2), rarMatch(uint32(len(words)), 3))
	return ops
}

// rar15Distances are ops whose matches are distances of both of RAR
// 1.5's kinds, one of them past the byte its place holds.
func rar15Distances() []rarOp {
	var ops []rarOp
	for i := range 400 {
		ops = append(ops, rarLiteral(byte('a'+i%26)))
	}
	return append(ops, rarMatch(300, 40), rarMatch(120, 6), rarMatch(300, 12), rarMatch(5, 3))
}

// TestExtractReadsRar1#5sCompression reads what RAR 1.5's coder writes.
func TestExtractReadsRar1sCompression(t *testing.T) {
	for name, ops := range map[string][]rarOp{
		"words":     rar15Words(),
		"literals":  {rarLiteral('a'), rarLiteral('b'), rarLiteral('c'), rarLiteral('a'), rarLiteral('b')},
		"stational": append(slices.Repeat([]rarOp{rarLiteral('x')}, 40), rarLiteral('y')),
		"distances": rar15Distances(),
	} {
		t.Run(name, func(t *testing.T) {
			plain := rarPlain(t, nil, ops)
			packed := rar15Packed(t, ops)[0]
			got, err := rarExtracted(t, rarOf(t, rarSolidFile("words.txt", rar4Version15, 0x33, 0, packed, plain)), "words.txt")
			if err != nil {
				t.Fatal(err)
			}
			if got != string(plain) {
				t.Errorf("extracted %q, want %q", got, plain)
			}
		})
	}
}

// TestExtractReadsRar1#5sSolidFiles reads a solid stream of RAR 1.5's
// files, which the archive's main header marks and the file after the
// first goes on with.
func TestExtractReadsRar1sSolidFiles(t *testing.T) {
	const words = "a solid stream of rar 1.5 files. "
	var one []rarOp
	for _, c := range []byte(words) {
		one = append(one, rarLiteral(c))
	}
	plainOne := rarPlain(t, nil, one)
	two := []rarOp{rarMatch(uint32(len(words)), uint32(len(words)))}
	plainTwo := rarPlain(t, plainOne, two)
	packed := rar15Packed(t, one, two)
	data := rarOf(t,
		rarSolidFile("one.txt", rar4Version15, 0x33, 0, packed[0], plainOne),
		rarSolidFile("two.txt", rar4Version15, 0x33, rar4Solid, packed[1], plainTwo),
	)
	got := treeOf(t, extractAll(t, put(t, "solid15.rar", data)))
	if got["one.txt"] != "-rw-r--r-- "+string(plainOne) || got["two.txt"] != "-rw-r--r-- "+string(plainTwo) {
		t.Errorf("extracted %v", got)
	}
}

func TestRar1sCompressionFailsAsItShould(t *testing.T) {
	ops := rar15Words()
	plain := rarPlain(t, nil, ops)
	packed := rar15Packed(t, ops)[0]
	data := rarOf(t, rarSolidFile("words.txt", rar4Version15, 0x33, 0, packed, plain))
	if _, err := rarExtracted(t, data[:len(data)-10], "words.txt"); !errors.Is(err, ErrCorrupt) {
		t.Errorf("cut short: %v, want ErrCorrupt", err)
	}
	longer := rarOf(t, rarSolidFile("words.txt", rar4Version15, 0x33, 0, packed, append(plain, []byte("more")...)))
	if _, err := rarExtracted(t, longer, "words.txt"); !errors.Is(err, ErrCorrupt) {
		t.Errorf("a size past its data: %v, want ErrCorrupt", err)
	}
}

// rar20EncryptBlock is a block of RAR 2.0's data as its packer writes
// it, and the key moved on with it, the cipher transcribed from the
// format's description rather than from the reader above.
func rar20EncryptBlock(key *rarOldKey, block []byte) {
	word := func(b []byte) uint32 { return binary.LittleEndian.Uint32(b) }
	a, b := word(block[0:])^key.key20[0], word(block[4:])^key.key20[1]
	c, d := word(block[8:])^key.key20[2], word(block[12:])^key.key20[3]
	for i := range 32 {
		sub := func(v uint32) uint32 {
			return uint32(key.subst[byte(v)]) | uint32(key.subst[byte(v>>8)])<<8 |
				uint32(key.subst[byte(v>>16)])<<16 | uint32(key.subst[byte(v>>24)])<<24
		}
		ta := a ^ sub(c+(d<<11|d>>21)^key.key20[i&3])
		tb := b ^ sub(d^(c<<17|c>>15)+key.key20[i&3])
		a, b, c, d = c, d, ta, tb
	}
	binary.LittleEndian.PutUint32(block[0:], c^key.key20[0])
	binary.LittleEndian.PutUint32(block[4:], d^key.key20[1])
	binary.LittleEndian.PutUint32(block[8:], a^key.key20[2])
	binary.LittleEndian.PutUint32(block[12:], b^key.key20[3])
	for i := 0; i < 16; i += 4 {
		key.key20[0] ^= crc32.IEEETable[block[i]]
		key.key20[1] ^= crc32.IEEETable[block[i+1]]
		key.key20[2] ^= crc32.IEEETable[block[i+2]]
		key.key20[3] ^= crc32.IEEETable[block[i+3]]
	}
}

// rar20Encrypted is data as RAR 2.0's encryption wrote it, padding the
// last block.
func rar20Encrypted(data []byte, password string) []byte {
	block := make([]byte, (len(data)+15)/16*16)
	copy(block, data)
	key := newRarOldKey(rarCrypt20, password)
	for i := 0; i < len(block); i += 16 {
		rar20EncryptBlock(key, block[i:])
	}
	return block
}

// rar15Encrypted is data as RAR 1.5's encryption wrote it, a stream
// cipher the stream's own keys move on, transcribed from the format's
// description.
func rar15Encrypted(data []byte, password string) []byte {
	key := newRarOldKey(rarCrypt15, password)
	out := make([]byte, len(data))
	for i, b := range data {
		key.key15[0] += 0x1234
		t := crc32.IEEETable[(key.key15[0]&0x1fe)>>1]
		key.key15[1] ^= uint16(t)
		key.key15[2] -= uint16(t >> 16)
		key.key15[0] ^= key.key15[2]
		key.key15[3] = key.key15[3]>>1 | key.key15[3]<<15
		key.key15[3] ^= key.key15[1]
		key.key15[3] = key.key15[3]>>1 | key.key15[3]<<15
		key.key15[0] ^= key.key15[3]
		out[i] = b ^ byte(key.key15[0]>>8)
	}
	return out
}

// TestEncryptedRar1sAndRar2sFilesOpenWithTheirPasswordAlone reads what
// RAR 1.5's and RAR 2.0's encryption wrote, which keeps no password
// check and fails a wrong one at the file's checksum.
// TestExtractReadsRar2sTablesThatTrail reads a solid stream whose next
// file's tables the file before it ends with, which leaves that file no
// tables of its own.
func TestExtractReadsRar2sTablesThatTrail(t *testing.T) {
	const words = "the quick brown fox jumps over  "
	var one []rarOp
	for _, c := range []byte(words) {
		one = append(one, rarLiteral(c))
	}
	one = append(one, rarMatch(uint32(len(words)), uint32(len(words))))
	plainOne := rarPlain(t, nil, one)
	two := []rarOp{rarMatch(uint32(len(words)), uint32(len(words)))}
	plainTwo := rarPlain(t, plainOne, two)
	p := &rar20Packer{}
	first, second := rar20Trailing(t, p, one, two)
	data := rarOf(t,
		rarSolidFile("one.txt", rar4Version20, 0x33, 0, first, plainOne),
		rarSolidFile("two.txt", rar4Version20, 0x33, rar4Solid, second, plainTwo),
	)
	got := treeOf(t, extractAll(t, put(t, "trailing.rar", data)))
	if got["one.txt"] != "-rw-r--r-- "+string(plainOne) || got["two.txt"] != "-rw-r--r-- "+string(plainTwo) {
		t.Errorf("extracted %v", got)
	}
}

// TestExtractReadsRar2sLongDistances reads matches at distances of the
// slots the length after them adds to.
func TestExtractReadsRar2sLongDistances(t *testing.T) {
	var ops []rarOp
	for i := range 9000 {
		ops = append(ops, rarLiteral(byte('a'+i%26)))
	}
	ops = append(ops, rarMatch(8000, 30), rarMatch(8999, 20), rarMatch(400, 12), rarMatch(9, 3))
	plain := rarPlain(t, nil, ops)
	got, err := rarExtracted(t, rarOf(t, rarSolidFile("words.txt", rar4Version20, 0x33, 0, rar20Packed(t, &rar20Packer{}, false, ops), plain)), "words.txt")
	if err != nil {
		t.Fatal(err)
	}
	if got != string(plain) {
		t.Errorf("extracted %d of %d bytes that do not match", len(got), len(plain))
	}
}

func TestEncryptedRar1sAndRar2sFilesOpenWithTheirPasswordAlone(t *testing.T) {
	ops20 := rar20Words()
	plain20 := rarPlain(t, nil, ops20)
	packed20 := rar20Packed(t, &rar20Packer{}, false, ops20)
	ops15 := rar15Words()
	plain15 := rarPlain(t, nil, ops15)
	packed15 := rar15Packed(t, ops15)[0]
	cases := map[string]struct {
		version       byte
		method        byte
		plain, packed []byte
	}{
		"rar15":       {rar4Version15, 0x33, plain15, rar15Encrypted(packed15, "secret")},
		"rar20":       {rar4Version20, 0x33, plain20, rar20Encrypted(packed20, "secret")},
		"rar20 store": {rar4Version20, rar4Store, plain20[:64], rar20Encrypted(plain20[:64], "secret")},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			data := rarOf(t, rarSolidFile("words.txt", c.version, c.method, rar4Encrypted, c.packed, c.plain))
			path := put(t, "enc.rar", data)
			dir, err := extractWith(t, path, "secret")
			if err != nil {
				t.Fatalf("with its password: %v", err)
			}
			if got, err := os.ReadFile(filepath.Join(dir, "words.txt")); err != nil || !bytes.Equal(got, c.plain) {
				t.Errorf("with its password: %q, %v", got, err)
			}
			for password, want := range map[string]error{"": ErrEncrypted, "wrong": ErrPassword, "Secret": ErrPassword} {
				if _, err := extractWith(t, path, password); !errors.Is(err, want) {
					t.Errorf("password %q: %v, want %v", password, err, want)
				}
			}
		})
	}
}

// TestExtractReadsRar1sAndRar2sPasswordedArchives reads files of a
// passworded pre-3.0 archive, each decrypted with the cipher its unpack
// version implies rather than with AES; its headers, which RAR 1.5 and
// 2.x encrypt none of, stay in the clear.
func TestExtractReadsRar1sAndRar2sPasswordedArchives(t *testing.T) {
	plain := []byte("0123456789abcdef")
	for name, c := range map[string]struct {
		version byte
		cipher  func([]byte, string) []byte
	}{
		"rar15": {rar4Version15, rar15Encrypted},
		"rar20": {rar4Version20, rar20Encrypted},
		"rar26": {rar4Version26, rar20Encrypted},
	} {
		t.Run(name, func(t *testing.T) {
			file := rarSolidFile("words.txt", c.version, rar4Store, rar4Encrypted, c.cipher(plain, "secret"), plain)
			data := rarOf(t, file)
			got, err := rarExtractedWith(t, data, "secret", "words.txt")
			if err != nil {
				t.Fatal(err)
			}
			if got != string(plain) {
				t.Errorf("extracted %q, want %q", got, plain)
			}
			for password, want := range map[string]error{"": ErrEncrypted, "wrong": ErrPassword} {
				if _, err := rarExtractedWith(t, data, password, "words.txt"); !errors.Is(err, want) {
					t.Errorf("password %q: %v, want %v", password, err, want)
				}
			}
		})
	}
}

// TestExtractReadsRar3sPasswordedArchives reads a RAR 3.0 archive whose
// main header says its headers are encrypted: each header block is a
// salt and AES ciphertext, decrypted with the archive's password alone.
func TestExtractReadsRar3sPasswordedArchives(t *testing.T) {
	plain := []byte("0123456789abcdef")
	data := rarOfMain(t, rar4MainEncrypted, rar3HeaderBlocks(t, "secret"),
		rarSolidFile("words.txt", rar4Version29, rar4Store, 0, plain, plain))
	got, err := rarExtractedWith(t, data, "secret", "words.txt")
	if err != nil {
		t.Fatal(err)
	}
	if got != string(plain) {
		t.Errorf("extracted %q, want %q", got, plain)
	}
	for password, want := range map[string]error{"": ErrEncrypted, "wrong": ErrPassword} {
		if _, err := rarExtractedWith(t, data, password, "words.txt"); !errors.Is(err, want) {
			t.Errorf("password %q: %v, want %v", password, err, want)
		}
	}
}

// TestRar3sPasswordedHeadersAreNotReadInTheClear reads a passworded
// archive whose first header block would read as a header in the clear
// as an archive whose headers are encrypted: from RAR 3.0 on the flag
// means AES, so a block that reads in the clear is a wrong password's.
func TestRar3sPasswordedHeadersAreNotReadInTheClear(t *testing.T) {
	plain := []byte("0123456789abcdef")
	data := rarOfMain(t, rar4MainEncrypted, rarClear,
		rarSolidFile("words.txt", rar4Version20, rar4Store, 0, plain, plain))
	if _, err := rarExtractedWith(t, data, "secret", "words.txt"); !errors.Is(err, ErrPassword) {
		t.Errorf("with a password: %v, want ErrPassword", err)
	}
	if _, err := rarExtractedWith(t, data, "", "words.txt"); !errors.Is(err, ErrEncrypted) {
		t.Errorf("without one: %v, want ErrEncrypted", err)
	}
}

// TestRar1sDamagedHeaderBlocksFailAsCorrupt reads an archive whose
// first header block is damaged: RAR 1.5's and 2.x's headers are in the
// clear, so the damage is a corrupt archive's, never an encrypted one's.
func TestRar1sDamagedHeaderBlocksFailAsCorrupt(t *testing.T) {
	plain := []byte("0123456789abcdef")
	data := rarOf(t, rarSolidFile("words.txt", rar4Version20, rar4Store, rar4Encrypted, rar20Encrypted(plain, "secret"), plain))
	for _, at := range []int{rarFirstBlock + 3, rarFirstBlock + 10, rarFirstBlock + 20} {
		damaged := bytes.Clone(data)
		damaged[at] ^= 0xff
		for _, password := range []string{"", "secret"} {
			if _, err := rarExtractedWith(t, damaged, password, "words.txt"); !errors.Is(err, ErrCorrupt) {
				t.Errorf("a header block damaged at %d, password %q: %v, want ErrCorrupt", at, password, err)
			}
		}
	}
}

// TestRar3sDamagedHeaderBlocksFailAsCorrupt reads a passworded archive
// whose first header block is cut short: its salt, which is read before
// the password is, and its AES blocks' lengths, which show past it.
func TestRar3sDamagedHeaderBlocksFailAsCorrupt(t *testing.T) {
	plain := []byte("0123456789abcdef")
	data := rarOfMain(t, rar4MainEncrypted, rar3HeaderBlocks(t, "secret"),
		rarSolidFile("words.txt", rar4Version29, rar4Store, 0, plain, plain))
	for _, cut := range []int{rarFirstBlock + 4, rarFirstBlock + rar4SaltSize + 8, rarFirstBlock + rar4SaltSize + aes.BlockSize + 3} {
		if _, err := rarExtractedWith(t, data[:cut], "secret", "words.txt"); !errors.Is(err, ErrCorrupt) {
			t.Errorf("a header block cut at %d: %v, want ErrCorrupt", cut-rarFirstBlock, err)
		}
	}
	if _, err := rarExtractedWith(t, data[:rarFirstBlock+4], "", "words.txt"); !errors.Is(err, ErrCorrupt) {
		t.Errorf("a salt cut short without a password: %v, want ErrCorrupt", err)
	}
}

// TestRar1sPasswordedArchivesFailAsTheyShould reads the archives of
// RAR 1.3's and 1.4's format, which lys reads no cipher of: a
// passworded file names its cipher, and a file of another method the
// unpack version, stored or packed.
func TestRar1sPasswordedArchivesFailAsTheyShould(t *testing.T) {
	plain := []byte("0123456789abcdef")
	for name, method := range map[string]byte{
		"stored": rar4Store,
		"packed": 0x33,
	} {
		file := rarSolidFile("words.txt", rar4Version13, method, rar4Encrypted, plain, plain)
		if _, err := rarExtractedWith(t, rarOf(t, file), "secret", "words.txt"); !errors.Is(err, ErrUnsupported) || !strings.Contains(err.Error(), "cipher") {
			t.Errorf("a passworded %s file: %v, want ErrUnsupported naming its cipher", name, err)
		}
		file.flags = 0
		if _, err := rarExtracted(t, rarOf(t, file), "words.txt"); !errors.Is(err, ErrUnsupported) || !strings.Contains(err.Error(), "13") {
			t.Errorf("a %s file: %v, want ErrUnsupported naming 13", name, err)
		}
	}
	rar20 := rarSolidFile("words.txt", rar4Version20, rar4Store, rar4Encrypted, rar20Encrypted(plain, "secret"), plain)
	for password, want := range map[string]error{"": ErrEncrypted, "wrong": ErrPassword} {
		if _, err := rarExtractedWith(t, rarOf(t, rar20), password, "words.txt"); !errors.Is(err, want) {
			t.Errorf("password %q: %v, want %v", password, err, want)
		}
	}
}

// TestRar1sFilesBehindRar3sPasswordedHeadersNameTheirVersion reads a
// RAR 1.3 or 1.4 file behind a main header whose flag encrypts the
// headers with AES, in the order unrar meets them: the header blocks
// need the password before the file's version can be read, and once
// they decrypt the file names its version or its cipher, never the
// headers' encryption.
func TestRar1sFilesBehindRar3sPasswordedHeadersNameTheirVersion(t *testing.T) {
	plain := []byte("0123456789abcdef")
	for name, c := range map[string]struct {
		method byte
		flags  uint16
		names  string
	}{
		"stored":            {rar4Store, 0, "13"},
		"packed":            {0x33, 0, "13"},
		"passworded stored": {rar4Store, rar4Encrypted, "cipher"},
		"passworded packed": {0x33, rar4Encrypted, "cipher"},
	} {
		t.Run(name, func(t *testing.T) {
			data := rarOfMain(t, rar4MainEncrypted, rar3HeaderBlocks(t, "secret"),
				rarSolidFile("words.txt", rar4Version13, c.method, c.flags, plain, plain))
			_, err := rarExtractedWith(t, data, "secret", "words.txt")
			if !errors.Is(err, ErrUnsupported) || errors.Is(err, ErrEncrypted) || errors.Is(err, ErrPassword) || !strings.Contains(err.Error(), c.names) {
				t.Errorf("with its password: %v, want ErrUnsupported naming %s", err, c.names)
			}
			for password, want := range map[string]error{"": ErrEncrypted, "wrong": ErrPassword} {
				if _, err := rarExtractedWith(t, data, password, "words.txt"); !errors.Is(err, want) {
					t.Errorf("password %q: %v, want %v", password, err, want)
				}
			}
		})
	}
}

// TestRar2sAudioWeightsFallToSeventeenBelow codes a channel whose
// prediction errs least, again and again, with the weight of the last
// difference lowered: RAR 2.0 lowers a weight while it is at least -16,
// so it reaches -17, and the samples after it are what that weight
// predicts.
func TestRar2sAudioWeightsFallToSeventeenBelow(t *testing.T) {
	var samples []rar20AudioSample
	for i := range 1280 {
		samples = append(samples, rar20AudioSample{delta: []int{30, 122}[i%2]})
	}
	var state rar20AudioState
	delta := 0
	for _, s := range samples {
		_, delta = state.audio(s.delta, delta)
	}
	if state.k[0] != -17 {
		t.Fatalf("the samples leave the first weight at %d, want -17", state.k[0])
	}
	plain := rar20AudioPlain(t, 1, samples)
	got, err := rarExtracted(t, rarOf(t, rarSolidFile("audio.raw", rar4Version20, 0x33, 0, rar20AudioPacked(t, 1, samples), plain)), "audio.raw")
	if err != nil {
		t.Fatal(err)
	}
	if got != string(plain) {
		t.Errorf("extracted %d bytes that do not match, want %d", len(got), len(plain))
	}
}

// The files SharpCompress packed into its RAR 1.5 and 2.0 fixtures, as
// its tests hold them: an executable, a JPEG and a text of CRLF lines.
const (
	sharpExeSum  = "8557928804f57ecc340b3bb38b095a3607474ec8deb0076f316fcfe02b562106"
	sharpJpegSum = "b251c7501fb0f55dd4a92feabe0a6f5733bc40a02679498155fae9b30138fc53"
	sharpTextSum = "4d581d93d369f6e1c9b295ff38d82dabd577f927dfaf0c35818c015c85e322d9"
)

// sharpTree is the tree of SharpCompress's RAR 2.0 fixtures.
func sharpTree() map[string]string {
	return map[string]string{
		"exe": "dir -rwxr-xr-x", "exe/test.exe": "-rw-r--r-- " + sharpExeSum,
		"jpg": "dir -rwxr-xr-x", "jpg/test.jpg": "-rw-r--r-- " + sharpJpegSum,
		"тест.txt": "-rw-r--r-- " + sharpTextSum,
	}
}

// rars154ReadmeSum is the SHA-256 of the README.md WinRAR 1.54 packed
// into the fixtures rars carries, as its expected/README.md holds it.
const rars154ReadmeSum = "f3d51f2d627fdb20b876e61f9e7772d7b8bf869ca03aeea49d8a9b3153de6eff"

// rars154Docs is the tree of rars's WinRAR 1.54 text corpus, each file's
// SHA-256 as rars's research repository lists it.
func rars154Docs() map[string]string {
	return map[string]string{
		"ARCH~Y3X.MD": "-rw-r--r-- a3d263d847b52b0441a81ddd5f85084a3a6c4be85e51573e6d37dbd4bca8d61d",
		"CRC3~F4U.MD": "-rw-r--r-- 3b7d4254e9f6cbcf6f335ea0cc4edb4d74d568ce2e0bec96968d58f0d6ad0f39",
		"ENCR~BXO.MD": "-rw-r--r-- 87402af869a8c6104c45218156de72138cb5bf4b89c40048dad31f7970872614",
		"FILT~XX0.MD": "-rw-r--r-- c6c00a82d26c0e2558b08cbf3ae0c165ce45814bfaae25d4369dcddf335315be",
		"HUFF~BID.MD": "-rw-r--r-- 43614d72283a318837b8b8c617294a18b022caa015b4401cfaf4bfc9d9b64fa5",
		"IMPL~KS0.MD": "-rw-r--r-- 5669606badd038adde14f185deb90b8b3c843a5acb4453a0147971584179f05b",
		"INTE~BSL.MD": "-rw-r--r-- dfbb6838bd77a80aef202fc580b2bd55b4937db33d68e8ea75f60aa0db2ad663",
		"LZ_M~HYW.MD": "-rw-r--r-- 7820933b60e593d695d793bc1c8c8e65ebaf0f9055970ad734534396d96fcf5a",
		"PATH~EJS.MD": "-rw-r--r-- 52122eed1556fe7e4a29ac2d525d044cd4bd793065e9b9725f52fb4c4f271c87",
		"PPMD~D4Q.MD": "-rw-r--r-- 602a686462992646583d69794d36927dabf43ea088633d3734a4c87520f4f0e7",
		"RAR1~FHU.MD": "-rw-r--r-- d3f32d4f20b5ea64ad5debd76643d421c07ba8b53780df94acbb7358aa19cfe5",
		"RAR1~OEK.MD": "-rw-r--r-- eb6e6b0812df6da30816951d089e34aa31e5e2a8b6a30fb9a8bd88aadf12548c",
		"RAR5~YP0.MD": "-rw-r--r-- c736a94051e8168581af47e5838e2ae190aaf7ef7c61fcdb3c64ebf8f6873ad8",
		"RARV~0F3.MD": "-rw-r--r-- db274b0e9a751f83299982ceacb2ba7004c5a54d32fbe11f93323e5db58a208d",
		"README.md":   "-rw-r--r-- " + rars154ReadmeSum,
		"READ~0WB.MD": "-rw-r--r-- 83e6e9a5f17a99c242b021552c7f22971c89267f820b78c80a81ef2b0de6cc83",
		"TEST~FAD.MD": "-rw-r--r-- 02956ad935e2445f1fce2773dc43462f25b1f38ad87774cbfff5d1327b95fabf",
	}
}

func TestExtractReadsArchivesRar15And2xWrote(t *testing.T) {
	cases := map[string]map[string]string{
		"rar15-sharpcompress.rar": {
			"EXE": "dir -rwxr-xr-x", "EXE/TEST.EXE": "-rw-r--r-- " + sharpExeSum,
			"JPG": "dir -rwxr-xr-x", "JPG/TEST.JPG": "-rw-r--r-- " + sharpJpegSum,
			"TECT.TXT": "-rw-r--r-- " + sharpTextSum,
		},
		"rar15-comment-rarfile.rar":   {"FILE1.TXT": "-rw-r--r-- foooo\r\n", "FILE2.TXT": "-rw-r--r-- baaaar\r\n"},
		"rar15-doc-rars.rar":          rars154Docs(),
		"rar20-sharpcompress.rar":     sharpTree(),
		"rar20-vol-sharpcompress.rar": sharpTree(),
		"rar20-vol-sharpcompress.r03": sharpTree(),
		"rar20-unix-rarfile.rar":      {"file.txt": "-rw-rw-r-- foo\n"},
	}
	for name, want := range cases {
		t.Run(name, func(t *testing.T) {
			sameTree(t, summed(t, extractAll(t, filepath.Join("testdata", name))), want)
		})
	}
}

// TestExtractDecryptsWhatRar15And2xEncrypted reads RAR 2.02's own
// encrypted archive, and RAR 1.5's cipher over a stream WinRAR 1.54
// packed, which rars encrypted and RAR 3.93 tests as sound.
func TestExtractDecryptsWhatRar15And2xEncrypted(t *testing.T) {
	for name, want := range map[string]map[string]string{
		"rar20-enc-rarfile.rar": {"FILE1.TXT": "-rw-r--r-- file1\r\n", "FILE2.TXT": "-rw-r--r-- file2\r\n"},
		"rar15-enc-rars.rar":    {"README.md": "-rw-r--r-- " + rars154ReadmeSum},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join("testdata", name)
			dir, err := extractWith(t, path, "password")
			if err != nil {
				t.Fatal(err)
			}
			sameTree(t, summed(t, dir), want)
			for password, want := range map[string]error{"": ErrEncrypted, "wrong": ErrPassword} {
				if _, err := extractWith(t, path, password); !errors.Is(err, want) {
					t.Errorf("password %q: %v, want %v", password, err, want)
				}
			}
		})
	}
}

// TestExtractReadsRar3sAuthenticityBlock reads an archive RAR 3.93
// signed, whose authenticity record is a subblock its header's CRC
// covers whole, and fails when the record is damaged.
func TestExtractReadsRar3sAuthenticityBlock(t *testing.T) {
	path := filepath.Join("testdata", "rar3-av-ssokolow.rar")
	sameTree(t, summed(t, extractAll(t, path)), map[string]string{"testfile.txt": "-rw-r--r-- Testing 123\n"})
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := extractWith(t, put(t, "av.rar", flip(data, 200)), ""); !errors.Is(err, ErrCorrupt) {
		t.Errorf("the authenticity record damaged: %v, want ErrCorrupt", err)
	}
}

// TestArchivesRar15And2xWroteFailAsTheyShould damages the fixtures where
// their CRCs cover them: a file's packed data, a file header's name
// before its comment, a main header's fields before its comment and a
// Unix owner subblock's data; and takes the last volume away.
func TestArchivesRar15And2xWroteFailAsTheyShould(t *testing.T) {
	for _, c := range []struct {
		name string
		at   int
	}{
		{"rar15-sharpcompress.rar", 99 + 9000},
		{"rar20-sharpcompress.rar", 134 + 9000},
		{"rar15-comment-rarfile.rar", 85},
		{"rar15-doc-rars.rar", 63 + 9000},
		{"rar20-enc-rarfile.rar", 15},
		{"rar20-unix-rarfile.rar", 97},
	} {
		data, err := os.ReadFile(filepath.Join("testdata", c.name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := extractWith(t, put(t, c.name, flip(data, c.at)), "password"); !errors.Is(err, ErrCorrupt) {
			t.Errorf("%s damaged at %d: %v, want ErrCorrupt", c.name, c.at, err)
		}
	}
	dir := t.TempDir()
	for _, n := range []string{"rar", "r00", "r01", "r02", "r03", "r04"} {
		data, err := os.ReadFile(filepath.Join("testdata", "rar20-vol-sharpcompress."+n))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "rar20-vol-sharpcompress."+n), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	a, err := Open(filepath.Join(dir, "rar20-vol-sharpcompress.rar"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = a.Close() }()
	err = Extract(context.Background(), a, t.TempDir(), Options{Limits: DefaultLimits, Free: 1 << 40})
	if !errors.Is(err, ErrMissingVolume) || !strings.Contains(err.Error(), "rar20-vol-sharpcompress.r05") {
		t.Errorf("a missing volume: %v, want ErrMissingVolume naming rar20-vol-sharpcompress.r05", err)
	}
}

// rar2AuthenticityBlock is an old authenticity or signature block as
// RAR 2.x writes it: its fields, then the record, with the header's CRC
// over no more than the type, flags, size and the next eight bytes, the
// way WinRAR 2.90 sums its signature block.
func rar2AuthenticityBlock(t *testing.T, typ byte, flags uint16) []byte {
	t.Helper()
	const prefix = 13
	var body []byte
	switch typ {
	case rar4HeadAV:
		body = append([]byte{rar4Version20, 0, 1}, binary.LittleEndian.AppendUint32(nil, 0x1234abcd)...)
	case rar4HeadSign:
		name := "test.rar"
		body = binary.LittleEndian.AppendUint32(nil, 0x2d3c4b5a)
		body = binary.LittleEndian.AppendUint16(body, uint16(len(name)))
		body = binary.LittleEndian.AppendUint16(body, 0)
		body = append(body, name...)
	}
	for i := range 0xa7 {
		body = append(body, byte(i*29+7))
	}
	b := rarTestBlock(typ, flags, body)
	whole := binary.LittleEndian.Uint16(b)
	binary.LittleEndian.PutUint16(b, uint16(crc32.ChecksumIEEE(b[2:2+prefix])))
	if binary.LittleEndian.Uint16(b) == whole {
		t.Fatalf("block %#x: its prefix sums as its whole header does", typ)
	}
	return b
}

// rar2SignedArchive is a RAR 2.x archive of two stored files with the
// block of type typ and flags between them, and where the second file's
// header starts after it.
func rar2SignedArchive(t *testing.T, typ byte, flags uint16) ([]byte, int) {
	t.Helper()
	one, two := []byte("first file\n"), []byte("second file\n")
	data := rarOf(t,
		rarSolidFile("one.txt", rar4Version20, rar4Store, 0, one, one),
		rarSolidFile("two.txt", rar4Version20, rar4Store, 0, two, two))
	at := rarFirstBlock + rar4FileHeader + len("one.txt") + len(one)
	block := rar2AuthenticityBlock(t, typ, flags)
	return slices.Concat(data[:at], block, data[at:]), at + len(block)
}

// TestExtractReadsPastRar2sAuthenticityBlocks reads archives with the
// old authenticity and signature blocks RAR 2.x writes, whose header
// CRCs do not cover the whole header and which unrar sums nothing of,
// damaged record and all; and, as unrar, takes no data to follow one
// whose flags say a long block, though its first four bytes after the
// base header read as a size.
func TestExtractReadsPastRar2sAuthenticityBlocks(t *testing.T) {
	want := map[string]string{"one.txt": "-rw-r--r-- first file\n", "two.txt": "-rw-r--r-- second file\n"}
	for name, typ := range map[string]byte{"authenticity": rar4HeadAV, "signature": rar4HeadSign} {
		t.Run(name, func(t *testing.T) {
			data, next := rar2SignedArchive(t, typ, 0x4000)
			long, _ := rar2SignedArchive(t, typ, 0x4000|rar4LongBlock)
			at := rarFirstBlock + rar4FileHeader + len("one.txt") + len("first file\n")
			if binary.LittleEndian.Uint32(long[at+rar4BaseHeader:]) == 0 {
				t.Fatal("the long block's would-be size is 0")
			}
			for _, c := range []struct {
				what string
				data []byte
			}{
				{"as written", data},
				{"its record damaged", flip(data, next-20)},
				{"flagged a long block", long},
			} {
				t.Run(c.what, func(t *testing.T) {
					dir, err := extractWith(t, put(t, "signed.rar", c.data), "")
					if err != nil {
						t.Fatal(err)
					}
					sameTree(t, treeOf(t, dir), want)
				})
			}
		})
	}
}

// TestRar2sAuthenticityBlocksLeaveOtherHeadersChecked damages the main
// header and the file header after an old authenticity or signature
// block: both still fail their CRC.
func TestRar2sAuthenticityBlocksLeaveOtherHeadersChecked(t *testing.T) {
	for name, typ := range map[string]byte{"authenticity": rar4HeadAV, "signature": rar4HeadSign} {
		t.Run(name, func(t *testing.T) {
			data, next := rar2SignedArchive(t, typ, 0x4000)
			for what, at := range map[string]int{"main header": len(rar4Signature) + 8, "next file header": next + rar4FileHeader} {
				if _, err := extractWith(t, put(t, "signed.rar", flip(data, at)), ""); !errors.Is(err, ErrCorrupt) {
					t.Errorf("the %s damaged: %v, want ErrCorrupt", what, err)
				}
			}
		})
	}
}

func TestRAR29DistanceSlotsFollowTheirBitCounts(t *testing.T) {
	counts := []int{4, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 14, 0, 12}
	var dist uint64
	slot := 0
	for bits, n := range counts {
		for range n {
			if rar29DDecode[slot] != dist || rar29DBits[slot] != uint(bits) {
				t.Fatalf("slot %d is base %d of %d bits, want %d of %d", slot, rar29DDecode[slot], rar29DBits[slot], dist, bits)
			}
			dist += 1 << bits
			slot++
		}
	}
	if slot != rar29DC {
		t.Fatalf("%d slots counted, want %d", slot, rar29DC)
	}
}
