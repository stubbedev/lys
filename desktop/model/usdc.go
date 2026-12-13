package model

import (
	"encoding/binary"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/lz4"
)

// The layout of a USDC (crate) layer: an 88-byte bootstrap of its
// magic, version and where its table of contents lies, the table's
// sections, each a 16-byte name, a start and a size.
const (
	crateBootstrap = 88
	crateSection   = 32
)

// The kinds of spec a crate layer holds that a model is drawn from.
const (
	crateAttribute    = 1
	cratePrim         = 6
	cratePseudoRoot   = 7
	crateRelationship = 8
	crateVariant      = 10
)

// The value types of a crate layer (crateDataTypes.h).
const (
	crateBool        = 1
	crateUChar       = 2
	crateInt         = 3
	crateUInt        = 4
	crateInt64       = 5
	crateUInt64      = 6
	crateHalf        = 7
	crateFloat       = 8
	crateDouble      = 9
	crateString      = 10
	crateToken       = 11
	crateAssetPath   = 12
	crateMatrix2d    = 13
	crateMatrix4d    = 15
	crateQuatd       = 16
	crateQuath       = 18
	crateVec2d       = 19
	crateVec4i       = 30
	cratePathListOp  = 34
	crateRefListOp   = 35
	cratePathVector  = 40
	crateTokenVector = 41
	crateSpecifier   = 42
	crateVariantSel  = 45
	crateTimeSamples = 46
	crateOnePayload  = 47
	crateDoubleVec   = 48
	crateStringVec   = 50
	cratePayloadList = 55
)

// The bits of a value's rep: an array, inlined, compressed; its type
// and its payload.
const (
	crateIsArray      = 1 << 63
	crateIsInlined    = 1 << 62
	crateIsCompressed = 1 << 61
	cratePayload      = 1<<48 - 1
)

// crateSpecifiers are the specifiers by their value.
var crateSpecifiers = []string{"def", "over", "class"}

// crate is a crate layer being read: its bytes, version, tokens,
// strings (as tokens), fields, field sets, paths and specs.
type crate struct {
	data      []byte
	ver       [3]byte
	tokens    []string
	strs      []uint32
	fields    []crateField
	fieldSets []uint32
	paths     []string
	specs     []crateSpec
	lim       limits
}

type crateField struct {
	token uint32
	rep   uint64
}

type crateSpec struct {
	path, fieldSet, kind uint32
}

// atLeast reports whether the layer's version, of major version 0, is
// at least 0.minor.0.
func (c *crate) atLeast(minor byte) bool { return c.ver[1] >= minor }

// crateCursor reads a crate layer's bytes from where it is.
type crateCursor struct {
	c  *crate
	at int
}

func (c *crate) cursor(at uint64) (*crateCursor, error) {
	if at > uint64(len(c.data)) {
		return nil, fmt.Errorf("%w: an offset of %d in %d bytes", ErrDamaged, at, len(c.data))
	}
	return &crateCursor{c: c, at: intconv.Clamp[int](at)}, nil
}

func (r *crateCursor) bytes(n uint64) ([]byte, error) {
	if n > r.left() {
		return nil, fmt.Errorf("%w: %d bytes at %d past the end", ErrDamaged, n, r.at)
	}
	end := r.at + intconv.Clamp[int](n)
	b := r.c.data[r.at:end]
	r.at = end
	return b, nil
}

// left is how many bytes follow the cursor.
func (r *crateCursor) left() uint64 { return intconv.Clamp[uint64](len(r.c.data) - r.at) }

func (r *crateCursor) u32() (uint32, error) {
	b, err := r.bytes(4)
	if err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint32(b), nil
}

func (r *crateCursor) u64() (uint64, error) {
	b, err := r.bytes(8)
	if err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint64(b), nil
}

// count reads a count of elements, each at least size bytes, and
// refuses one past what the rest of the layer, or maxElements,
// holds.
func (r *crateCursor) count(size int) (int, error) {
	n, err := r.u64()
	if err != nil {
		return 0, err
	}
	return r.c.checkCount(n, r.left()/intconv.Clamp[uint64](max(size, 1)))
}

// checkCount is n, refused past most or maxElements.
func (c *crate) checkCount(n, most uint64) (int, error) {
	if n > most {
		return 0, fmt.Errorf("%w: %d elements where at most %d fit", ErrDamaged, n, most)
	}
	if limit := c.maxElements(); n > limit {
		return 0, fmt.Errorf("%w: %d elements, past %d", ErrTooLarge, n, limit)
	}
	return intconv.Clamp[int](n), nil
}

// maxElements bounds the elements of one array or structural section:
// four for each vertex or triangle the mesh may hold, so a face's
// indices fit.
func (c *crate) maxElements() uint64 {
	return 4 * intconv.Clamp[uint64](max(c.lim.vertices, c.lim.triangles))
}

// parseUSDC parses a crate layer, of version 0.4.0 or later, within
// lim, into the layer its specs make.
func parseUSDC(data []byte, lim limits) (*usdLayer, error) {
	if len(data) < crateBootstrap || string(data[:len(usdcMagic)]) != usdcMagic {
		return nil, fmt.Errorf("%w: no crate bootstrap", ErrDamaged)
	}
	c := &crate{data: data, lim: lim}
	copy(c.ver[:], data[8:11])
	if c.ver[0] != 0 || !c.atLeast(4) {
		return nil, fmt.Errorf("%w: crate version %d.%d.%d", ErrUnsupported, c.ver[0], c.ver[1], c.ver[2])
	}
	sections, err := c.toc(binary.LittleEndian.Uint64(data[16:]))
	if err != nil {
		return nil, err
	}
	for _, s := range []struct {
		name string
		read func(*crateCursor) error
	}{
		{"TOKENS", c.readTokens},
		{"STRINGS", c.readStrings},
		{"FIELDS", c.readFields},
		{"FIELDSETS", c.readFieldSets},
		{"PATHS", c.readPaths},
		{"SPECS", c.readSpecs},
	} {
		at, ok := sections[s.name]
		if !ok {
			return nil, fmt.Errorf("%w: no %s section", ErrDamaged, s.name)
		}
		r, err := c.cursor(at)
		if err != nil {
			return nil, err
		}
		if err := s.read(r); err != nil {
			return nil, fmt.Errorf("the %s section: %w", s.name, err)
		}
	}
	return c.layer()
}

