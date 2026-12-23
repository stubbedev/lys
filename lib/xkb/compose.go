package xkb

import (
	"cmp"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"iter"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/xdg"
)

const (
	composeMaxLHS     = 10
	composeMaxInclude = 5
	composeMaxString  = 256
	composeMaxErrors  = 10
)

const composeFallbackLocale = "en_US.UTF-8"

var xlocaleCandidates = []string{"/usr/share/X11/locale", "/run/current-system/sw/share/X11/locale", "/usr/local/share/X11/locale"}

//go:embed Compose.en_US.UTF-8
var builtinCompose []byte

type composeSource struct {
	path    string
	builtin bool
}

func composeFile(path string) composeSource { return composeSource{path: path} }

var builtinComposeSource = composeSource{path: "(built-in " + composeFallbackLocale + " Compose)", builtin: true}

func (s composeSource) read(files Files) ([]byte, error) {
	if s.builtin {
		return builtinCompose, nil
	}
	return files.ReadFile(s.path)
}

// composeTrie is a table being parsed.
type composeTrie struct {
	children map[Keysym]*composeTrie
	leaf     bool
	sym      Keysym
	text     string
}

// ComposeTable is an immutable set of compose sequences, safe for
// concurrent use. Its nodes lie in one array, the root first and the
// children of each side by side, ordered by the keysym they are fed by,
// and what they commit in one string: a process holds a table for as long
// as it runs, and these are nothing for the collector to walk.
type ComposeTable struct {
	nodes []composeNode
	text  string
}

// composeNode is where a sequence stands. from and to bound its children
// among a table's nodes or, for a leaf, what it commits in the table's
// text.
type composeNode struct {
	key, sym Keysym
	from, to uint32
	leaf     bool
}

// composeRoot is the node of a table no sequence is in flight at.
const composeRoot = 0

// table lays the trie out as a table.
func (t *composeTrie) table() *ComposeTable {
	var text strings.Builder
	nodes, tries := []composeNode{{}}, []*composeTrie{t}
	for i := 0; i < len(nodes); i++ {
		node, trie := &nodes[i], tries[i]
		if trie.leaf {
			node.leaf, node.sym, node.from = true, trie.sym, uint32(text.Len()) //nolint:gosec // a Compose file's text
			text.WriteString(trie.text)
			node.to = uint32(text.Len()) //nolint:gosec // a Compose file's text
			continue
		}
		node.from, node.to = uint32(len(nodes)), uint32(len(nodes)+len(trie.children)) //nolint:gosec // a Compose file's sequences
		for _, key := range slices.Sorted(maps.Keys(trie.children)) {
			nodes, tries = append(nodes, composeNode{key: key}), append(tries, trie.children[key])
		}
	}
	return &ComposeTable{nodes: slices.Clip(nodes), text: text.String()}
}

func (t *ComposeTable) children(node uint32) []composeNode {
	n := t.nodes[node]
	return t.nodes[n.from:n.to]
}

// child is the node key leads to from node, which is no leaf, false when
// no sequence goes on with it.
func (t *ComposeTable) child(node uint32, key Keysym) (uint32, bool) {
	i, ok := slices.BinarySearchFunc(t.children(node), key, func(n composeNode, key Keysym) int { return cmp.Compare(n.key, key) })
	return t.nodes[node].from + uint32(i), ok //nolint:gosec // an index of nodes
}

// textOf is what the leaf n commits.
func (t *ComposeTable) textOf(n composeNode) string { return t.text[n.from:n.to] }

func (c *Context) xlocaleDir() string {
	if dir := c.getenv("XLOCALEDIR"); dir != "" {
		return dir
	}
	for _, dir := range xlocaleCandidates {
		if info, err := c.files.Stat(dir); err == nil && info.IsDir() {
			return dir
		}
	}
	return ""
}

// localeEntryKey is the left column of the first entry of the locale file
// file under dir whose right column is value, "" for none.
func (c *Context) localeEntryKey(dir, file, value string) string {
	for left, right := range c.localeEntries(dir, file) {
		if right == value {
			return left
		}
	}
	return ""
}

