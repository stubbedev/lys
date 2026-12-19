// Package encoding implements the character encodings of the WHATWG Encoding
// Standard that HTML requires: label lookup, byte order mark and <meta>
// sniffing, and decoders from every encoding to UTF-8.
//
// Decoding returns the text together with an [OffsetMap] that maps offsets in
// the decoded text back to offsets in the original bytes.
package encoding

import "unicode/utf8"

//go:generate go run gen/main.go

// Name returns the standard name of the encoding, for example "windows-1252".
func (e Encoding) Name() string { return encodingNames[e] }

// String implements fmt.Stringer.
func (e Encoding) String() string { return e.Name() }

func isWS(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\f' || c == '\r' }

func lower(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + 32
	}
	return c
}

// ForLabel returns the encoding that the label names, after stripping ASCII
// whitespace and folding ASCII case, as the standard's "get an encoding" does.
func ForLabel(label string) (Encoding, bool) {
	b := 0
	e := len(label)
	for b < e && isWS(label[b]) {
		b++
	}
	for e > b && isWS(label[e-1]) {
		e--
	}
	label = label[b:e]
	if len(label) == 0 || len(label) > 40 {
		return 0, false
	}
	var buf [40]byte
	for i := 0; i < len(label); i++ {
		buf[i] = lower(label[i])
	}
	key := buf[:len(label)]
	lo, hi := 0, len(labelTable)
	for lo < hi {
		m := int(uint(lo+hi) >> 1)
		l := labelTable[m].label
		if string(key) == l {
			return labelTable[m].enc, true
		}
		if string(key) < l {
			hi = m
		} else {
			lo = m + 1
		}
	}
	return 0, false
}

// BOM reports the encoding announced by a byte order mark at the start of b
// and the length of the mark; n is 0 when there is none.
func BOM(b []byte) (enc Encoding, n int) {
	switch {
	case len(b) >= 3 && b[0] == 0xEF && b[1] == 0xBB && b[2] == 0xBF:
		return Utf8, 3
	case len(b) >= 2 && b[0] == 0xFE && b[1] == 0xFF:
		return Utf16be, 2
	case len(b) >= 2 && b[0] == 0xFF && b[1] == 0xFE:
		return Utf16le, 2
	}
	return 0, 0
}

// Confidence says how sure the chosen encoding is.
type Confidence uint8

// Confidence levels of the HTML standard's "determining the character encoding".
const (
	Tentative Confidence = iota // a guess a later <meta> may still change
	Certain                     // from a byte order mark or the transport layer
)

// Sniff determines the encoding of an HTML byte stream: a byte order mark,
// then the transport layer's label (empty for none), then the <meta> prescan,
// then windows-1252.
func Sniff(b []byte, transport string) (Encoding, Confidence) {
	e, c, _ := SniffWith(b, SniffOptions{Override: transport})
	return e, c
}

// DefaultPrescanLimit is how many bytes the <meta> prescan reads, as the
// standard says.
const DefaultPrescanLimit = 1024

// SniffOptions are the inputs of "determining the character encoding" other
// than the bytes.
type SniffOptions struct {
	// Override is a label the caller insists on. Certain; below a byte order
	// mark. An unknown label is ignored.
	Override string
	// ContentType is a transport Content-Type header; a charset parameter
	// naming a known encoding is certain, below Override.
	ContentType string
	// Default is the label used when nothing decides (windows-1252 when empty
	// or unknown).
	Default string
	// PrescanLimit is how many bytes the prescan reads; 0 means
	// [DefaultPrescanLimit].
	PrescanLimit int
}

// SniffWith determines the encoding as the standard does before parsing: a
// byte order mark, then the override, then the content type's charset, then
// the <meta> prescan, then the default. bom is the length of the byte order
// mark found (0 for none).
func SniffWith(b []byte, o SniffOptions) (enc Encoding, conf Confidence, bom int) {
	if e, n := BOM(b); n > 0 {
		return e, Certain, n
	}
	if o.Override != "" {
		if e, ok := ForLabel(o.Override); ok {
			return e, Certain, 0
		}
	}
	if o.ContentType != "" {
		if e, ok := ExtractFromContent(o.ContentType); ok {
			return e, Certain, 0
		}
	}
	limit := o.PrescanLimit
	if limit <= 0 {
		limit = DefaultPrescanLimit
	}
	if e, ok := PrescanN(b, limit); ok {
		return e, Tentative, 0
	}
	if o.Default != "" {
		if e, ok := ForLabel(o.Default); ok {
			return e, Tentative, 0
		}
	}
	return Windows1252, Tentative, 0
}