// toc reads the table of contents at off: where each section starts.
func (c *crate) toc(off uint64) (map[string]uint64, error) {
	r, err := c.cursor(off)
	if err != nil {
		return nil, err
	}
	n, err := r.count(crateSection)
	if err != nil {
		return nil, err
	}
	out := make(map[string]uint64, n)
	for range n {
		b, err := r.bytes(crateSection)
		if err != nil {
			return nil, err
		}
		name, _, _ := strings.Cut(string(b[:16]), "\x00")
		out[name] = binary.LittleEndian.Uint64(b[16:])
	}
	return out, nil
}

// decompress decodes a TfFastCompression buffer: a count of chunks (0
// for one), each an LZ4 block, to at most most bytes.
func decompress(src []byte, most int) ([]byte, error) {
	if len(src) == 0 {
		return nil, fmt.Errorf("%w: an empty compressed buffer", ErrDamaged)
	}
	chunks, src := int(src[0]), src[1:]
	if chunks == 0 {
		out, err := lz4.Block(nil, src, most)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrDamaged, err)
		}
		return out, nil
	}
	var out []byte
	for range chunks {
		if len(src) < 4 {
			return nil, fmt.Errorf("%w: a compressed chunk cut short", ErrDamaged)
		}
		n := int64(int32(binary.LittleEndian.Uint32(src))) //nolint:gosec // the stored bits
		if n < 0 || n > int64(len(src)-4) {
			return nil, fmt.Errorf("%w: a compressed chunk of %d bytes", ErrDamaged, n)
		}
		var err error
		if out, err = lz4.Block(out, src[4:4+n], most-len(out)); err != nil {
			return nil, fmt.Errorf("%w: %w", ErrDamaged, err)
		}
		src = src[4+n:]
	}
	return out, nil
}

// compressedInts reads n integers stored compressed (USD's integer
// coding): a size, then that many bytes of a TfFastCompression buffer
// of the most common difference between neighbours, two bits of code
// for each integer, and the differences the codes do not give, each as
// small as it fits. wide reads 64-bit integers, else 32-bit ones, which
// wrap as they add.
func (r *crateCursor) compressedInts(n int, wide bool) ([]int64, error) {
	size, err := r.u64()
	if err != nil {
		return nil, err
	}
	src, err := r.bytes(size)
	if err != nil {
		return nil, err
	}
	width := 4
	if wide {
		width = 8
	}
	codes := (2*n + 7) / 8
	enc, err := decompress(src, width+codes+n*width)
	if err != nil {
		return nil, err
	}
	if len(enc) < width+codes {
		return nil, fmt.Errorf("%w: %d integers coded in %d bytes", ErrDamaged, n, len(enc))
	}
	common := readSigned(enc, width)
	vints := enc[width+codes:]
	sizes := [4]int{0, 1, 2, width}
	if wide {
		sizes = [4]int{0, 2, 4, 8}
	}
	out := make([]int64, n)
	var prev int64
	for i := range n {
		code := enc[width+i/4] >> (2 * (i % 4)) & 3
		d := common
		if code != 0 {
			s := sizes[code]
			if len(vints) < s {
				return nil, fmt.Errorf("%w: coded integers cut short", ErrDamaged)
			}
			d, vints = readSigned(vints, s), vints[s:]
		}
		prev += d
		if !wide {
			prev = int64(int32(prev)) //nolint:gosec // 32-bit integers wrap as they add
		}
		out[i] = prev
	}
	return out, nil
}

// readSigned is the little-endian signed integer of size bytes b
// begins with.
func readSigned(b []byte, size int) int64 {
	switch size {
	case 1:
		return int64(int8(b[0])) //nolint:gosec // the stored bits
	case 2:
		return int64(int16(binary.LittleEndian.Uint16(b))) //nolint:gosec // the stored bits
	case 4:
		return int64(int32(binary.LittleEndian.Uint32(b))) //nolint:gosec // the stored bits
	}
	return int64(binary.LittleEndian.Uint64(b)) //nolint:gosec // the stored bits
}

// indices reads n compressed 32-bit integers, each an index below most.
func (r *crateCursor) indices(n int, most int) ([]uint32, error) {
	vals, err := r.compressedInts(n, false)
	if err != nil {
		return nil, err
	}
	out := make([]uint32, n)
	for i, v := range vals {
		u := uint32(v) //nolint:gosec // the stored bits
		if most >= 0 && int64(u) >= int64(most) {
			return nil, fmt.Errorf("%w: the index %d of %d", ErrDamaged, u, most)
		}
		out[i] = u
	}
	return out, nil
}

func (c *crate) readTokens(r *crateCursor) error {
	n, err := r.count(1)
	if err != nil {
		return err
	}
	size, err := r.u64()
	if err != nil {
		return err
	}
	if size > intconv.Clamp[uint64](c.lim.input) {
		return fmt.Errorf("%w: %d bytes of tokens", ErrTooLarge, size)
	}
	compSize, err := r.u64()
	if err != nil {
		return err
	}
	comp, err := r.bytes(compSize)
	if err != nil {
		return err
	}
	chars, err := decompress(comp, intconv.Clamp[int](size))
	if err != nil {
		return err
	}
	c.tokens = make([]string, 0, n)
	for len(c.tokens) < n {
		end := slices.Index(chars, 0)
		if end < 0 {
			return fmt.Errorf("%w: %d tokens of %d", ErrDamaged, len(c.tokens), n)
		}
		c.tokens = append(c.tokens, string(chars[:end]))
		chars = chars[end+1:]
	}
	return nil
}