// localeEntryValue is the right column of the first entry of the locale
// file file under dir whose left column is key, "" for none.
func (c *Context) localeEntryValue(dir, file, key string) string {
	for left, right := range c.localeEntries(dir, file) {
		if left == key {
			return right
		}
	}
	return ""
}

// localeEntries is each entry of the locale file file under dir, its left
// and right column; none when dir is unknown or the file unreadable.
func (c *Context) localeEntries(dir, file string) iter.Seq2[string, string] {
	return func(yield func(string, string) bool) {
		if dir == "" {
			return
		}
		src, err := c.files.ReadFile(filepath.Join(dir, file))
		if err != nil {
			return
		}
		for line := range strings.SplitSeq(string(src), "\n") {
			trimmed := strings.TrimLeft(line, " \t\r\f\v")
			if trimmed == "" || trimmed[0] == '#' {
				continue
			}
			end := strings.IndexAny(trimmed, " \t\r\f\v:")
			if end < 0 {
				continue
			}
			left := trimmed[:end]
			right := strings.TrimLeft(strings.TrimPrefix(trimmed[end:], ":"), " \t\r\f\v:")
			if i := strings.IndexAny(right, " \t\r\f\v"); i >= 0 {
				right = right[:i]
			}
			if !yield(left, right) {
				return
			}
		}
	}
}

func (c *Context) localeCompose(dir, locale string) (composeSource, bool) {
	if locale == "C" {
		locale = composeFallbackLocale
	}
	resolved := c.localeEntryKey(dir, "compose.dir", locale)
	if resolved == "" && locale != composeFallbackLocale {
		installed, err := c.localeInstalled(locale)
		if err != nil {
			c.log(LogError, 0, invalidComposeLocale, "No Compose file for locale \"%s\": %v\n", locale, err)
			return composeSource{}, false
		}
		if !installed {
			c.log(LogError, 0, invalidComposeLocale, "No Compose file for locale \"%s\": locale is either invalid or not installed\n", locale)
			return composeSource{}, false
		}
		resolved = c.localeEntryKey(dir, "compose.dir", composeFallbackLocale)
		c.log(LogWarning, 0, invalidComposeLocale, "No Compose file for locale \"%s\": using locale fallback \"%s\"\n", locale, composeFallbackLocale)
	}
	switch {
	case resolved == "":
		return builtinComposeSource, true
	case filepath.IsAbs(resolved):
		return composeFile(resolved), true
	}
	return composeFile(filepath.Join(dir, resolved)), true
}

func composeLocale(getenv func(string) string, locale string) string {
	if locale != "" {
		return locale
	}
	for _, name := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		if v := getenv(name); v != "" {
			return v
		}
	}
	return "C"
}

// NewComposeTableFromLocale finds and parses the active Compose file the
// way libxkbcommon does: $XCOMPOSEFILE, $XDG_CONFIG_HOME/XCompose or
// ~/.config/XCompose, ~/.XCompose, then the locale's system file, with
// en_US.UTF-8 standing in for a locale that has none. Where the system
// has no X locale data, the built-in en_US.UTF-8 table, libX11's (see
// LICENSE.libX11), is that system file. An empty locale reads LC_ALL,
// LC_CTYPE and LANG.
func (c *Context) NewComposeTableFromLocale(locale string) (*ComposeTable, error) {
	locale = composeLocale(c.getenv, locale)
	dir := c.xlocaleDir()
	if alias := c.localeEntryValue(dir, "locale.alias", locale); alias != "" {
		locale = alias
	}
	var candidates []composeSource
	if p := c.getenv("XCOMPOSEFILE"); p != "" {
		candidates = append(candidates, composeFile(p))
	}
	env := xdg.Env(c.getenv)
	if config, ok := env.ConfigHome(); ok {
		candidates = append(candidates, composeFile(filepath.Join(config, "XCompose")))
	}
	if home, ok := env.Home(); ok {
		candidates = append(candidates, composeFile(filepath.Join(home, ".XCompose")))
	}
	if src, ok := c.localeCompose(dir, locale); ok {
		candidates = append(candidates, src)
	}
	paths := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		src, err := candidate.read(c.files)
		if err != nil {
			paths = append(paths, candidate.path)
			continue
		}
		return c.parseCompose(candidate.path, src, locale)
	}
	c.log(LogError, 0, invalidComposeLocale, "couldn't find a Compose file for locale \"%s\"\n", locale)
	return nil, fmt.Errorf("xkb: no Compose file for locale %q in %v", locale, paths)
}