// Prescan runs the standard's prescan of the first 1024 bytes for a <meta>
// that declares an encoding.
func Prescan(b []byte) (Encoding, bool) { return PrescanN(b, DefaultPrescanLimit) }

// PrescanN is [Prescan] reading at most limit bytes.
func PrescanN(b []byte, limit int) (Encoding, bool) {
	if len(b) > limit {
		b = b[:limit]
	}
	i := 0
	n := len(b)
	for i < n {
		if b[i] != '<' {
			i++
			continue
		}
		if hasPrefixFold(b[i:], "<!--") {
			j := i + 2
			found := false
			for j+2 < n+0 && j+2 <= n-1+0 {
				if b[j] == '-' && b[j+1] == '-' && b[j+2] == '>' {
					found = true
					break
				}
				j++
			}
			if !found {
				return 0, false
			}
			i = j + 3
			continue
		}
		if i+5 < n && hasPrefixFold(b[i:], "<meta") && (isWS(b[i+5]) || b[i+5] == '/') {
			i += 5
			var gotPragma bool
			needPragma := 0 // 0 null, 1 true, 2 false
			var charset Encoding
			haveCharset := false
			var seen [3]bool
			for {
				name, val, ni, ok := attribute(b, i)
				i = ni
				if !ok {
					break
				}
				switch name {
				case "http-equiv":
					if !seen[0] {
						seen[0] = true
						if val == "content-type" {
							gotPragma = true
						}
					}
				case "content":
					if !seen[1] {
						seen[1] = true
						if e, ok := ExtractFromContent(val); ok && !haveCharset {
							charset, haveCharset, needPragma = e, true, 1
						}
					}
				case "charset":
					if !seen[2] {
						seen[2] = true
						if e, ok := ForLabel(val); ok {
							charset, haveCharset, needPragma = e, true, 2
						}
					}
				}
			}
			if needPragma == 0 || (needPragma == 1 && !gotPragma) || !haveCharset {
				continue
			}
			if charset == Utf16be || charset == Utf16le {
				charset = Utf8
			}
			if charset == XUserDefined {
				charset = Windows1252
			}
			return charset, true
		}
		if i+1 < n && (isAlpha(b[i+1]) || (b[i+1] == '/' && i+2 < n && isAlpha(b[i+2]))) {
			i++
			if b[i] == '/' {
				i++
			}
			for i < n && !isWS(b[i]) && b[i] != '>' {
				i++
			}
			for {
				_, _, ni, ok := attribute(b, i)
				i = ni
				if !ok {
					break
				}
			}
			continue
		}
		if i+1 < n && (b[i+1] == '!' || b[i+1] == '/' || b[i+1] == '?') {
			for i < n && b[i] != '>' {
				i++
			}
			i++
			continue
		}
		i++
	}
	return 0, false
}

func isAlpha(c byte) bool { return (c|0x20) >= 'a' && (c|0x20) <= 'z' }

func hasPrefixFold(b []byte, p string) bool {
	if len(b) < len(p) {
		return false
	}
	for i := 0; i < len(p); i++ {
		if lower(b[i]) != p[i] {
			return false
		}
	}
	return true
}

// attribute implements the prescan's "get an attribute". Names and values are
// lower-cased. ok is false when there is no further attribute.
func attribute(b []byte, i int) (name, value string, next int, ok bool) {
	n := len(b)
	for i < n && (isWS(b[i]) || b[i] == '/') {
		i++
	}
	if i >= n || b[i] == '>' {
		return "", "", i, false
	}
	var nm, vl []byte
	for {
		if i >= n {
			return "", "", i, false
		}
		c := b[i]
		if c == '=' && len(nm) > 0 {
			i++
			goto value
		}
		if isWS(c) {
			goto spaces
		}
		if c == '/' || c == '>' {
			return string(nm), "", i, true
		}
		nm = append(nm, lower(c))
		i++
	}
spaces:
	for i < n && isWS(b[i]) {
		i++
	}
	if i >= n || b[i] != '=' {
		return string(nm), "", i, i < n
	}
	i++
value:
	for i < n && isWS(b[i]) {
		i++
	}
	if i >= n {
		return "", "", i, false
	}
	if b[i] == '"' || b[i] == '\'' {
		q := b[i]
		i++
		for i < n {
			if b[i] == q {
				return string(nm), string(vl), i + 1, true
			}
			vl = append(vl, lower(b[i]))
			i++
		}
		return "", "", i, false
	}
	if b[i] == '>' {
		return string(nm), "", i, true
	}
	for i < n {
		c := b[i]
		if isWS(c) || c == '>' {
			return string(nm), string(vl), i, true
		}
		vl = append(vl, lower(c))
		i++
	}
	return "", "", i, false
}