func (c *crate) readStrings(r *crateCursor) error {
	n, err := r.count(4)
	if err != nil {
		return err
	}
	c.strs = make([]uint32, n)
	for i := range c.strs {
		v, err := r.u32()
		if err != nil {
			return err
		}
		if int64(v) >= int64(len(c.tokens)) {
			return fmt.Errorf("%w: string %d is token %d of %d", ErrDamaged, i, v, len(c.tokens))
		}
		c.strs[i] = v
	}
	return nil
}

func (c *crate) readFields(r *crateCursor) error {
	n, err := r.count(0)
	if err != nil {
		return err
	}
	toks, err := r.indices(n, len(c.tokens))
	if err != nil {
		return err
	}
	size, err := r.u64()
	if err != nil {
		return err
	}
	comp, err := r.bytes(size)
	if err != nil {
		return err
	}
	reps, err := decompress(comp, n*8)
	if err != nil {
		return err
	}
	if len(reps) != n*8 {
		return fmt.Errorf("%w: %d bytes of reps for %d fields", ErrDamaged, len(reps), n)
	}
	c.fields = make([]crateField, n)
	for i := range c.fields {
		c.fields[i] = crateField{token: toks[i], rep: binary.LittleEndian.Uint64(reps[i*8:])}
	}
	return nil
}

// noField ends a field set.
const noField = ^uint32(0)

func (c *crate) readFieldSets(r *crateCursor) error {
	n, err := r.count(0)
	if err != nil {
		return err
	}
	if c.fieldSets, err = r.indices(n, -1); err != nil {
		return err
	}
	for _, f := range c.fieldSets {
		if f != noField && int64(f) >= int64(len(c.fields)) {
			return fmt.Errorf("%w: field %d of %d", ErrDamaged, f, len(c.fields))
		}
	}
	return nil
}

// readPaths reads the paths, a tree each of whose nodes names its
// element (a token, negative for a property) and says whether a child
// follows it and where its next sibling lies.
func (c *crate) readPaths(r *crateCursor) error {
	total, err := r.count(0)
	if err != nil {
		return err
	}
	n, err := r.count(0)
	if err != nil {
		return err
	}
	idx, err := r.indices(n, total)
	if err != nil {
		return err
	}
	elems, err := r.compressedInts(n, false)
	if err != nil {
		return err
	}
	jumps, err := r.compressedInts(n, false)
	if err != nil {
		return err
	}
	c.paths = make([]string, total)
	type pending struct {
		at     int
		parent string
	}
	visited := make([]bool, n)
	stack := []pending{{at: 0}}
	for len(stack) > 0 {
		p := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for cur, parent := p.at, p.parent; ; {
			if cur < 0 || cur >= n || visited[cur] {
				return fmt.Errorf("%w: path node %d of %d, or one reached twice", ErrDamaged, cur, n)
			}
			visited[cur] = true
			path, err := c.pathOf(parent, elems[cur])
			if err != nil {
				return err
			}
			c.paths[idx[cur]] = path
			jump := jumps[cur]
			child, sibling := jump > 0 || jump == -1, jump >= 0
			switch {
			case child && sibling:
				stack = append(stack, pending{at: cur + int(jump), parent: parent})
				cur, parent = cur+1, path
			case child:
				cur, parent = cur+1, path
			case sibling:
				cur++
			}
			if !child && !sibling {
				break
			}
		}
	}
	return nil
}

// pathOf is the path of the element elem under parent: the root where
// there is no parent, a property where elem is negative, else a child,
// a variant selection and a prim in a variant following their parent
// with no slash, as Sdf writes them (/A{set=variant}Child).
func (c *crate) pathOf(parent string, elem int64) (string, error) {
	if parent == "" {
		return "/", nil
	}
	tok := elem
	if tok < 0 {
		tok = -tok
	}
	if tok >= int64(len(c.tokens)) {
		return "", fmt.Errorf("%w: path element token %d of %d", ErrDamaged, tok, len(c.tokens))
	}
	name := c.tokens[tok]
	switch {
	case elem < 0:
		return parent + "." + name, nil
	case parent == "/":
		return "/" + name, nil
	case strings.HasPrefix(name, "{"), strings.HasSuffix(parent, "}"):
		return parent + name, nil
	}
	return parent + "/" + name, nil
}

func (c *crate) readSpecs(r *crateCursor) error {
	n, err := r.count(0)
	if err != nil {
		return err
	}
	paths, err := r.indices(n, len(c.paths))
	if err != nil {
		return err
	}
	sets, err := r.indices(n, len(c.fieldSets))
	if err != nil {
		return err
	}
	kinds, err := r.indices(n, -1)
	if err != nil {
		return err
	}
	c.specs = make([]crateSpec, n)
	for i := range c.specs {
		c.specs[i] = crateSpec{path: paths[i], fieldSet: sets[i], kind: kinds[i]}
	}
	return nil
}

// specFields are the fields of the spec s, by name.
func (c *crate) specFields(s crateSpec) map[string]uint64 {
	out := make(map[string]uint64)
	for _, f := range c.fieldSets[s.fieldSet:] {
		if f == noField {
			break
		}
		field := c.fields[f]
		out[c.tokens[field.token]] = field.rep
	}
	return out
}