// NewComposeTableFromFile parses one Compose file.
func (c *Context) NewComposeTableFromFile(path, locale string) (*ComposeTable, error) {
	src, err := c.files.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("xkb: read Compose file: %w", err)
	}
	return c.parseCompose(path, src, composeLocale(c.getenv, locale))
}

// NewComposeTableFromReader parses Compose file text read from r.
func (c *Context) NewComposeTableFromReader(r io.Reader, locale string) (*ComposeTable, error) {
	src, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("xkb: read Compose file: %w", err)
	}
	return c.parseCompose("(unknown file)", src, composeLocale(c.getenv, locale))
}

// NewComposeTableFromBuffer parses Compose file text.
func (c *Context) NewComposeTableFromBuffer(text []byte, locale string) (*ComposeTable, error) {
	return c.parseCompose("(input string)", text, composeLocale(c.getenv, locale))
}

func (c *Context) parseCompose(name string, src []byte, locale string) (*ComposeTable, error) {
	root := &composeTrie{}
	p := &composeParser{ctx: c, root: root, locale: locale}
	if err := p.parse(name, src, 0); err != nil {
		return nil, fmt.Errorf("xkb: parse Compose file: %w", err)
	}
	return root.table(), nil
}

type composeTok uint8

const (
	ctEOF composeTok = iota
	ctEOL
	ctKeysym
	ctColon
	ctBang
	ctTilde
	ctString
	ctIdent
	ctInclude
)

type composeLexer struct {
	name string
	src  string
	pos  int
	text string
}

func (l *composeLexer) next() (composeTok, error) {
	for l.pos < len(l.src) {
		switch c := l.src[l.pos]; c {
		case '\n':
			l.pos++
			return ctEOL, nil
		case ' ', '\t', '\r', '\f', '\v':
			l.pos++
			continue
		case '#':
			end := strings.IndexByte(l.src[l.pos:], '\n')
			if end < 0 {
				l.pos = len(l.src)
			} else {
				l.pos += end
			}
			continue
		}
		break
	}
	if l.pos >= len(l.src) {
		return ctEOF, nil
	}
	c := l.src[l.pos]
	switch {
	case c == '<':
		return l.keysymLit()
	case c == ':':
		l.pos++
		return ctColon, nil
	case c == '!':
		l.pos++
		return ctBang, nil
	case c == '~':
		l.pos++
		return ctTilde, nil
	case c == '"':
		return l.stringLit()
	case isAlpha(c) || c == '_':
		start := l.pos
		for l.pos < len(l.src) && (isAlpha(l.src[l.pos]) || isDigit(l.src[l.pos]) || l.src[l.pos] == '_') {
			l.pos++
		}
		l.text = l.src[start:l.pos]
		if l.text == "include" {
			return ctInclude, nil
		}
		return ctIdent, nil
	}
	if end := strings.IndexByte(l.src[l.pos:], '\n'); end >= 0 {
		l.pos += end
	} else {
		l.pos = len(l.src)
	}
	return 0, fmt.Errorf("%s: unrecognized token %q", l.name, string(rune(c)))
}

func (l *composeLexer) keysymLit() (composeTok, error) {
	start := l.pos + 1
	end := start
	for end < len(l.src) && l.src[end] != '>' && l.src[end] != '\n' {
		end++
	}
	if end >= len(l.src) || l.src[end] != '>' {
		l.pos = end
		return 0, fmt.Errorf("%s: unterminated keysym literal", l.name)
	}
	l.text = l.src[start:end]
	l.pos = end + 1
	return ctKeysym, nil
}