// ExtractFromContent implements "algorithm for extracting a character
// encoding from a meta element" for a content attribute value.
func ExtractFromContent(s string) (Encoding, bool) {
	i := 0
	for {
		// find "charset"
		found := -1
		for j := i; j+7 <= len(s); j++ {
			if hasPrefixFold([]byte(s[j:j+7]), "charset") {
				found = j
				break
			}
		}
		if found < 0 {
			return 0, false
		}
		i = found + 7
		for i < len(s) && isWS(s[i]) {
			i++
		}
		if i >= len(s) || s[i] != '=' {
			continue
		}
		i++
		for i < len(s) && isWS(s[i]) {
			i++
		}
		if i >= len(s) {
			return 0, false
		}
		var label string
		if s[i] == '"' || s[i] == '\'' {
			q := s[i]
			j := i + 1
			for j < len(s) && s[j] != q {
				j++
			}
			if j >= len(s) {
				return 0, false
			}
			label = s[i+1 : j]
		} else {
			j := i
			for j < len(s) && !isWS(s[j]) && s[j] != ';' {
				j++
			}
			label = s[i:j]
		}
		return ForLabel(label)
	}
}

// OffsetMap maps offsets in decoded text to offsets in the original bytes.
// A nil *OffsetMap is the identity map.
type OffsetMap struct {
	segs    []seg
	textLen uint32
	srcLen  uint32
}

// A seg covers decoded text from text up to the next segment's start. When
// affine, each decoded byte came from the source byte at the same distance;
// otherwise the whole segment is one character and maps to src.
type seg struct {
	text, src uint32
	affine    bool
}

// Source returns the original-byte offset of decoded-text offset t. Inside a
// character that changed length (a multi-byte sequence decoded from another
// width, or a replacement character) it is the offset where that character
// begins in the source.
func (m *OffsetMap) Source(t int) int {
	if m == nil {
		return t
	}
	if t >= int(m.textLen) {
		return int(m.srcLen) + (t - int(m.textLen))
	}
	if t < 0 {
		return t
	}
	lo, hi := 0, len(m.segs)
	for hi-lo > 1 {
		mid := (lo + hi) / 2
		if int(m.segs[mid].text) <= t {
			lo = mid
		} else {
			hi = mid
		}
	}
	s := m.segs[lo]
	if s.affine {
		return int(s.src) + t - int(s.text)
	}
	return int(s.src)
}

// TextLen is the length of the decoded text the map belongs to.
func (m *OffsetMap) TextLen() int { return int(m.textLen) }

// SourceLen is the length of the original bytes the map belongs to.
func (m *OffsetMap) SourceLen() int { return int(m.srcLen) }

// Text is the inverse of Source: the decoded-text offset of the character
// that original-byte offset s lies in. Bytes that produced no text (a byte
// order mark, an escape sequence) map to the start of the next character; an
// offset before the first segment maps to 0 and one past the end keeps its
// distance from the end.
func (m *OffsetMap) Text(s int) int {
	if s >= int(m.srcLen) {
		return int(m.textLen) + (s - int(m.srcLen))
	}
	if s < 0 || len(m.segs) == 0 || s < int(m.segs[0].src) {
		if s < 0 {
			return s
		}
		return 0
	}
	lo, hi := 0, len(m.segs)
	for hi-lo > 1 {
		mid := (lo + hi) / 2
		if int(m.segs[mid].src) <= s {
			lo = mid
		} else {
			hi = mid
		}
	}
	g := m.segs[lo]
	end := int(m.textLen)
	if lo+1 < len(m.segs) {
		end = int(m.segs[lo+1].text)
	}
	if g.affine {
		if t := int(g.text) + s - int(g.src); t < end {
			return t
		}
		return end
	}
	return int(g.text)
}

// Decode decodes b with enc into UTF-8, first removing a byte order mark
// (which also overrides enc, as the standard's decode does). The result
// aliases b when b is already valid UTF-8 and the encoding is UTF-8.
func Decode(enc Encoding, b []byte) (text []byte, m *OffsetMap) {
	text, m, _ = DecodeLimit(enc, b, -1)
	return text, m
}

// DecodeLimit is [Decode] with a bound on the number of runs of the offset
// map (negative for none). When the map would need more, over is true and
// the other results must not be used; the bound is checked as runs are made,
// so a hostile input cannot make the map grow past it.
func DecodeLimit(enc Encoding, b []byte, maxRuns int) (text []byte, m *OffsetMap, over bool) {
	r := DecodeFull(enc, b, maxRuns)
	return r.Text, r.Map, r.Over
}