// layer is the layer the specs make: the pseudo-root's metadata, the
// prims, in the order their parents' primChildren give, their
// attributes and relationships, and their variants, each a prim of its
// owner's path holding what selecting it adds (its own specs' paths
// name it in braces: /A{set=variant}Child).
func (c *crate) layer() (*usdLayer, error) {
	l := &usdLayer{meta: make(map[string]usdValue), byPath: make(map[string]*usdPrim)}
	specs := make(map[string]*usdPrim)
	childOrder := make(map[string][]string)
	type owned struct {
		owner, name string
		kind        uint32
		fields      map[string]uint64
		prim        *usdPrim
	}
	var prims, variants, props []owned
	for _, s := range c.specs {
		raw := c.paths[s.path]
		if raw == "" {
			continue
		}
		fields := c.specFields(s)
		switch s.kind {
		case cratePseudoRoot:
			if err := c.meta(fields, l.meta); err != nil {
				return nil, err
			}
			if names, err := c.texts(fields, "primChildren"); err == nil {
				childOrder["/"] = names
			}
		case cratePrim:
			p, err := c.prim(stripVariants(raw), fields)
			if err != nil {
				return nil, fmt.Errorf("the prim %s: %w", raw, err)
			}
			specs[raw] = p
			if !strings.Contains(raw, "{") {
				l.byPath[raw] = p
			}
			owner, _ := splitPrimPath(raw)
			prims = append(prims, owned{owner: owner, prim: p})
			if names, err := c.texts(fields, "primChildren"); err == nil {
				childOrder[raw] = names
			}
		case crateVariant:
			open := strings.LastIndexByte(raw, '{')
			set, sel, ok := strings.Cut(strings.TrimSuffix(raw[open+1:], "}"), "=")
			if open < 0 || !ok || !strings.HasSuffix(raw, "}") {
				return nil, fmt.Errorf("%w: the variant path %s", ErrDamaged, raw)
			}
			v := &usdPrim{spec: "over", path: stripVariants(raw), props: make(map[string]*usdProp), meta: make(map[string]usdValue)}
			if err := c.meta(fields, v.meta); err != nil {
				return nil, fmt.Errorf("the variant %s: %w", raw, err)
			}
			specs[raw] = v
			variants = append(variants, owned{owner: raw[:open], name: set + "=" + sel, prim: v})
			if names, err := c.texts(fields, "primChildren"); err == nil {
				childOrder[raw] = names
			}
		case crateAttribute, crateRelationship:
			dot := strings.LastIndexByte(raw, '.')
			if dot < 0 {
				return nil, fmt.Errorf("%w: the property path %s", ErrDamaged, raw)
			}
			props = append(props, owned{owner: raw[:dot], name: raw[dot+1:], kind: s.kind, fields: fields})
		}
	}
	for _, p := range props {
		owner := specs[p.owner]
		if owner == nil {
			continue
		}
		prop, err := c.property(p.fields, p.kind == crateRelationship)
		if err != nil {
			return nil, fmt.Errorf("the property %s.%s: %w", p.owner, p.name, err)
		}
		owner.props[p.name] = prop
	}
	for _, v := range variants {
		owner := specs[v.owner]
		if owner == nil {
			continue
		}
		set, sel, _ := strings.Cut(v.name, "=")
		if owner.variantSets == nil {
			owner.variantSets = make(map[string]map[string]*usdPrim)
		}
		if owner.variantSets[set] == nil {
			owner.variantSets[set] = make(map[string]*usdPrim)
		}
		owner.variantSets[set][sel] = v.prim
	}
	children := make(map[string][]*usdPrim)
	var parents []string
	for _, p := range prims {
		if _, ok := children[p.owner]; !ok {
			parents = append(parents, p.owner)
		}
		children[p.owner] = append(children[p.owner], p.prim)
	}
	for _, parent := range parents {
		kids := children[parent]
		if names, ok := childOrder[parent]; ok {
			slices.SortStableFunc(kids, func(a, b *usdPrim) int {
				return orderOf(names, a.path) - orderOf(names, b.path)
			})
		}
		if parent == "/" {
			l.roots = kids
		} else if p := specs[parent]; p != nil {
			p.children = kids
		}
	}
	return l, nil
}

// splitPrimPath is the spec path a prim's spec path raw is under (a
// prim's, a variant's, or the root) and its name.
func splitPrimPath(raw string) (string, string) {
	i := strings.LastIndexAny(raw, "/}")
	switch {
	case i < 0:
		return "/", raw
	case raw[i] == '}':
		return raw[:i+1], raw[i+1:]
	case i == 0:
		return "/", raw[1:]
	}
	return raw[:i], raw[i+1:]
}

// stripVariants is the spec path raw without the variant selections
// in it: the path of the prim it composes into.
func stripVariants(raw string) string {
	var b strings.Builder
	for len(raw) > 0 {
		open := strings.IndexByte(raw, '{')
		if open < 0 {
			b.WriteString(raw)
			break
		}
		b.WriteString(raw[:open])
		end := strings.IndexByte(raw[open:], '}')
		if end < 0 {
			break
		}
		raw = raw[open+end+1:]
		if len(raw) > 0 && raw[0] != '.' && raw[0] != '{' {
			b.WriteByte('/')
		}
	}
	return b.String()
}

// orderOf is where the prim at path stands among its parent's names,
// those not named last.
func orderOf(names []string, path string) int {
	if i := slices.Index(names, path[strings.LastIndexByte(path, '/')+1:]); i >= 0 {
		return i
	}
	return len(names)
}

// crateMeta are the fields of the metadata a model is drawn with, each
// by the name USDA gives it.
var crateMeta = []struct{ field, name string }{
	{"upAxis", "upAxis"},
	{"active", "active"},
	{"defaultPrim", "defaultPrim"},
	{"subLayers", "subLayers"},
	{"references", "references"},
	{"payload", "payload"},
	{"variantSelection", "variants"},
	{"inheritPaths", "inherits"},
	{"specializes", "specializes"},
}