func (l *composeLexer) stringLit() (composeTok, error) {
	l.pos++
	var b strings.Builder
	for l.pos < len(l.src) && l.src[l.pos] != '\n' && l.src[l.pos] != '"' {
		c := l.src[l.pos]
		l.pos++
		if c != '\\' {
			b.WriteByte(c)
			continue
		}
		l.composeEscape(&b)
	}
	if l.pos >= len(l.src) || l.src[l.pos] != '"' {
		return 0, fmt.Errorf("%s: unterminated string literal", l.name)
	}
	l.pos++
	l.text = b.String()
	if !utf8.ValidString(l.text) {
		return 0, fmt.Errorf("%s: a string literal is not valid UTF-8", l.name)
	}
	return ctString, nil
}

func (l *composeLexer) composeEscape(b *strings.Builder) {
	if l.pos >= len(l.src) {
		return
	}
	switch c := l.src[l.pos]; c {
	case '\\', '"':
		l.pos++
		b.WriteByte(c)
		return
	case 'x', 'X':
		l.pos++
		end := l.pos
		for end < len(l.src) && end < l.pos+2 && isHex(l.src[end]) {
			end++
		}
		if end > l.pos {
			v, err := strconv.ParseUint(l.src[l.pos:end], 16, 8)
			if err == nil && v != 0 {
				b.WriteByte(byte(v))
			}
		}
		l.pos = end
		return
	}
	if v, n := octal(l.src[l.pos:]); n > 0 {
		l.pos += n
		if v > 0 {
			b.WriteByte(v)
		}
	}
}

func (l *composeLexer) includePath(p *composeParser) (composeSource, error) {
	for l.pos < len(l.src) && (l.src[l.pos] == ' ' || l.src[l.pos] == '\t' || l.src[l.pos] == '\r') {
		l.pos++
	}
	if l.pos >= len(l.src) || l.src[l.pos] != '"' {
		return composeSource{}, fmt.Errorf("%s: include must be followed by a path", l.name)
	}
	l.pos++
	var b strings.Builder
	builtin := false
	for l.pos < len(l.src) && l.src[l.pos] != '\n' && l.src[l.pos] != '"' {
		c := l.src[l.pos]
		l.pos++
		if c != '%' {
			b.WriteByte(c)
			continue
		}
		if l.pos >= len(l.src) {
			break
		}
		f := l.src[l.pos]
		l.pos++
		switch f {
		case '%':
			b.WriteByte('%')
		case 'H':
			home, ok := xdg.Env(p.ctx.getenv).Home()
			if !ok {
				return composeSource{}, fmt.Errorf("%s: %%H in an include, but HOME is not an absolute path", l.name)
			}
			b.WriteString(home)
		case 'L':
			src, ok := p.ctx.localeCompose(p.ctx.xlocaleDir(), p.locale)
			if !ok {
				return composeSource{}, fmt.Errorf("%s: cannot expand %%L for locale %q", l.name, p.locale)
			}
			builtin = builtin || src.builtin
			b.WriteString(src.path)
		case 'S':
			b.WriteString(p.ctx.xlocaleDir())
		default:
			return composeSource{}, fmt.Errorf("%s: unknown %%%c in an include", l.name, f)
		}
	}
	if l.pos >= len(l.src) || l.src[l.pos] != '"' {
		return composeSource{}, fmt.Errorf("%s: unterminated include statement", l.name)
	}
	l.pos++
	if !builtin {
		return composeFile(b.String()), nil
	}
	if b.String() != builtinComposeSource.path {
		return composeSource{}, fmt.Errorf("%s: %%L is the built-in Compose table, which an include can only name alone", l.name)
	}
	return builtinComposeSource, nil
}

type composeParser struct {
	ctx    *Context
	root   *composeTrie
	locale string
}

type production struct {
	lhs       []Keysym
	sym       Keysym
	text      string
	hasSym    bool
	hasString bool
}

func (t *composeTrie) add(prod *production) {
	node := t
	for i, sym := range prod.lhs {
		last := i == len(prod.lhs)-1
		if node.children == nil {
			node.children = map[Keysym]*composeTrie{}
		}
		child := node.children[sym]
		if child == nil {
			child = &composeTrie{}
			node.children[sym] = child
		}
		if !last {
			if child.leaf {
				child.leaf, child.sym, child.text = false, KeyNoSymbol, ""
			}
			node = child
			continue
		}
		child.children = nil
		child.leaf = true
		child.sym, child.text = KeyNoSymbol, ""
		if prod.hasSym {
			child.sym = prod.sym
		}
		if prod.hasString {
			child.text = prod.text
		}
	}
}