// Result is the outcome of [DecodeFull].
type Result struct {
	Text []byte
	Map  *OffsetMap
	// Over is true when the offset map would need more runs than allowed;
	// the other fields are then unusable.
	Over bool
	// Errors counts the U+FFFD characters the decoder substituted for bytes
	// it could not decode; a U+FFFD that was in the input is not counted.
	Errors int
	// Encoding is the encoding used, which a byte order mark may have
	// changed; BOM is the length of that mark.
	Encoding Encoding
	BOM      int
}

// DecodeFull is [DecodeLimit] with the details the standard's "decode"
// produces: the encoding finally used, the length of the byte order mark
// removed and the number of decoding errors.
func DecodeFull(enc Encoding, b []byte, maxRuns int) Result {
	skip := 0
	if e, n := BOM(b); n > 0 {
		enc, skip = e, n
	}
	return decodeFrom(enc, b, skip, maxRuns)
}

// DecodeRaw decodes b with enc as it is: a byte order mark is not looked for,
// so its bytes decode like any others. It is the decoder a stream runs on
// every chunk after the first.
func DecodeRaw(enc Encoding, b []byte, maxRuns int) Result {
	return decodeFrom(enc, b, 0, maxRuns)
}

func decodeFrom(enc Encoding, b []byte, skip, maxRuns int) Result {
	res := Result{Encoding: enc, BOM: skip}
	if enc == Utf8 {
		res.Text, res.Map, res.Over, res.Errors = decodeUtf8(b, skip, maxRuns)
		return res
	}
	bl := builder{out: make([]byte, 0, len(b)+len(b)/4), skip: skip, maxSegs: maxRuns}
	bl.begin(len(b))
	in := b[skip:]
	switch enc {
	case Utf16be:
		decodeUTF16(&bl, in, skip, true)
	case Utf16le:
		decodeUTF16(&bl, in, skip, false)
	case Gbk, Gb18030:
		decodeGB18030(&bl, in, skip)
	case Big5:
		decodeBig5(&bl, in, skip)
	case EucJp:
		decodeEUCJP(&bl, in, skip)
	case Iso2022Jp:
		decodeISO2022JP(&bl, in, skip)
	case ShiftJis:
		decodeShiftJIS(&bl, in, skip)
	case EucKr:
		decodeEUCKR(&bl, in, skip)
	case Replacement:
		if len(in) > 0 {
			bl.bad(skip, len(b))
		}
	case XUserDefined:
		for i, c := range in {
			if c < 0x80 {
				bl.emit(rune(c), skip+i, skip+i+1)
			} else {
				bl.emit(0xF780+rune(c)-0x80, skip+i, skip+i+1)
			}
		}
	default:
		tbl := singleTable(enc)
		for i := 0; i < len(in); {
			// Runs of ASCII are copied whole: they decode to themselves.
			j := i
			for j < len(in) && in[j] < 0x80 {
				j++
			}
			if j > i {
				bl.emitASCII(in[i:j], skip+i)
				i = j
				continue
			}
			if v := tbl[in[i]-0x80]; v == 0xFFFD {
				bl.bad(skip+i, skip+i+1)
			} else {
				bl.emit(rune(v), skip+i, skip+i+1)
			}
			i++
		}
	}
	res.Text, res.Map, res.Over = bl.finish(len(b))
	res.Errors = bl.errs
	return res
}

func singleTable(e Encoding) *[128]uint16 {
	switch e {
	case Ibm866:
		return &singleIbm866
	case Iso88592:
		return &singleIso88592
	case Iso88593:
		return &singleIso88593
	case Iso88594:
		return &singleIso88594
	case Iso88595:
		return &singleIso88595
	case Iso88596:
		return &singleIso88596
	case Iso88597:
		return &singleIso88597
	case Iso88598, Iso88598I:
		return &singleIso88598
	case Iso885910:
		return &singleIso885910
	case Iso885913:
		return &singleIso885913
	case Iso885914:
		return &singleIso885914
	case Iso885915:
		return &singleIso885915
	case Iso885916:
		return &singleIso885916
	case Koi8R:
		return &singleKoi8R
	case Koi8U:
		return &singleKoi8U
	case Macintosh:
		return &singleMacintosh
	case Windows874:
		return &singleWindows874
	case Windows1250:
		return &singleWindows1250
	case Windows1251:
		return &singleWindows1251
	case Windows1253:
		return &singleWindows1253
	case Windows1254:
		return &singleWindows1254
	case Windows1255:
		return &singleWindows1255
	case Windows1256:
		return &singleWindows1256
	case Windows1257:
		return &singleWindows1257
	case Windows1258:
		return &singleWindows1258
	case XMacCyrillic:
		return &singleXMacCyrillic
	}
	return &singleWindows1252
}