// meta reads the layer's or a prim's metadata a model is drawn with:
// its sublayers as assets, as USDA has them.
func (c *crate) meta(fields map[string]uint64, into map[string]usdValue) error {
	for _, m := range crateMeta {
		rep, ok := fields[m.field]
		if !ok {
			continue
		}
		v, err := c.value(rep)
		if err != nil {
			return fmt.Errorf("%s: %w", m.field, err)
		}
		if m.name == "subLayers" && v.kind == usdText {
			v = usdValue{kind: usdAsset, array: true, strs: v.strs, prims: make([]string, len(v.strs))}
		}
		into[m.name] = v
	}
	return nil
}

// texts is the text values of the field name, an error where it has
// none.
func (c *crate) texts(fields map[string]uint64, name string) ([]string, error) {
	rep, ok := fields[name]
	if !ok {
		return nil, fmt.Errorf("%w: no %s", ErrDamaged, name)
	}
	v, err := c.value(rep)
	if err != nil {
		return nil, err
	}
	if v.kind != usdText {
		return nil, fmt.Errorf("%w: %s holds no text", ErrDamaged, name)
	}
	return v.strs, nil
}

// prim is the prim at path its fields make: its specifier, type and
// metadata.
func (c *crate) prim(path string, fields map[string]uint64) (*usdPrim, error) {
	p := &usdPrim{spec: "over", path: path, props: make(map[string]*usdProp), meta: make(map[string]usdValue)}
	if rep, ok := fields["specifier"]; ok {
		v := rep & cratePayload
		if crateType(rep) != crateSpecifier || v >= uint64(len(crateSpecifiers)) {
			return nil, fmt.Errorf("%w: the specifier %#x", ErrDamaged, rep)
		}
		p.spec = crateSpecifiers[v]
	}
	if names, err := c.texts(fields, "typeName"); err == nil && len(names) == 1 {
		p.typeName = names[0]
	}
	return p, c.meta(fields, p.meta)
}

// property is the attribute or relationship its fields make: its
// default, else its earliest time sample, what it connects to or
// targets, its interpolation and element size.
func (c *crate) property(fields map[string]uint64, rel bool) (*usdProp, error) {
	p := &usdProp{}
	links := "connectionPaths"
	if rel {
		links = "targetPaths"
	}
	for name, rep := range fields {
		switch name {
		case "default", "timeSamples", links, "interpolation", "elementSize":
		default:
			continue
		}
		v, err := c.value(rep)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		switch name {
		case "default":
			p.value = v
		case "timeSamples":
			if _, ok := fields["default"]; !ok {
				p.value, p.sampled = v, true
			}
		case links:
			if v.kind == usdPath {
				p.connect = v.strs
			}
		case "interpolation":
			if v.kind == usdText && len(v.strs) == 1 {
				p.interp = v.strs[0]
			}
		case "elementSize":
			if v.kind == usdNumbers && len(v.nums) == 1 && v.nums[0] >= 1 && v.nums[0] <= 64 {
				p.elementSize = int(v.nums[0])
			}
		}
	}
	return p, nil
}

func crateType(rep uint64) int { return int(rep >> 48 & 0xff) }

// crateScalar is how a numeric type's components are stored: how many,
// how many bytes each, and how one reads.
type crateScalar struct {
	n, size int
	read    func([]byte) float64
}

func f64(b []byte) float64 { return math.Float64frombits(binary.LittleEndian.Uint64(b)) }
func f32b(b []byte) float64 {
	return float64(math.Float32frombits(binary.LittleEndian.Uint32(b)))
}
func f16(b []byte) float64 { return halfToFloat(binary.LittleEndian.Uint16(b)) }
func i32(b []byte) float64 { return float64(readSigned(b, 4)) }

// crateScalars are the numeric types by their type.
var crateScalars = func() map[int]crateScalar {
	m := map[int]crateScalar{
		crateBool:   {1, 1, func(b []byte) float64 { return float64(b[0]) }},
		crateUChar:  {1, 1, func(b []byte) float64 { return float64(b[0]) }},
		crateInt:    {1, 4, i32},
		crateUInt:   {1, 4, func(b []byte) float64 { return float64(binary.LittleEndian.Uint32(b)) }},
		crateInt64:  {1, 8, func(b []byte) float64 { return float64(readSigned(b, 8)) }},
		crateUInt64: {1, 8, func(b []byte) float64 { return float64(binary.LittleEndian.Uint64(b)) }},
		crateHalf:   {1, 2, f16},
		crateFloat:  {1, 4, f32b},
		crateDouble: {1, 8, f64},
		13:          {4, 8, f64},
		14:          {9, 8, f64},
		15:          {16, 8, f64},
		16:          {4, 8, f64},
		17:          {4, 4, f32b},
		18:          {4, 2, f16},
	}
	reads := []func([]byte) float64{f64, f32b, f16, i32}
	sizes := []int{8, 4, 2, 4}
	for dim := 2; dim <= 4; dim++ {
		for k := range 4 {
			m[crateVec2d+(dim-2)*4+k] = crateScalar{dim, sizes[k], reads[k]}
		}
	}
	return m
}()

// value is the value rep stands for, as usdValue holds it: numbers,
// text, asset paths, prim paths or, for a type a model is not drawn
// from, usdOther.
func (c *crate) value(rep uint64) (usdValue, error) {
	t, payload := crateType(rep), rep&cratePayload
	if rep&crateIsArray != 0 {
		return c.array(t, rep)
	}
	inline := uint32(payload) //nolint:gosec // the payload's low 32 bits
	switch t {
	case crateBool:
		return usdValue{kind: usdText, strs: []string{strconv.FormatBool(inline != 0)}}, nil
	case crateToken, crateString, crateAssetPath:
		s, err := c.text(t, inline)
		if err != nil {
			return usdValue{}, err
		}
		kind := usdText
		if t == crateAssetPath {
			kind = usdAsset
		}
		return usdValue{kind: kind, strs: []string{s}}, nil
	case crateSpecifier, 43, 44:
		return usdValue{kind: usdNumbers, nums: []float64{float64(inline)}, width: 1}, nil
	case crateTokenVector, crateStringVec, cratePathVector:
		return c.indexVector(t, payload)
	case cratePathListOp:
		return c.pathListOp(payload)
	case crateRefListOp, cratePayloadList:
		return c.arcListOp(payload, t == crateRefListOp)
	case crateOnePayload:
		return c.arcs(payload, false, 1)
	case crateVariantSel:
		return c.selections(payload)
	case crateDoubleVec:
		return c.doubles(payload)
	case crateTimeSamples:
		return c.firstSample(payload)
	}
	s, ok := crateScalars[t]
	if !ok {
		return usdValue{}, nil
	}
	return c.scalar(t, s, rep)
}

