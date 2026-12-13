package model

import (
	"bytes"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// usdaMagic begins a USDA layer, usdcMagic a USDC one.
const (
	usdaMagic = "#usda 1.0"
	usdcMagic = "PXR-USDC"
)

// maxUSDADepth bounds how deep a USDA layer's prims and values nest.
const maxUSDADepth = 256

// usdKind is what a USDA value is.
type usdKind uint8

const (
	usdOther usdKind = iota
	usdNumbers
	usdText
	usdAsset
	usdPath
	usdDict
)

// usdValue is a USDA value as far as a model is drawn from it: numbers
// (a number, a tuple flattened, or an array of either, each element
// width numbers), or text (strings and tokens), asset paths (each with
// the prim path a reference or payload names after it, "" for none) or
// prim paths, one or an array, or a dictionary of such values (a
// prim's variant selections); anything else is usdOther.
type usdValue struct {
	kind  usdKind
	nums  []float64
	width int
	strs  []string
	prims []string
	dict  map[string]usdValue
	array bool
}

// usdProp is a property of a prim: its value (its earliest time sample
// where it has no default), what it connects to or targets, the
// interpolation and element size its metadata give, and, composed, the
// directory of the layer it came from, which its asset paths are
// relative to, and what that layer's files are read through.
type usdProp struct {
	value       usdValue
	connect     []string
	sampled     bool
	interp      string
	elementSize int
	dir         string
	files       Files
}

// usdPrim is a prim of a layer: how it is specified (def, over or
// class), its type, path, properties, metadata, children in order, and
// its variant sets, each variant a prim of the same path holding what
// selecting it adds.
type usdPrim struct {
	spec        string
	typeName    string
	path        string
	props       map[string]*usdProp
	meta        map[string]usdValue
	children    []*usdPrim
	variantSets map[string]map[string]*usdPrim
}

// usdLayer is a USDA layer: its metadata, its root prims, and every
// prim by path.
type usdLayer struct {
	meta   map[string]usdValue
	roots  []*usdPrim
	byPath map[string]*usdPrim
}

// usdLexer reads a USDA layer's tokens.
type usdLexer struct {
	data      []byte
	at        int
	line      int
	peekd     *usdToken
	inMeta    int
	inVariant int
}

type usdTokKind uint8

const (
	usdEOF usdTokKind = iota
	usdIdent
	usdNumber
	usdString
	usdAssetTok
	usdPathTok
	usdPunct
)

type usdToken struct {
	kind usdTokKind
	text string
	num  float64
	line int
}

func (l *usdLexer) errorf(format string, args ...any) error {
	return fmt.Errorf("%w: line %d: %s", ErrDamaged, l.line, fmt.Sprintf(format, args...))
}

func (l *usdLexer) peek() (usdToken, error) {
	if l.peekd == nil {
		t, err := l.lex()
		if err != nil {
			return t, err
		}
		l.peekd = &t
	}
	return *l.peekd, nil
}

func (l *usdLexer) next() (usdToken, error) {
	t, err := l.peek()
	l.peekd = nil
	return t, err
}

// expect reads the punctuation p.
func (l *usdLexer) expect(p string) error {
	t, err := l.next()
	if err != nil {
		return err
	}
	if t.kind != usdPunct || t.text != p {
		return l.errorf("%q where %q belongs", t.text, p)
	}
	return nil
}

// skipSpace reads past spaces, line ends and comments.
func (l *usdLexer) skipSpace() error {
	for l.at < len(l.data) {
		c := l.data[l.at]
		switch {
		case c == '\n':
			l.line++
			l.at++
		case c == ' ' || c == '\t' || c == '\r' || c == ';':
			l.at++
		case c == '#' || (c == '/' && l.at+1 < len(l.data) && l.data[l.at+1] == '/'):
			end := bytes.IndexByte(l.data[l.at:], '\n')
			if end < 0 {
				l.at = len(l.data)
				return nil
			}
			l.at += end
		case c == '/' && l.at+1 < len(l.data) && l.data[l.at+1] == '*':
			end := bytes.Index(l.data[l.at+2:], []byte("*/"))
			if end < 0 {
				return l.errorf("a comment that does not end")
			}
			l.line += bytes.Count(l.data[l.at:l.at+2+end], []byte{'\n'})
			l.at += end + 4
		default:
			return nil
		}
	}
	return nil
}

func isIdentStart(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func isIdentByte(c byte) bool {
	return isIdentStart(c) || (c >= '0' && c <= '9') || c == ':' || c == '.'
}

func isNumberStart(c byte) bool {
	return (c >= '0' && c <= '9') || c == '-' || c == '+' || c == '.'
}

func (l *usdLexer) lex() (usdToken, error) {
	if err := l.skipSpace(); err != nil {
		return usdToken{}, err
	}
	if l.at >= len(l.data) {
		return usdToken{kind: usdEOF, line: l.line}, nil
	}
	start, c := l.at, l.data[l.at]
	switch {
	case isIdentStart(c):
		for l.at < len(l.data) && isIdentByte(l.data[l.at]) {
			l.at++
		}
		return usdToken{kind: usdIdent, text: string(l.data[start:l.at]), line: l.line}, nil
	case isNumberStart(c):
		return l.number()
	case c == '"' || c == '\'':
		return l.str(c)
	case c == '@':
		return l.asset()
	case c == '<':
		end := bytes.IndexByte(l.data[l.at:], '>')
		if end < 0 {
			return usdToken{}, l.errorf("a path that does not end")
		}
		l.at += end + 1
		return usdToken{kind: usdPathTok, text: string(l.data[start+1 : l.at-1]), line: l.line}, nil
	case bytes.IndexByte([]byte("()[]{}=,:"), c) >= 0:
		l.at++
		return usdToken{kind: usdPunct, text: string(c), line: l.line}, nil
	}
	return usdToken{}, l.errorf("the byte %q", c)
}

// number reads a number, inf and nan among them.
func (l *usdLexer) number() (usdToken, error) {
	start := l.at
	if c := l.data[l.at]; c == '-' || c == '+' {
		l.at++
	}
	if l.at < len(l.data) && isIdentStart(l.data[l.at]) {
		for l.at < len(l.data) && isIdentStart(l.data[l.at]) {
			l.at++
		}
	} else {
		for l.at < len(l.data) {
			c := l.data[l.at]
			exp := (c == '-' || c == '+') && l.at > start && (l.data[l.at-1] == 'e' || l.data[l.at-1] == 'E')
			if (c < '0' || c > '9') && c != '.' && c != 'e' && c != 'E' && !exp {
				break
			}
			l.at++
		}
	}
	text := string(l.data[start:l.at])
	v, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return usdToken{}, l.errorf("the number %q", text)
	}
	return usdToken{kind: usdNumber, num: v, text: text, line: l.line}, nil
}

// str reads a string quoted by q, once or thrice.
func (l *usdLexer) str(q byte) (usdToken, error) {
	triple := bytes.HasPrefix(l.data[l.at:], []byte{q, q, q})
	if triple {
		end := bytes.Index(l.data[l.at+3:], []byte{q, q, q})
		if end < 0 {
			return usdToken{}, l.errorf("a string that does not end")
		}
		s := l.data[l.at+3 : l.at+3+end]
		l.line += bytes.Count(s, []byte{'\n'})
		l.at += end + 6
		return usdToken{kind: usdString, text: string(s), line: l.line}, nil
	}
	var b strings.Builder
	for i := l.at + 1; i < len(l.data); i++ {
		switch c := l.data[i]; {
		case c == q:
			l.at = i + 1
			return usdToken{kind: usdString, text: b.String(), line: l.line}, nil
		case c == '\n':
			return usdToken{}, l.errorf("a string that does not end on its line")
		case c == '\\' && i+1 < len(l.data):
			i++
			switch e := l.data[i]; e {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			default:
				b.WriteByte(e)
			}
		default:
			b.WriteByte(c)
		}
	}
	return usdToken{}, l.errorf("a string that does not end")
}

// asset reads an asset path, @...@ or @@@...@@@.
func (l *usdLexer) asset() (usdToken, error) {
	delim := []byte("@")
	if bytes.HasPrefix(l.data[l.at:], []byte("@@@")) {
		delim = []byte("@@@")
	}
	body := l.at + len(delim)
	end := bytes.Index(l.data[body:], delim)
	if end < 0 || bytes.IndexByte(l.data[body:body+end], '\n') >= 0 {
		return usdToken{}, l.errorf("an asset path that does not end")
	}
	l.at = body + end + len(delim)
	return usdToken{kind: usdAssetTok, text: string(l.data[body : body+end]), line: l.line}, nil
}

// parseUSDA parses a USDA layer.
func parseUSDA(data []byte) (*usdLayer, error) {
	if !bytes.HasPrefix(data, []byte(usdaMagic)) {
		return nil, fmt.Errorf("%w: no %q header", ErrDamaged, usdaMagic)
	}
	l := &usdLexer{data: data, at: bytes.IndexByte(data, '\n'), line: 1}
	if l.at < 0 {
		l.at = len(data)
	}
	layer := &usdLayer{byPath: make(map[string]*usdPrim)}
	if t, err := l.peek(); err != nil {
		return nil, err
	} else if t.kind == usdPunct && t.text == "(" {
		if layer.meta, err = l.metadata(0); err != nil {
			return nil, err
		}
	}
	for {
		t, err := l.next()
		if err != nil {
			return nil, err
		}
		if t.kind == usdEOF {
			return layer, nil
		}
		if !isSpecifier(t) {
			return nil, l.errorf("%q where a prim belongs", t.text)
		}
		p, err := l.prim(layer, t.text, "", 0)
		if err != nil {
			return nil, err
		}
		layer.roots = append(layer.roots, p)
	}
}

func isSpecifier(t usdToken) bool {
	return t.kind == usdIdent && (t.text == "def" || t.text == "over" || t.text == "class")
}

// prim parses a prim after its specifier spec, under the prim at
// parent.
func (l *usdLexer) prim(layer *usdLayer, spec, parent string, depth int) (*usdPrim, error) {
	if depth > maxUSDADepth {
		return nil, l.errorf("prims nested past %d", maxUSDADepth)
	}
	p := &usdPrim{spec: spec, props: make(map[string]*usdProp)}
	t, err := l.next()
	if err != nil {
		return nil, err
	}
	if t.kind == usdIdent {
		p.typeName = t.text
		if t, err = l.next(); err != nil {
			return nil, err
		}
	}
	if t.kind != usdString {
		return nil, l.errorf("%q where a prim's name belongs", t.text)
	}
	p.path = parent + "/" + t.text
	if t, err = l.peek(); err != nil {
		return nil, err
	}
	if t.kind == usdPunct && t.text == "(" {
		if p.meta, err = l.metadata(depth); err != nil {
			return nil, err
		}
	}
	if err := l.expect("{"); err != nil {
		return nil, err
	}
	if err := l.primBody(layer, p, depth); err != nil {
		return nil, err
	}
	if l.inVariant == 0 {
		layer.byPath[p.path] = p
	}
	return p, nil
}

// usdListOps are the words that begin a list edit of a property or
// metadatum.
var usdListOps = map[string]bool{"prepend": true, "append": true, "delete": true, "add": true}

// usdVariability are the words that may begin an attribute.
var usdVariability = map[string]bool{"custom": true, "uniform": true, "varying": true, "config": true}

// primBody parses a prim's children and properties up to its closing
// brace.
func (l *usdLexer) primBody(layer *usdLayer, p *usdPrim, depth int) error {
	for {
		t, err := l.next()
		if err != nil {
			return err
		}
		switch {
		case t.kind == usdPunct && t.text == "}":
			return nil
		case t.kind == usdEOF:
			return l.errorf("the prim %s does not end", p.path)
		case isSpecifier(t):
			c, err := l.prim(layer, t.text, p.path, depth+1)
			if err != nil {
				return err
			}
			p.children = append(p.children, c)
		case t.kind == usdIdent && t.text == "variantSet":
			err = l.variantSet(layer, p, depth)
		case t.kind == usdIdent && t.text == "reorder":
			err = l.skipStatement(depth)
		case t.kind == usdIdent:
			err = l.property(p, t, depth)
		default:
			return l.errorf("%q in the prim %s", t.text, p.path)
		}
		if err != nil {
			return err
		}
	}
}

// variantSet parses a variant set of p: its name, = and its variants,
// each a name, its metadata and a body that, selected, adds to p.
func (l *usdLexer) variantSet(layer *usdLayer, p *usdPrim, depth int) error {
	name, err := l.next()
	if err != nil {
		return err
	}
	if name.kind != usdString {
		return l.errorf("%q where a variant set's name belongs", name.text)
	}
	if err := l.expect("="); err != nil {
		return err
	}
	if err := l.expect("{"); err != nil {
		return err
	}
	if p.variantSets == nil {
		p.variantSets = make(map[string]map[string]*usdPrim)
	}
	variants := make(map[string]*usdPrim)
	p.variantSets[name.text] = variants
	for {
		t, err := l.next()
		if err != nil {
			return err
		}
		if t.kind == usdPunct && t.text == "}" {
			return nil
		}
		if t.kind != usdString {
			return l.errorf("%q where a variant's name belongs", t.text)
		}
		v := &usdPrim{spec: "over", path: p.path, props: make(map[string]*usdProp)}
		if nt, err := l.peek(); err != nil {
			return err
		} else if nt.kind == usdPunct && nt.text == "(" {
			if v.meta, err = l.metadata(depth + 1); err != nil {
				return err
			}
		}
		if err := l.expect("{"); err != nil {
			return err
		}
		l.inVariant++
		err = l.primBody(layer, v, depth+1)
		l.inVariant--
		if err != nil {
			return err
		}
		variants[t.text] = v
	}
}

// skipStatement reads past a reorder statement: its word, = and value.
func (l *usdLexer) skipStatement(depth int) error {
	if _, err := l.next(); err != nil {
		return err
	}
	if err := l.expect("="); err != nil {
		return err
	}
	_, err := l.value(depth)
	return err
}

// skipBalanced reads past an opening bracket and all it holds up to the
// bracket closing it.
func (l *usdLexer) skipBalanced(depth int) error {
	t, err := l.next()
	if err != nil {
		return err
	}
	if t.kind != usdPunct || !strings.Contains("([{", t.text) {
		return l.errorf("%q where a bracket belongs", t.text)
	}
	open := 1
	for open > 0 {
		if depth+open > maxUSDADepth {
			return l.errorf("values nested past %d", maxUSDADepth)
		}
		if t, err = l.next(); err != nil {
			return err
		}
		switch {
		case t.kind == usdEOF:
			return l.errorf("a bracket that does not close")
		case t.kind == usdPunct && strings.Contains("([{", t.text):
			open++
		case t.kind == usdPunct && strings.Contains(")]}", t.text):
			open--
		}
	}
	return nil
}

// property parses a property after its first word first: an attribute
// or a relationship, its value, and its metadata.
func (l *usdLexer) property(p *usdPrim, first usdToken, depth int) error {
	t := first
	var err error
	if usdListOps[t.text] {
		if t, err = l.next(); err != nil {
			return err
		}
	}
	for t.kind == usdIdent && usdVariability[t.text] {
		if t, err = l.next(); err != nil {
			return err
		}
	}
	if t.kind != usdIdent {
		return l.errorf("%q where a property belongs", t.text)
	}
	if t.text != "rel" {
		if nt, err := l.peek(); err != nil {
			return err
		} else if nt.kind == usdPunct && nt.text == "[" {
			if err := l.expect("["); err != nil {
				return err
			}
			if err := l.expect("]"); err != nil {
				return err
			}
		}
	}
	name, err := l.next()
	if err != nil {
		return err
	}
	if name.kind != usdIdent {
		return l.errorf("%q where a property's name belongs", name.text)
	}
	base, suffix, _ := strings.Cut(name.text, ".")
	prop := p.props[base]
	if prop == nil {
		prop = &usdProp{}
		p.props[base] = prop
	}
	if nt, err := l.peek(); err != nil {
		return err
	} else if nt.kind == usdPunct && nt.text == "=" {
		if err := l.expect("="); err != nil {
			return err
		}
		if err := l.propertyValue(prop, t.text == "rel", suffix, depth); err != nil {
			return fmt.Errorf("the property %s of %s: %w", name.text, p.path, err)
		}
	}
	if nt, err := l.peek(); err != nil {
		return err
	} else if nt.kind == usdPunct && nt.text == "(" {
		meta, err := l.metadata(depth)
		if err != nil {
			return err
		}
		if v, ok := meta["interpolation"]; ok && v.kind == usdText && len(v.strs) == 1 {
			prop.interp = v.strs[0]
		}
		if v, ok := meta["elementSize"]; ok && v.kind == usdNumbers && len(v.nums) == 1 && v.nums[0] >= 1 && v.nums[0] <= 64 {
			prop.elementSize = int(v.nums[0])
		}
	}
	return nil
}

// propertyValue parses the value after a property's =: what a
// relationship targets or a connection connects to, time samples, or
// the default.
func (l *usdLexer) propertyValue(prop *usdProp, rel bool, suffix string, depth int) error {
	switch {
	case rel || suffix == "connect":
		v, err := l.value(depth)
		if err != nil {
			return err
		}
		if v.kind == usdPath {
			prop.connect = v.strs
		}
		return nil
	case suffix == "timeSamples":
		v, ok, err := l.firstSample(depth)
		if err != nil {
			return err
		}
		if ok && (prop.value.kind == usdOther || prop.sampled) {
			prop.value, prop.sampled = v, true
		}
		return nil
	}
	v, err := l.value(depth)
	if err != nil {
		return err
	}
	prop.value, prop.sampled = v, false
	return nil
}

// firstSample parses a property's time samples, { time: value, ... },
// and is the value at the earliest time.
func (l *usdLexer) firstSample(depth int) (usdValue, bool, error) {
	if err := l.expect("{"); err != nil {
		return usdValue{}, false, err
	}
	var best usdValue
	bestTime, found := math.Inf(1), false
	for {
		t, err := l.next()
		if err != nil {
			return usdValue{}, false, err
		}
		if t.kind == usdPunct && t.text == "}" {
			return best, found, nil
		}
		if t.kind == usdPunct && t.text == "," {
			continue
		}
		if t.kind != usdNumber {
			return usdValue{}, false, l.errorf("%q where a sample's time belongs", t.text)
		}
		if err := l.expect(":"); err != nil {
			return usdValue{}, false, err
		}
		v, err := l.value(depth + 1)
		if err != nil {
			return usdValue{}, false, err
		}
		if t.num < bestTime {
			best, bestTime, found = v, t.num, true
		}
	}
}

// metadata parses a metadata block, ( ... ): each entry key = value,
// or a bare string (its doc); a list edit adds to what an entry holds
// but for one that deletes, which is read past, and the variants
// selected are a dictionary.
func (l *usdLexer) metadata(depth int) (map[string]usdValue, error) {
	if err := l.expect("("); err != nil {
		return nil, err
	}
	l.inMeta++
	defer func() { l.inMeta-- }()
	meta := make(map[string]usdValue)
	for {
		t, err := l.next()
		if err != nil {
			return nil, err
		}
		switch {
		case t.kind == usdPunct && t.text == ")":
			return meta, nil
		case t.kind == usdString:
			continue
		case t.kind != usdIdent:
			return nil, l.errorf("%q in metadata", t.text)
		}
		op := ""
		if usdListOps[t.text] || t.text == "reorder" {
			op = t.text
			if t, err = l.next(); err != nil {
				return nil, err
			}
		}
		if nt, err := l.peek(); err != nil {
			return nil, err
		} else if nt.kind != usdPunct || nt.text != "=" {
			continue
		}
		if err := l.expect("="); err != nil {
			return nil, err
		}
		var v usdValue
		if t.text == "variants" {
			v, err = l.dictionary(depth + 1)
		} else {
			v, err = l.value(depth + 1)
		}
		if err != nil {
			return nil, err
		}
		if op == "delete" || op == "reorder" {
			continue
		}
		if old, ok := meta[t.text]; ok && old.kind == usdAsset && v.kind == usdAsset {
			v.strs, v.prims = append(old.strs, v.strs...), append(old.prims, v.prims...)
		}
		meta[t.text] = v
	}
}

// dictionary parses a dictionary, { type name = value ... }, of the
// values it holds by name, a nested dictionary among them read past.
func (l *usdLexer) dictionary(depth int) (usdValue, error) {
	if depth > maxUSDADepth {
		return usdValue{}, l.errorf("values nested past %d", maxUSDADepth)
	}
	if err := l.expect("{"); err != nil {
		return usdValue{}, err
	}
	out := usdValue{kind: usdDict, dict: make(map[string]usdValue)}
	for {
		t, err := l.next()
		if err != nil {
			return usdValue{}, err
		}
		if t.kind == usdPunct && t.text == "}" {
			return out, nil
		}
		if t.kind != usdIdent {
			return usdValue{}, l.errorf("%q where a dictionary entry's type belongs", t.text)
		}
		if nt, err := l.peek(); err != nil {
			return usdValue{}, err
		} else if nt.kind == usdPunct && nt.text == "[" {
			if err := l.expect("["); err != nil {
				return usdValue{}, err
			}
			if err := l.expect("]"); err != nil {
				return usdValue{}, err
			}
		}
		name, err := l.next()
		if err != nil {
			return usdValue{}, err
		}
		if name.kind != usdIdent && name.kind != usdString {
			return usdValue{}, l.errorf("%q where a dictionary entry's name belongs", name.text)
		}
		if err := l.expect("="); err != nil {
			return usdValue{}, err
		}
		v, err := l.value(depth + 1)
		if err != nil {
			return usdValue{}, err
		}
		out.dict[name.text] = v
	}
}

// value parses a value: a number, a word (true, None, a token), a
// string, an asset path (the prim path after it a reference or payload
// names kept), a prim path, a tuple, an array or a dictionary (read
// past). In metadata, a prim path alone is a reference within the
// layer, an asset with no path, and the layer offset after a reference
// is read past.
func (l *usdLexer) value(depth int) (usdValue, error) {
	if depth > maxUSDADepth {
		return usdValue{}, l.errorf("values nested past %d", maxUSDADepth)
	}
	t, err := l.peek()
	if err != nil {
		return usdValue{}, err
	}
	switch {
	case t.kind == usdPunct && t.text == "(":
		return l.tuple(depth)
	case t.kind == usdPunct && t.text == "[":
		return l.array(depth)
	case t.kind == usdPunct && t.text == "{":
		return usdValue{}, l.skipBalanced(depth)
	}
	if _, err := l.next(); err != nil {
		return usdValue{}, err
	}
	switch t.kind {
	case usdNumber:
		return usdValue{kind: usdNumbers, nums: []float64{t.num}, width: 1}, nil
	case usdString:
		return usdValue{kind: usdText, strs: []string{t.text}}, nil
	case usdIdent:
		return usdValue{kind: usdText, strs: []string{t.text}}, nil
	case usdPathTok:
		if l.inMeta == 0 {
			return usdValue{kind: usdPath, strs: []string{t.text}}, nil
		}
		return usdValue{kind: usdAsset, strs: []string{""}, prims: []string{t.text}}, l.skipLayerOffset(depth)
	case usdAssetTok:
		prim := ""
		if nt, err := l.peek(); err != nil {
			return usdValue{}, err
		} else if nt.kind == usdPathTok {
			if _, err := l.next(); err != nil {
				return usdValue{}, err
			}
			prim = nt.text
		}
		if l.inMeta > 0 {
			if err := l.skipLayerOffset(depth); err != nil {
				return usdValue{}, err
			}
		}
		return usdValue{kind: usdAsset, strs: []string{t.text}, prims: []string{prim}}, nil
	}
	return usdValue{}, l.errorf("%q where a value belongs", t.text)
}

// skipLayerOffset reads past the layer offset, ( ... ), a reference may
// have after it.
func (l *usdLexer) skipLayerOffset(depth int) error {
	if nt, err := l.peek(); err != nil || nt.kind != usdPunct || nt.text != "(" {
		return err
	}
	return l.skipBalanced(depth)
}

// tuple parses a tuple, ( ... ): its numbers flattened, nested tuples
// among them, or usdOther for one that holds anything else.
func (l *usdLexer) tuple(depth int) (usdValue, error) {
	if err := l.expect("("); err != nil {
		return usdValue{}, err
	}
	out := usdValue{kind: usdNumbers}
	for {
		t, err := l.peek()
		if err != nil {
			return usdValue{}, err
		}
		switch {
		case t.kind == usdPunct && t.text == ")":
			_, err := l.next()
			out.width = len(out.nums)
			return out, err
		case t.kind == usdPunct && t.text == ",":
			_, err = l.next()
		case t.kind == usdPunct && (t.text == "=" || t.text == ":"):
			_, err = l.next()
			out.kind = usdOther
		default:
			var v usdValue
			if v, err = l.value(depth + 1); err == nil {
				if v.kind == usdNumbers && !v.array {
					out.nums = append(out.nums, v.nums...)
				} else {
					out.kind = usdOther
				}
			}
		}
		if err != nil {
			return usdValue{}, err
		}
		if out.kind == usdOther {
			out.nums = nil
		}
	}
}

// array parses an array, [ ... ]: of numbers or tuples, each element as
// wide as the first, or of text, asset paths or prim paths.
func (l *usdLexer) array(depth int) (usdValue, error) {
	if err := l.expect("["); err != nil {
		return usdValue{}, err
	}
	out := usdValue{array: true}
	first := true
	for {
		t, err := l.peek()
		if err != nil {
			return usdValue{}, err
		}
		if t.kind == usdPunct && t.text == "]" {
			_, err := l.next()
			return out, err
		}
		if t.kind == usdPunct && t.text == "," {
			if _, err := l.next(); err != nil {
				return usdValue{}, err
			}
			continue
		}
		v, err := l.value(depth + 1)
		if err != nil {
			return usdValue{}, err
		}
		if first {
			out.kind, out.width, first = v.kind, v.width, false
		}
		switch {
		case out.kind == usdOther:
		case v.kind != out.kind || v.array || (v.kind == usdNumbers && v.width != out.width):
			out = usdValue{kind: usdOther, array: true}
		case v.kind == usdNumbers:
			out.nums = append(out.nums, v.nums...)
		default:
			out.strs, out.prims = append(out.strs, v.strs...), append(out.prims, v.prims...)
		}
	}
}