// builder collects decoded text and the segments of its offset map.
type builder struct {
	out  []byte
	segs []seg
	skip int
	// maxSegs bounds len(segs) (negative: unbounded); over records that the
	// bound was reached, after which no segment is added.
	maxSegs int
	over    bool
	errs    int // U+FFFD substitutions made by bad
	// the open affine run
	runText, runSrc uint32
	runLen          uint32
	open            bool
}

func (b *builder) begin(srcLen int) {}

func (b *builder) addSeg(s seg) {
	if b.maxSegs >= 0 && len(b.segs) >= b.maxSegs {
		b.over = true
		return
	}
	b.segs = append(b.segs, s)
}

func (b *builder) closeRun() {
	if b.open {
		b.addSeg(seg{text: b.runText, src: b.runSrc, affine: true})
		b.open = false
	}
}

// bad appends U+FFFD for the undecodable source bytes [s, e) and counts it.
func (b *builder) bad(s, e int) {
	b.errs++
	b.emit(0xFFFD, s, e)
}

// emit appends code point r, decoded from source bytes [s, e).
func (b *builder) emit(r rune, s, e int) {
	before := len(b.out)
	b.out = utf8.AppendRune(b.out, r)
	d := len(b.out) - before
	if d == e-s {
		if b.open && b.runSrc+b.runLen == uint32(s) {
			b.runLen += uint32(d)
			return
		}
		b.closeRun()
		b.runText, b.runSrc, b.runLen, b.open = uint32(before), uint32(s), uint32(d), true
		return
	}
	b.closeRun()
	b.addSeg(seg{text: uint32(before), src: uint32(s)})
}

// emitASCII appends the ASCII bytes p, which came from source offset s and
// decode to themselves, extending the open affine run when it ends at s.
func (b *builder) emitASCII(p []byte, s int) {
	before := len(b.out)
	b.out = append(b.out, p...)
	if b.open && b.runSrc+b.runLen == uint32(s) {
		b.runLen += uint32(len(p))
		return
	}
	b.closeRun()
	b.runText, b.runSrc, b.runLen, b.open = uint32(before), uint32(s), uint32(len(p)), true
}

func (b *builder) finish(srcLen int) ([]byte, *OffsetMap, bool) {
	b.closeRun()
	if b.over {
		return nil, nil, true
	}
	return b.out, &OffsetMap{segs: b.segs, textLen: uint32(len(b.out)), srcLen: uint32(srcLen)}, false
}

// decodeUtf8 implements the UTF-8 decoder of the Encoding Standard: every
// maximal invalid subpart becomes one U+FFFD.
func decodeUtf8(b []byte, skip, maxRuns int) ([]byte, *OffsetMap, bool, int) {
	in := b[skip:]
	if utf8.Valid(in) {
		if skip == 0 {
			return in, nil, false, 0
		}
		return in, &OffsetMap{segs: []seg{{0, uint32(skip), true}}, textLen: uint32(len(in)), srcLen: uint32(len(b))}, false, 0
	}
	bl := builder{out: make([]byte, 0, len(in)+16), maxSegs: maxRuns}
	i := 0
	for i < len(in) {
		c := in[i]
		if c < 0x80 {
			bl.emit(rune(c), skip+i, skip+i+1)
			i++
			continue
		}
		var need int
		lo, hi := byte(0x80), byte(0xBF)
		var cp rune
		switch {
		case c >= 0xC2 && c <= 0xDF:
			need, cp = 1, rune(c&0x1F)
		case c >= 0xE0 && c <= 0xEF:
			need, cp = 2, rune(c&0x0F)
			if c == 0xE0 {
				lo = 0xA0
			} else if c == 0xED {
				hi = 0x9F
			}
		case c >= 0xF0 && c <= 0xF4:
			need, cp = 3, rune(c&0x07)
			if c == 0xF0 {
				lo = 0x90
			} else if c == 0xF4 {
				hi = 0x8F
			}
		default:
			bl.bad(skip+i, skip+i+1)
			i++
			continue
		}
		j := i + 1
		ok := true
		for k := 0; k < need; k++ {
			if j >= len(in) || in[j] < lo || in[j] > hi {
				ok = false
				break
			}
			cp = cp<<6 | rune(in[j]&0x3F)
			lo, hi = 0x80, 0xBF
			j++
		}
		if !ok {
			bl.bad(skip+i, skip+j)
			i = j
			continue
		}
		bl.emit(cp, skip+i, skip+j)
		i = j
	}
	text, m, over := bl.finish(len(b))
	return text, m, over, bl.errs
}