// text is the text the inlined index i of type t names: a token, a
// string's token, an asset path's token.
func (c *crate) text(t int, i uint32) (string, error) {
	if t == crateString {
		if int64(i) >= int64(len(c.strs)) {
			return "", fmt.Errorf("%w: string %d of %d", ErrDamaged, i, len(c.strs))
		}
		i = c.strs[i]
	}
	if int64(i) >= int64(len(c.tokens)) {
		return "", fmt.Errorf("%w: token %d of %d", ErrDamaged, i, len(c.tokens))
	}
	return c.tokens[i], nil
}

// scalar is a numeric value of type t: inlined (a 32-bit value of its
// own type or, widened, a float; a vector's int8 components; a
// matrix's int8 diagonal) or at its payload, a quaternion's real part
// first as USDA writes it.
func (c *crate) scalar(t int, s crateScalar, rep uint64) (usdValue, error) {
	payload := rep & cratePayload
	out := usdValue{kind: usdNumbers, width: s.n, nums: make([]float64, s.n)}
	inline := uint32(payload) //nolint:gosec // the payload's low 32 bits
	switch {
	case rep&crateIsInlined == 0 && (s.n > 1 || s.size == 8):
		r, err := c.cursor(payload)
		if err != nil {
			return usdValue{}, err
		}
		b, err := r.bytes(intconv.Clamp[uint64](s.n * s.size))
		if err != nil {
			return usdValue{}, err
		}
		for k := range s.n {
			out.nums[k] = s.read(b[k*s.size:])
		}
	case s.n == 1 && (t == crateDouble || t == crateFloat):
		out.nums[0] = float64(math.Float32frombits(inline))
	case s.n == 1 && (t == crateInt64 || t == crateInt):
		out.nums[0] = float64(int32(inline)) //nolint:gosec // the stored bits
	case s.n == 1 && t == crateHalf:
		out.nums[0] = halfToFloat(uint16(inline)) //nolint:gosec // the payload's low 16 bits
	case s.n == 1:
		out.nums[0] = float64(inline)
	case t >= crateMatrix2d && t <= crateMatrix4d:
		dim := map[int]int{4: 2, 9: 3, 16: 4}[s.n]
		for i := range dim {
			out.nums[i*dim+i] = float64(int8(inline >> (8 * i))) //nolint:gosec // the payload's bytes
		}
	default:
		for k := range s.n {
			out.nums[k] = float64(int8(inline >> (8 * k))) //nolint:gosec // the payload's bytes
		}
	}
	if t >= crateQuatd && t <= crateQuath {
		out.nums = append(out.nums[3:], out.nums[:3]...)
	}
	return out, nil
}

// array is an array value of type t: a count (with a rank before it
// before version 0.5.0, 32 bits before 0.7.0), then its elements,
// integers and floating point ones possibly compressed.
func (c *crate) array(t int, rep uint64) (usdValue, error) {
	payload := rep & cratePayload
	out := usdValue{array: true}
	if payload == 0 {
		return out, nil
	}
	r, err := c.cursor(payload)
	if err != nil {
		return usdValue{}, err
	}
	if !c.atLeast(5) {
		if _, err := r.u32(); err != nil {
			return usdValue{}, err
		}
	}
	var n64 uint64
	if c.atLeast(7) {
		n64, err = r.u64()
	} else {
		var n32 uint32
		n32, err = r.u32()
		n64 = uint64(n32)
	}
	if err != nil {
		return usdValue{}, err
	}
	switch t {
	case crateToken, crateString, crateAssetPath:
		n, err := c.checkCount(n64, r.left()/4)
		if err != nil {
			return usdValue{}, err
		}
		out.kind, out.strs = usdText, make([]string, n)
		if t == crateAssetPath {
			out.kind, t = usdAsset, crateString
		}
		for i := range n {
			v, err := r.u32()
			if err != nil {
				return usdValue{}, err
			}
			if out.strs[i], err = c.text(t, v); err != nil {
				return usdValue{}, err
			}
		}
		return out, nil
	}
	s, ok := crateScalars[t]
	if !ok {
		return usdValue{kind: usdOther, array: true}, nil
	}
	n, err := c.checkCount(n64, c.maxElements())
	if err != nil {
		return usdValue{}, err
	}
	out.kind, out.width = usdNumbers, s.n
	compressed := rep&crateIsCompressed != 0 && n >= crateMinCompressed
	switch {
	case compressed && s.n == 1 && (t == crateInt || t == crateUInt || t == crateInt64 || t == crateUInt64):
		vals, err := r.compressedInts(n, s.size == 8)
		if err != nil {
			return usdValue{}, err
		}
		out.nums = make([]float64, n)
		for i, v := range vals {
			if t == crateUInt {
				v = int64(uint32(v)) //nolint:gosec // the stored bits
			}
			out.nums[i] = float64(v)
		}
		return out, nil
	case compressed && s.n == 1 && (t == crateHalf || t == crateFloat || t == crateDouble):
		out.nums, err = r.compressedFloats(n, s)
		return out, err
	}
	if _, err := c.checkCount(n64, r.left()/intconv.Clamp[uint64](s.n*s.size)); err != nil {
		return usdValue{}, err
	}
	b, err := r.bytes(n64 * intconv.Clamp[uint64](s.n*s.size))
	if err != nil {
		return usdValue{}, err
	}
	out.nums = make([]float64, n*s.n)
	for i := range out.nums {
		out.nums[i] = s.read(b[i*s.size:])
	}
	if t >= crateQuatd && t <= crateQuath {
		for i := 0; i < len(out.nums); i += 4 {
			q := out.nums[i : i+4]
			q[0], q[1], q[2], q[3] = q[3], q[0], q[1], q[2]
		}
	}
	return out, nil
}