func (p *composeParser) parse(name string, src []byte, depth int) error {
	if len(src) > 0 && src[0] >= 0x80 && !strings.HasPrefix(string(src), "\xef\xbb\xbf") {
		return fmt.Errorf("%s: the file encoding is not backward compatible with ASCII", name)
	}
	l := &composeLexer{name: name, src: strings.TrimPrefix(string(src), "\xef\xbb\xbf")}
	numErrors := 0
	for {
		eof, err := p.parseLine(l, depth)
		if err != nil {
			if fatal, ok := errors.AsType[*composeFatal](err); ok {
				return fatal.err
			}
			numErrors++
			if numErrors > composeMaxErrors {
				return fmt.Errorf("too many errors, the last: %w", err)
			}
			skipLine(l)
			continue
		}
		if eof {
			return nil
		}
	}
}

type composeFatal struct{ err error }

func (e *composeFatal) Error() string { return e.err.Error() }

func skipLine(l *composeLexer) {
	for {
		tok, err := l.next()
		if err == nil && (tok == ctEOL || tok == ctEOF) {
			return
		}
	}
}

func (p *composeParser) parseLine(l *composeLexer, depth int) (bool, error) {
	var tok composeTok
	var err error
	for {
		if tok, err = l.next(); err != nil {
			return false, err
		}
		if tok != ctEOL {
			break
		}
	}
	switch tok {
	case ctEOF:
		return true, nil
	case ctInclude:
		return false, p.parseIncludeLine(l, depth)
	}
	prod := production{}
	tok, skip, err := parseLHS(l, tok, &prod)
	if err != nil {
		return false, err
	}
	if skip {
		if tok != ctEOL && tok != ctEOF {
			skipLine(l)
		}
		return false, nil
	}
	return false, p.parseRHS(l, &prod)
}

func (p *composeParser) parseIncludeLine(l *composeLexer, depth int) error {
	src, err := l.includePath(p)
	if err != nil {
		return err
	}
	tok, err := l.next()
	if err != nil {
		return err
	}
	if tok != ctEOL {
		return fmt.Errorf("%s: an unexpected token after include", l.name)
	}
	if depth >= composeMaxInclude {
		return &composeFatal{fmt.Errorf("%s: exceeded the include depth of %d", l.name, composeMaxInclude)}
	}
	text, err := src.read(p.ctx.files)
	if err != nil {
		return &composeFatal{fmt.Errorf("%s: open included file: %w", l.name, err)}
	}
	if err := p.parse(src.path, text, depth+1); err != nil {
		return &composeFatal{err}
	}
	return nil
}

func resolveComposeModifier(name string) bool {
	switch name {
	case "Shift", "Ctrl", "Alt", "Meta", "Lock", "Caps":
		return true
	}
	return false
}

func parseLHS(l *composeLexer, tok composeTok, prod *production) (composeTok, bool, error) {
	for {
		switch tok {
		case ctColon:
			if len(prod.lhs) == 0 {
				return tok, true, nil
			}
			return tok, false, nil
		case ctKeysym:
			sym := KeysymFromName(l.text, KeysymNoFlags)
			if sym == KeyNoSymbol {
				return tok, false, fmt.Errorf("%s: unrecognized keysym %q on the left-hand side", l.name, l.text)
			}
			if len(prod.lhs)+1 > composeMaxLHS {
				return tok, true, nil
			}
			prod.lhs = append(prod.lhs, sym)
		case ctIdent:
			if l.text != "None" && !resolveComposeModifier(l.text) {
				return tok, false, fmt.Errorf("%s: unrecognized modifier %q", l.name, l.text)
			}
		case ctTilde:
			next, err := l.next()
			if err != nil {
				return tok, false, err
			}
			if next != ctIdent {
				return next, false, fmt.Errorf("%s: an unexpected token after '~'", l.name)
			}
			if !resolveComposeModifier(l.text) {
				return next, false, fmt.Errorf("%s: unrecognized modifier %q", l.name, l.text)
			}
		case ctBang:
		default:
			return tok, false, fmt.Errorf("%s: an unexpected token on the left-hand side", l.name)
		}
		var err error
		if tok, err = l.next(); err != nil {
			return tok, false, err
		}
	}
}