func decodeUTF16(b *builder, in []byte, base int, be bool) {
	i := 0
	var lead rune
	leadAt := 0
	for i+1 < len(in) {
		var u rune
		if be {
			u = rune(in[i])<<8 | rune(in[i+1])
		} else {
			u = rune(in[i+1])<<8 | rune(in[i])
		}
		at := i
		i += 2
		if lead != 0 {
			if u >= 0xDC00 && u <= 0xDFFF {
				b.emit(0x10000+(lead-0xD800)<<10+(u-0xDC00), base+leadAt, base+i)
				lead = 0
				continue
			}
			b.bad(base+leadAt, base+leadAt+2)
			lead = 0
		}
		switch {
		case u >= 0xD800 && u <= 0xDBFF:
			lead, leadAt = u, at
		case u >= 0xDC00 && u <= 0xDFFF:
			b.bad(base+at, base+i)
		default:
			b.emit(u, base+at, base+i)
		}
	}
	if lead != 0 {
		b.bad(base+leadAt, base+leadAt+2)
	}
	if i < len(in) {
		b.bad(base+i, base+len(in))
	}
}

func isASCII(c byte) bool { return c < 0x80 }

func decodeGB18030(b *builder, in []byte, base int) {
	i := 0
	for i < len(in) {
		c := in[i]
		switch {
		case c < 0x80:
			b.emit(rune(c), base+i, base+i+1)
			i++
		case c == 0x80:
			b.emit(0x20AC, base+i, base+i+1)
			i++
		case c >= 0x81 && c <= 0xFE:
			if i+1 >= len(in) {
				b.bad(base+i, base+i+1)
				i++
				continue
			}
			c2 := in[i+1]
			if c2 >= 0x30 && c2 <= 0x39 {
				// A four-byte sequence. Input that ends inside one is a single
				// error; a byte that does not fit is an error for the lead
				// alone, and the bytes after it are read again.
				if i+2 >= len(in) {
					b.bad(base+i, base+len(in))
					i = len(in)
					continue
				}
				if in[i+2] < 0x81 || in[i+2] > 0xFE {
					b.bad(base+i, base+i+1)
					i++
					continue
				}
				if i+3 >= len(in) {
					b.bad(base+i, base+len(in))
					i = len(in)
					continue
				}
				if in[i+3] < 0x30 || in[i+3] > 0x39 {
					b.bad(base+i, base+i+1)
					i++
					continue
				}
				p := (int(c)-0x81)*(10*126*10) + (int(c2)-0x30)*(126*10) + (int(in[i+2])-0x81)*10 + int(in[i+3]) - 0x30
				if cp, ok := gb18030Range(p); ok {
					b.emit(rune(cp), base+i, base+i+4)
				} else {
					b.bad(base+i, base+i+4)
				}
				i += 4
				continue
			}
			off := 0x41
			if c2 < 0x7F {
				off = 0x40
			}
			if (c2 >= 0x40 && c2 <= 0x7E) || (c2 >= 0x80 && c2 <= 0xFE) {
				p := (int(c)-0x81)*190 + int(c2) - off
				if p < len(indexGb18030) && indexGb18030[p] != 0 {
					b.emit(rune(indexGb18030[p]), base+i, base+i+2)
					i += 2
					continue
				}
			}
			if isASCII(c2) {
				b.bad(base+i, base+i+1)
				i++
			} else {
				b.bad(base+i, base+i+2)
				i += 2
			}
		default:
			b.bad(base+i, base+i+1)
			i++
		}
	}
}

func gb18030Range(p int) (uint32, bool) {
	if (p > 39419 && p < 189000) || p > 1237575 {
		return 0, false
	}
	if p == 7457 {
		return 0xE7C7, true
	}
	lo, hi := 0, len(gb18030Ranges)
	for hi-lo > 1 {
		m := (lo + hi) / 2
		if int(gb18030Ranges[m][0]) <= p {
			lo = m
		} else {
			hi = m
		}
	}
	// The table's second column is the code point at the range's start.
	return gb18030Ranges[lo][1] + uint32(p) - gb18030Ranges[lo][0], true
}