// crateMinCompressed is the fewest elements an array is stored
// compressed in.
const crateMinCompressed = 16

// compressedFloats reads n floating point values stored compressed: as
// integers ('i'), or as indices into a table of the values ('t').
func (r *crateCursor) compressedFloats(n int, s crateScalar) ([]float64, error) {
	code, err := r.bytes(1)
	if err != nil {
		return nil, err
	}
	out := make([]float64, n)
	switch code[0] {
	case 'i':
		vals, err := r.compressedInts(n, false)
		if err != nil {
			return nil, err
		}
		for i, v := range vals {
			out[i] = float64(v)
		}
	case 't':
		size, err := r.u32()
		if err != nil {
			return nil, err
		}
		if uint64(size) > r.left()/intconv.Clamp[uint64](s.size) {
			return nil, fmt.Errorf("%w: a table of %d values", ErrDamaged, size)
		}
		lut, err := r.bytes(uint64(size) * intconv.Clamp[uint64](s.size))
		if err != nil {
			return nil, err
		}
		idx, err := r.indices(n, int(size))
		if err != nil {
			return nil, err
		}
		for i, k := range idx {
			out[i] = s.read(lut[int(k)*s.size:])
		}
	default:
		return nil, fmt.Errorf("%w: floating point values compressed as %q", ErrDamaged, code[0])
	}
	return out, nil
}

// indexVector is a vector of tokens, strings or paths at off: a count
// and an index each.
func (c *crate) indexVector(t int, off uint64) (usdValue, error) {
	r, err := c.cursor(off)
	if err != nil {
		return usdValue{}, err
	}
	n, err := r.count(4)
	if err != nil {
		return usdValue{}, err
	}
	out := usdValue{kind: usdText, array: true, strs: make([]string, n)}
	if t == cratePathVector {
		out.kind = usdPath
	}
	for i := range n {
		v, err := r.u32()
		if err != nil {
			return usdValue{}, err
		}
		switch t {
		case cratePathVector:
			out.strs[i], err = c.path(v)
		case crateStringVec:
			out.strs[i], err = c.text(crateString, v)
		default:
			out.strs[i], err = c.text(crateToken, v)
		}
		if err != nil {
			return usdValue{}, err
		}
	}
	return out, nil
}

func (c *crate) path(i uint32) (string, error) {
	if int64(i) >= int64(len(c.paths)) || c.paths[i] == "" {
		return "", fmt.Errorf("%w: path %d of %d", ErrDamaged, i, len(c.paths))
	}
	return c.paths[i], nil
}

// The bits of a list op's header that say which of its lists follow.
const (
	listExplicit = 1 << 1
	listAdded    = 1 << 2
	listDeleted  = 1 << 3
	listOrdered  = 1 << 4
	listPrepend  = 1 << 5
	listAppend   = 1 << 6
)

// pathListOp is a list op of paths at off: its explicit paths, else
// those it prepends, adds and appends.
func (c *crate) pathListOp(off uint64) (usdValue, error) {
	r, err := c.cursor(off)
	if err != nil {
		return usdValue{}, err
	}
	head, err := r.bytes(1)
	if err != nil {
		return usdValue{}, err
	}
	out := usdValue{kind: usdPath, array: true}
	var explicit []string
	for _, bit := range []byte{listExplicit, listAdded, listPrepend, listAppend, listDeleted, listOrdered} {
		if head[0]&bit == 0 {
			continue
		}
		n, err := r.count(4)
		if err != nil {
			return usdValue{}, err
		}
		for range n {
			v, err := r.u32()
			if err != nil {
				return usdValue{}, err
			}
			p, err := c.path(v)
			if err != nil {
				return usdValue{}, err
			}
			switch bit {
			case listExplicit:
				explicit = append(explicit, p)
			case listAdded, listPrepend, listAppend:
				out.strs = append(out.strs, p)
			}
		}
	}
	if head[0]&listExplicit != 0 {
		out.strs = explicit
	}
	return out, nil
}

// arcListOp is a list op of references (ref) or payloads at off: the
// assets and prim paths of its explicit items, else of those it
// prepends, adds and appends.
func (c *crate) arcListOp(off uint64, ref bool) (usdValue, error) {
	r, err := c.cursor(off)
	if err != nil {
		return usdValue{}, err
	}
	head, err := r.bytes(1)
	if err != nil {
		return usdValue{}, err
	}
	out := usdValue{kind: usdAsset, array: true}
	var explicit usdValue
	for _, bit := range []byte{listExplicit, listAdded, listPrepend, listAppend, listDeleted, listOrdered} {
		if head[0]&bit == 0 {
			continue
		}
		n, err := r.count(8)
		if err != nil {
			return usdValue{}, err
		}
		items, err := c.readArcs(r, ref, n)
		if err != nil {
			return usdValue{}, err
		}
		switch bit {
		case listExplicit:
			explicit = items
		case listAdded, listPrepend, listAppend:
			out.strs, out.prims = append(out.strs, items.strs...), append(out.prims, items.prims...)
		}
	}
	if head[0]&listExplicit != 0 {
		explicit.kind, explicit.array = usdAsset, true
		return explicit, nil
	}
	return out, nil
}