func (p *composeParser) parseRHS(l *composeLexer, prod *production) error {
	for {
		tok, err := l.next()
		if err != nil {
			return err
		}
		switch tok {
		case ctString:
			if prod.hasString || l.text == "" || len(l.text) >= composeMaxString {
				skipLine(l)
				return nil
			}
			prod.text, prod.hasString = l.text, true
		case ctIdent:
			sym := KeysymFromName(l.text, KeysymNoFlags)
			if sym == KeyNoSymbol {
				return fmt.Errorf("%s: unrecognized keysym %q on the right-hand side", l.name, l.text)
			}
			if prod.hasSym {
				skipLine(l)
				return nil
			}
			prod.sym, prod.hasSym = sym, true
			p.root.add(prod)
			return nil
		case ctEOL:
			if !prod.hasString && !prod.hasSym {
				return nil
			}
			p.root.add(prod)
			return nil
		default:
			return fmt.Errorf("%s: an unexpected token on the right-hand side", l.name)
		}
	}
}

// ComposeFeedResult says whether Feed looked at a keysym.
type ComposeFeedResult uint8

const (
	// ComposeFeedIgnored means the keysym is a modifier, which takes no
	// part in composing and changes nothing.
	ComposeFeedIgnored ComposeFeedResult = iota
	// ComposeFeedAccepted means the keysym advanced the state.
	ComposeFeedAccepted
)

// ComposeStatus is where a ComposeState stands.
type ComposeStatus uint8

const (
	// ComposeNothing means no sequence is in flight.
	ComposeNothing ComposeStatus = iota
	// ComposeComposing means a sequence is waiting for more keysyms.
	ComposeComposing
	// ComposeComposed means a sequence just finished.
	ComposeComposed
	// ComposeCancelled means the last keysym ended a sequence unfinished.
	ComposeCancelled
)

// ComposeState is one input context's progress through a ComposeTable.
// Not safe for concurrent use.
type ComposeState struct {
	table      *ComposeTable
	prev, node uint32
}

// NewState opens a state with no sequence in flight.
func (t *ComposeTable) NewState() *ComposeState {
	return &ComposeState{table: t, prev: composeRoot, node: composeRoot}
}

// Feed advances the state by one keysym.
func (s *ComposeState) Feed(sym Keysym) ComposeFeedResult {
	if KeysymIsModifier(sym) {
		return ComposeFeedIgnored
	}
	from := s.node
	if s.table.nodes[from].leaf {
		from = composeRoot
	}
	next, ok := s.table.child(from, sym)
	if !ok {
		next = composeRoot
	}
	s.prev, s.node = s.node, next
	return ComposeFeedAccepted
}

// Reset drops any sequence in flight.
func (s *ComposeState) Reset() { s.prev, s.node = composeRoot, composeRoot }

// at is the node the state stands at.
func (s *ComposeState) at() composeNode { return s.table.nodes[s.node] }

// Status is where the state stands.
func (s *ComposeState) Status() ComposeStatus {
	switch {
	case s.node == composeRoot && s.prev != composeRoot && !s.table.nodes[s.prev].leaf:
		return ComposeCancelled
	case s.node == composeRoot:
		return ComposeNothing
	case !s.at().leaf:
		return ComposeComposing
	}
	return ComposeComposed
}

// UTF8 is the text the finished sequence commits, "" otherwise.
func (s *ComposeState) UTF8() string {
	at := s.at()
	if !at.leaf {
		return ""
	}
	if text := s.table.textOf(at); text != "" || at.sym == KeyNoSymbol {
		return text
	}
	return KeysymToUTF8(at.sym)
}

// OneSym is the keysym the finished sequence commits, KeyNoSymbol
// otherwise.
func (s *ComposeState) OneSym() Keysym {
	return s.at().sym
}