func decodeBig5(b *builder, in []byte, base int) {
	i := 0
	for i < len(in) {
		c := in[i]
		if c < 0x80 {
			b.emit(rune(c), base+i, base+i+1)
			i++
			continue
		}
		if c < 0x81 || c > 0xFE {
			b.bad(base+i, base+i+1)
			i++
			continue
		}
		if i+1 >= len(in) {
			b.bad(base+i, base+i+1)
			i++
			continue
		}
		c2 := in[i+1]
		off := 0x62
		if c2 < 0x7F {
			off = 0x40
		}
		if (c2 >= 0x40 && c2 <= 0x7E) || (c2 >= 0xA1 && c2 <= 0xFE) {
			p := (int(c)-0x81)*157 + int(c2) - off
			var first, second rune
			switch p {
			case 1133:
				first, second = 0xCA, 0x304
			case 1135:
				first, second = 0xCA, 0x30C
			case 1164:
				first, second = 0xEA, 0x304
			case 1166:
				first, second = 0xEA, 0x30C
			}
			if first != 0 {
				b.emit(first, base+i, base+i+2)
				b.emit(second, base+i+2, base+i+2)
				i += 2
				continue
			}
			if p < len(indexBig5) && indexBig5[p] != 0 {
				b.emit(rune(indexBig5[p]), base+i, base+i+2)
				i += 2
				continue
			}
		}
		if isASCII(c2) {
			b.bad(base+i, base+i+1)
			i++
		} else {
			b.bad(base+i, base+i+2)
			i += 2
		}
	}
}

func decodeEUCKR(b *builder, in []byte, base int) {
	i := 0
	for i < len(in) {
		c := in[i]
		if c < 0x80 {
			b.emit(rune(c), base+i, base+i+1)
			i++
			continue
		}
		if c < 0x81 || c > 0xFE || i+1 >= len(in) {
			b.bad(base+i, base+i+1)
			i++
			continue
		}
		c2 := in[i+1]
		if c2 >= 0x41 && c2 <= 0xFE {
			p := (int(c)-0x81)*190 + int(c2) - 0x41
			if p < len(indexEucKr) && indexEucKr[p] != 0 {
				b.emit(rune(indexEucKr[p]), base+i, base+i+2)
				i += 2
				continue
			}
		}
		if isASCII(c2) {
			b.bad(base+i, base+i+1)
			i++
		} else {
			b.bad(base+i, base+i+2)
			i += 2
		}
	}
}

func decodeEUCJP(b *builder, in []byte, base int) {
	i := 0
	for i < len(in) {
		c := in[i]
		if c < 0x80 {
			b.emit(rune(c), base+i, base+i+1)
			i++
			continue
		}
		bad := func(n int) {
			b.bad(base+i, base+i+n)
			i += n
		}
		switch {
		case c == 0x8E:
			if i+1 >= len(in) {
				bad(1)
			} else if c2 := in[i+1]; c2 >= 0xA1 && c2 <= 0xDF {
				b.emit(0xFF61-0xA1+rune(c2), base+i, base+i+2)
				i += 2
			} else if isASCII(c2) {
				bad(1)
			} else {
				bad(2)
			}
		case c == 0x8F:
			if i+1 >= len(in) {
				bad(1)
				continue
			}
			c2 := in[i+1]
			if c2 < 0xA1 || c2 > 0xFE {
				if isASCII(c2) {
					bad(1)
				} else {
					bad(2)
				}
				continue
			}
			if i+2 >= len(in) {
				bad(2)
				continue
			}
			c3 := in[i+2]
			if c3 >= 0xA1 && c3 <= 0xFE {
				p := (int(c2)-0xA1)*94 + int(c3) - 0xA1
				if p < len(indexJis0212) && indexJis0212[p] != 0 {
					b.emit(rune(indexJis0212[p]), base+i, base+i+3)
					i += 3
					continue
				}
			}
			if isASCII(c3) {
				bad(2)
			} else {
				bad(3)
			}
		case c >= 0xA1 && c <= 0xFE:
			if i+1 >= len(in) {
				bad(1)
				continue
			}
			c2 := in[i+1]
			if c2 >= 0xA1 && c2 <= 0xFE {
				p := (int(c)-0xA1)*94 + int(c2) - 0xA1
				if p < len(indexJis0208) && indexJis0208[p] != 0 {
					b.emit(rune(indexJis0208[p]), base+i, base+i+2)
					i += 2
					continue
				}
			}
			if isASCII(c2) {
				bad(1)
			} else {
				bad(2)
			}
		default:
			bad(1)
		}
	}
}