// arcs is n references (ref) or payloads at off.
func (c *crate) arcs(off uint64, ref bool, n int) (usdValue, error) {
	r, err := c.cursor(off)
	if err != nil {
		return usdValue{}, err
	}
	out, err := c.readArcs(r, ref, n)
	out.kind = usdAsset
	return out, err
}

// readArcs reads n references (ref) or payloads: each an asset path (a
// string), a prim path (empty for the layer's default prim) and a layer
// offset (for a payload from version 0.8.0), a reference then its
// custom data, read past.
func (c *crate) readArcs(r *crateCursor, ref bool, n int) (usdValue, error) {
	out := usdValue{kind: usdAsset}
	for range n {
		a, err := r.u32()
		if err != nil {
			return usdValue{}, err
		}
		asset, err := c.text(crateString, a)
		if err != nil {
			return usdValue{}, err
		}
		p, err := r.u32()
		if err != nil {
			return usdValue{}, err
		}
		if int64(p) >= int64(len(c.paths)) {
			return usdValue{}, fmt.Errorf("%w: path %d of %d", ErrDamaged, p, len(c.paths))
		}
		if ref || c.atLeast(8) {
			if _, err := r.bytes(16); err != nil {
				return usdValue{}, err
			}
		}
		if ref {
			if err := r.skipDictionary(); err != nil {
				return usdValue{}, err
			}
		}
		out.strs, out.prims = append(out.strs, asset), append(out.prims, c.paths[p])
	}
	return out, nil
}

// skipDictionary reads past a dictionary: a count, then each entry's
// key (a string) and value (a jump to its rep, and the rep).
func (r *crateCursor) skipDictionary() error {
	n, err := r.count(12)
	if err != nil {
		return err
	}
	for range n {
		if _, err := r.u32(); err != nil {
			return err
		}
		if err := r.jump(); err != nil {
			return err
		}
		if _, err := r.u64(); err != nil {
			return err
		}
	}
	return nil
}

// selections are the variant selections at off: a count, then each
// set's name and the variant selected, both strings.
func (c *crate) selections(off uint64) (usdValue, error) {
	r, err := c.cursor(off)
	if err != nil {
		return usdValue{}, err
	}
	n, err := r.count(8)
	if err != nil {
		return usdValue{}, err
	}
	out := usdValue{kind: usdDict, dict: make(map[string]usdValue, n)}
	for range n {
		var kv [2]string
		for k := range kv {
			i, err := r.u32()
			if err != nil {
				return usdValue{}, err
			}
			if kv[k], err = c.text(crateString, i); err != nil {
				return usdValue{}, err
			}
		}
		out.dict[kv[0]] = usdValue{kind: usdText, strs: []string{kv[1]}}
	}
	return out, nil
}

// doubles is a vector of doubles at off.
func (c *crate) doubles(off uint64) (usdValue, error) {
	r, err := c.cursor(off)
	if err != nil {
		return usdValue{}, err
	}
	n, err := r.count(8)
	if err != nil {
		return usdValue{}, err
	}
	b, err := r.bytes(intconv.Clamp[uint64](n) * 8)
	if err != nil {
		return usdValue{}, err
	}
	out := usdValue{kind: usdNumbers, array: true, width: 1, nums: make([]float64, n)}
	for i := range out.nums {
		out.nums[i] = f64(b[i*8:])
	}
	return out, nil
}

// firstSample is the value at the earliest time of the time samples at
// off: a jump to the rep of their times, a jump to their count, and a
// rep for each.
func (c *crate) firstSample(off uint64) (usdValue, error) {
	r, err := c.cursor(off)
	if err != nil {
		return usdValue{}, err
	}
	if err := r.jump(); err != nil {
		return usdValue{}, err
	}
	timesRep, err := r.u64()
	if err != nil {
		return usdValue{}, err
	}
	if crateType(timesRep) == crateTimeSamples {
		return usdValue{}, fmt.Errorf("%w: time samples timed by time samples", ErrDamaged)
	}
	times, err := c.value(timesRep)
	if err != nil {
		return usdValue{}, err
	}
	if err := r.jump(); err != nil {
		return usdValue{}, err
	}
	n, err := r.count(8)
	if err != nil {
		return usdValue{}, err
	}
	if times.kind != usdNumbers || len(times.nums) != n || n == 0 {
		return usdValue{}, fmt.Errorf("%w: %d samples at %d times", ErrDamaged, n, len(times.nums))
	}
	first := 0
	for i, t := range times.nums {
		if t < times.nums[first] {
			first = i
		}
	}
	r.at += first * 8
	rep, err := r.u64()
	if err != nil {
		return usdValue{}, err
	}
	if crateType(rep) == crateTimeSamples {
		return usdValue{}, fmt.Errorf("%w: a time sample of time samples", ErrDamaged)
	}
	return c.value(rep)
}

// jump moves on by the offset it reads, from where the offset began.
func (r *crateCursor) jump() error {
	start := r.at
	off, err := r.u64()
	if err != nil {
		return err
	}
	to := int64(start) + int64(off)                  //nolint:gosec // the stored bits
	if int64(off) < 8 || to > int64(len(r.c.data)) { //nolint:gosec // as above
		return fmt.Errorf("%w: a jump of %d at %d", ErrDamaged, int64(off), start) //nolint:gosec // as above
	}
	r.at = int(to)
	return nil
}

// halfToFloat is the IEEE half-precision value h.
func halfToFloat(h uint16) float64 {
	sign := 1.0
	if h&0x8000 != 0 {
		sign = -1
	}
	exp, frac := int(h>>10&0x1f), float64(h&0x3ff)
	switch exp {
	case 0:
		return sign * math.Ldexp(frac, -24)
	case 31:
		if frac != 0 {
			return math.NaN()
		}
		return math.Inf(int(sign))
	}
	return sign * math.Ldexp(1+float64(frac/1024), exp-15)
}