func decodeShiftJIS(b *builder, in []byte, base int) {
	i := 0
	for i < len(in) {
		c := in[i]
		switch {
		case c <= 0x80:
			b.emit(rune(c), base+i, base+i+1)
			i++
		case c >= 0xA1 && c <= 0xDF:
			b.emit(0xFF61-0xA1+rune(c), base+i, base+i+1)
			i++
		case (c >= 0x81 && c <= 0x9F) || (c >= 0xE0 && c <= 0xFC):
			if i+1 >= len(in) {
				b.bad(base+i, base+i+1)
				i++
				continue
			}
			c2 := in[i+1]
			off, loff := 0x41, 0xC1
			if c2 < 0x7F {
				off = 0x40
			}
			if c < 0xA0 {
				loff = 0x81
			}
			if (c2 >= 0x40 && c2 <= 0x7E) || (c2 >= 0x80 && c2 <= 0xFC) {
				p := (int(c)-loff)*188 + int(c2) - off
				if p >= 8836 && p <= 10715 {
					b.emit(rune(0xE000-8836+p), base+i, base+i+2)
					i += 2
					continue
				}
				if p < len(indexJis0208) && indexJis0208[p] != 0 {
					b.emit(rune(indexJis0208[p]), base+i, base+i+2)
					i += 2
					continue
				}
			}
			if isASCII(c2) {
				b.bad(base+i, base+i+1)
				i++
			} else {
				b.bad(base+i, base+i+2)
				i += 2
			}
		default:
			b.bad(base+i, base+i+1)
			i++
		}
	}
}

func decodeISO2022JP(b *builder, in []byte, base int) {
	const (
		stASCII = iota
		stRoman
		stKatakana
		stLead
		stTrail
		stEscStart
		stEsc
	)
	state, outState := stASCII, stASCII
	output := false
	var lead byte
	i := 0
	eofDone := false
	for {
		if i >= len(in) {
			// End of input inside an escape sequence: the byte after ESC is
			// read again as ordinary input, after one error.
			if state == stEsc && !eofDone {
				eofDone = true
				i = len(in) - 1
				state = outState
				output = false
				b.bad(base+len(in)-1, base+len(in)-1)
				continue
			}
			break
		}
		c := in[i]
		at := i
		i++
		fffd := func() { b.bad(base+at, base+i) }
		switch state {
		case stASCII:
			switch {
			case c == 0x1B:
				state = stEscStart
			case c <= 0x7F && c != 0x0E && c != 0x0F:
				output = false
				b.emit(rune(c), base+at, base+i)
			default:
				output = false
				fffd()
			}
		case stRoman:
			switch {
			case c == 0x1B:
				state = stEscStart
			case c == 0x5C:
				output = false
				b.emit(0xA5, base+at, base+i)
			case c == 0x7E:
				output = false
				b.emit(0x203E, base+at, base+i)
			case c <= 0x7F && c != 0x0E && c != 0x0F:
				output = false
				b.emit(rune(c), base+at, base+i)
			default:
				output = false
				fffd()
			}
		case stKatakana:
			switch {
			case c == 0x1B:
				state = stEscStart
			case c >= 0x21 && c <= 0x5F:
				output = false
				// The decoder gives half-width katakana; only the encoder maps
				// them to the full-width forms of the ISO-2022-JP index.
				b.emit(0xFF61-0x21+rune(c), base+at, base+i)
			default:
				output = false
				fffd()
			}
		case stLead:
			switch {
			case c == 0x1B:
				state = stEscStart
			case c >= 0x21 && c <= 0x7E:
				output = false
				lead = c
				state = stTrail
			default:
				output = false
				fffd()
			}
		case stTrail:
			switch {
			case c == 0x1B:
				state = stEscStart
				fffd()
			case c >= 0x21 && c <= 0x7E:
				state = stLead
				p := (int(lead)-0x21)*94 + int(c) - 0x21
				if p < len(indexJis0208) && indexJis0208[p] != 0 {
					b.emit(rune(indexJis0208[p]), base+at-1, base+i)
				} else {
					b.bad(base+at-1, base+i)
				}
			default:
				state = stLead
				fffd()
			}
		case stEscStart:
			if c == 0x24 || c == 0x28 {
				lead = c
				state = stEsc
				continue
			}
			i--
			output = false
			state = outState
			b.bad(base+at, base+at)
		case stEsc:
			next := -1
			switch {
			case lead == 0x28 && c == 0x42:
				next = stASCII
			case lead == 0x28 && c == 0x4A:
				next = stRoman
			case lead == 0x28 && c == 0x49:
				next = stKatakana
			case lead == 0x24 && (c == 0x40 || c == 0x42):
				next = stLead
			}
			if next >= 0 {
				state, outState = next, next
				was := output
				output = true
				if was {
					b.bad(base+at, base+i)
				}
				continue
			}
			// Not an escape sequence: re-read the lead and this byte as ordinary input.
			output = false
			state = outState
			i = at - 1
			b.bad(base+at-1, base+at)
		}
	}
	if state == stTrail || state == stEscStart {
		b.bad(base+len(in), base+len(in))
	}
}
