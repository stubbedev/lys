package richtext

import (
	"net/mail"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/urischeme"
)

// markdownTags are the HTML elements the reader takes for a mark, the one
// the writer writes first for each. Strong, emphasis, strikethrough and
// inline code have delimiters of their own; the elements write what those
// cannot, as bold that starts inside a word.
var markdownTags = [...]struct {
	mark Marks
	tags []string
}{
	{Bold, []string{"b", "strong"}},
	{Italic, []string{"i", "em"}},
	{Underline, []string{"u", "ins"}},
	{Strike, []string{"s", "del"}},
	{Monospace, []string{"code"}},
}

// lineBreakTag breaks a line where a newline would end the block.
const lineBreakTag = "<br>"

func tagMark(name string) Marks {
	for _, t := range markdownTags {
		if slices.Contains(t.tags, name) {
			return t.mark
		}
	}
	return 0
}

// piece is a part of inline Markdown read: text in a style, or a run of
// delimiters or an opening element still to be matched, which is text
// where nothing matches it.
type piece struct {
	text  string
	style Style
	// end is where text ends in what is read, 0 for one that is not as it
	// stands there.
	end int
	// delim is the delimiter a run of n is of, whole of them as written.
	delim            byte
	n, whole         int
	opens, closes    bool
	tag              string
	bracket, picture bool
	dead             bool
}

// inlineReader reads the text of one block.
type inlineReader struct {
	src    string
	at     int
	pieces []piece
	// open are the places of the unmatched brackets among the pieces.
	open []int
	// noFence are the lengths of the backtick runs nothing closes.
	noFence map[int]bool
	// openTags are how many opening elements of each name wait for their
	// end.
	openTags map[string]int
}

// readInline is Markdown text as runs. Newlines in it are spaces, or line
// breaks where two spaces or a backslash come before.
func readInline(src string) []Span {
	var room [inlineRoom]piece
	r := inlineReader{src: src, pieces: room[:0]}
	for r.at < len(src) {
		r.step()
	}
	r.emphasis(0)
	n := 0
	for _, p := range r.pieces {
		if p.delim != 0 {
			p.text, p.end = src[p.end-p.whole:p.end-p.whole+p.n], p.end-p.whole+p.n
		}
		switch {
		case p.text == "":
		case n > 0 && r.pieces[n-1].style == p.style:
			last := &r.pieces[n-1]
			last.text, last.end = r.joined(*last, p)
		default:
			r.pieces[n] = p
			n++
		}
	}
	if n == 0 {
		return nil
	}
	out := make([]Span, n)
	for i, p := range r.pieces[:n] {
		out[i] = Span{Text: p.text, Style: p.style}
	}
	return out
}

// inlineRoom is how many pieces of a block are read before there has
// to be room made for more.
const inlineRoom = 16

func (r *inlineReader) text(s string) {
	if last := r.plain(); last != nil {
		last.text += s
		last.end = 0
		return
	}
	r.pieces = append(r.pieces, piece{text: s})
}

// verbatim reads the next n bytes as the text they are.
func (r *inlineReader) verbatim(n int) {
	from := r.at
	r.at += n
	read := piece{text: r.src[from:r.at], end: r.at}
	if last := r.plain(); last != nil {
		last.text, last.end = r.joined(*last, read)
		return
	}
	r.pieces = append(r.pieces, read)
}

// joined is the text of p with that of next after it, and where it ends in
// what is read: no copy where the two stand there as one.
func (r *inlineReader) joined(p, next piece) (string, int) {
	if start := next.end - len(next.text); next.end > 0 && p.end == start && start > 0 {
		return r.src[start-len(p.text) : next.end], next.end
	}
	return p.text + next.text, 0
}

// plain is the last piece where it is text without a style, nil for another.
func (r *inlineReader) plain() *piece {
	if n := len(r.pieces); n > 0 {
		if last := &r.pieces[n-1]; last.delim == 0 && last.tag == "" && !last.bracket && last.style == (Style{}) {
			return last
		}
	}
	return nil
}

// special are the bytes that may start something other than text.
const special = "\\`*_~<[]!\nh\r"

func (r *inlineReader) step() {
	rest := r.src[r.at:]
	c := rest[0]
	switch c {
	case '\\':
		if len(rest) > 1 && rest[1] == '\n' {
			r.lineEnd(2, true)
			return
		}
		if len(rest) > 1 && punctuation(rest[1]) {
			r.text(rest[1:2])
			r.at += 2
			return
		}
	case '\n':
		r.lineEnd(1, false)
		return
	case '\r':
		r.at++
		return
	case '`':
		r.codeSpan(rest)
		return
	case '*', '_', '~':
		r.delimiters(rest)
		return
	case '<':
		if r.angle(rest) {
			return
		}
	case '!':
		if strings.HasPrefix(rest, "![") {
			r.bracket("![", true)
			return
		}
	case '[':
		if r.note(rest) {
			return
		}
		r.bracket("[", false)
		return
	case ']':
		if r.closeBracket() {
			return
		}
	case 'h':
		if r.address(rest) {
			return
		}
	}
	n := 1 + strings.IndexAny(rest[1:], special)
	if n == 0 {
		n = len(rest)
	}
	r.verbatim(n)
}

func punctuation(c byte) bool {
	return c >= '!' && c <= '/' || c >= ':' && c <= '@' || c >= '[' && c <= '`' || c >= '{' && c <= '~'
}

// lineEnd reads the end of a line, n bytes long: a space, or a line break
// where it is hard.
func (r *inlineReader) lineEnd(n int, hard bool) {
	if k := len(r.pieces); k > 0 && r.pieces[k-1].style == (Style{}) {
		last := &r.pieces[k-1]
		trimmed := strings.TrimRight(last.text, " \t")
		hard = hard || strings.HasSuffix(last.text, "  ")
		last.text = trimmed
	}
	r.at += n
	r.at += len(r.src[r.at:]) - len(strings.TrimLeft(r.src[r.at:], " \t"))
	if hard {
		r.text(string(LineBreak))
		return
	}
	r.text(" ")
}

// run is how many bytes c rest starts with.
func run(rest string, c byte) int {
	n := 0
	for n < len(rest) && rest[n] == c {
		n++
	}
	return n
}

// unpaired reports that two runs of delimiters do not pair though they stand
// right: where either could both open and close, their lengths may not add up
// to a multiple of three unless each is one.
func unpaired(open, end piece) bool {
	return (open.closes || end.opens) && (open.whole+end.whole)%3 == 0 && (open.whole%3 != 0 || end.whole%3 != 0)
}

// codeSpan reads the code between two equal runs of backticks.
func (r *inlineReader) codeSpan(rest string) {
	n := run(rest, '`')
	if !r.noFence[n] {
		for at := n; at < len(rest); {
			i := strings.IndexByte(rest[at:], '`')
			if i < 0 {
				break
			}
			at += i
			m := run(rest[at:], '`')
			if m != n {
				at += m
				continue
			}
			code := strings.ReplaceAll(strings.ReplaceAll(rest[n:at], "\r", ""), "\n", " ")
			if len(code) > 2 && code[0] == ' ' && code[len(code)-1] == ' ' && strings.Trim(code, " ") != "" {
				code = code[1 : len(code)-1]
			}
			r.pieces = append(r.pieces, piece{text: code, style: Style{Marks: Monospace}})
			r.at += at + m
			return
		}
		if r.noFence == nil {
			r.noFence = map[int]bool{}
		}
		r.noFence[n] = true
	}
	r.verbatim(n)
}

// delimiters reads a run of the delimiters of emphasis or strikethrough,
// open, closing or both by what stands around it.
func (r *inlineReader) delimiters(rest string) {
	c := rest[0]
	n := run(rest, c)
	before, _ := utf8.DecodeLastRuneInString(r.src[:r.at])
	after, _ := utf8.DecodeRuneInString(rest[n:])
	space := func(x rune, edge bool) bool { return edge || unicode.IsSpace(x) || x == LineBreak }
	mark := func(x rune, edge bool) bool { return !edge && (unicode.IsPunct(x) || unicode.IsSymbol(x)) }
	start, end := r.at == 0, len(rest) == n
	left := !space(after, end) && (!mark(after, end) || space(before, start) || mark(before, start))
	right := !space(before, start) && (!mark(before, start) || space(after, end) || mark(after, end))
	p := piece{delim: c, end: r.at + n, n: n, whole: n, opens: left, closes: right}
	switch c {
	case '_':
		p.opens = left && (!right || mark(before, start))
		p.closes = right && (!left || mark(after, end))
	case '~':
		if n != 2 {
			p.opens, p.closes = false, false
		}
	}
	r.pieces = append(r.pieces, p)
	r.at += n
}

// markOf is the mark n delimiters c set.
func markOf(c byte, n int) Marks {
	switch {
	case c == '~':
		return Strike
	case n == 2:
		return Bold
	}
	return Italic
}

// emphasis matches the delimiters among the pieces from from on, as
// CommonMark does.
func (r *inlineReader) emphasis(from int) {
	type key struct {
		delim byte
		opens bool
		third int
	}
	floor := map[key]int{}
	ps := r.pieces
	for j := from; j < len(ps); j++ {
		c := &ps[j]
		for c.delim != 0 && c.closes && c.n > 0 {
			k := key{c.delim, c.opens, c.whole % 3}
			bottom := max(floor[k], from)
			i := j - 1
			for ; i >= bottom; i-- {
				o := &ps[i]
				if o.delim == c.delim && o.opens && o.n > 0 && !unpaired(*o, *c) {
					break
				}
			}
			if i < bottom {
				floor[k] = j
				break
			}
			n := 1
			if ps[i].n >= 2 && c.n >= 2 {
				n = 2
			}
			for m := i + 1; m < j; m++ {
				ps[m].style.Marks |= markOf(c.delim, n)
				if ps[m].delim != 0 {
					ps[m].opens, ps[m].closes = false, false
				}
			}
			ps[i].n -= n
			c.n -= n
		}
	}
	for i := from; i < len(ps); i++ {
		if ps[i].delim != 0 {
			ps[i].opens, ps[i].closes = false, false
		}
	}
}

// angle reads an address in angle brackets, or an element that sets a mark
// or breaks the line; any other is text.
func (r *inlineReader) angle(rest string) bool {
	end := strings.IndexByte(rest, '>')
	if end < 0 {
		return false
	}
	in := rest[1:end]
	name := strings.ToLower(in)
	switch {
	case strings.TrimSpace(strings.TrimSuffix(name, "/")) == "br":
		r.text(string(LineBreak))
	case strings.HasPrefix(name, "/") && tagMark(name[1:]) != 0:
		return r.closeTag(name[1:], end+1)
	case tagMark(name) != 0:
		if r.openTags == nil {
			r.openTags = map[string]int{}
		}
		r.openTags[name]++
		r.pieces = append(r.pieces, piece{text: rest[:end+1], tag: name})
	default:
		l, ok := autolink(in)
		if !ok {
			return false
		}
		r.pieces = append(r.pieces, piece{text: in, style: Style{Link: l}})
	}
	r.at += end + 1
	return true
}

// autolink is the link an address alone makes.
func autolink(s string) (Link, bool) {
	if strings.ContainsFunc(s, func(x rune) bool { return unicode.IsSpace(x) || unwritable(x) || x == '<' }) {
		return Link{}, false
	}
	if strings.HasPrefix(s, urischeme.HTTP) || strings.HasPrefix(s, urischeme.HTTPS) {
		return Link{target: s}, len(s) > len(urischeme.HTTPS)
	}
	if a, err := mail.ParseAddress(s); err == nil && a.Address == s {
		return Link{target: urischeme.Mailto + s}, true
	}
	return Link{}, false
}

// closeTag matches the closing tag name, n bytes long, with the last open
// one.
func (r *inlineReader) closeTag(name string, n int) bool {
	if r.openTags[name] == 0 {
		return false
	}
	for i, p := range slices.Backward(r.pieces) {
		if p.tag != name {
			continue
		}
		for j := i + 1; j < len(r.pieces); j++ {
			r.pieces[j].style.Marks |= tagMark(name)
		}
		r.openTags[name]--
		r.pieces[i] = piece{}
		r.pieces = append(r.pieces, piece{style: Style{Marks: allMarks}})
		r.at += n
		return true
	}
	return false
}

// trailing is the punctuation an address in running text does not end
// with.
const trailing = "?!.,:;*_~'\""

// address reads a web address written out in the text.
func (r *inlineReader) address(rest string) bool {
	if !strings.HasPrefix(rest, urischeme.HTTP) && !strings.HasPrefix(rest, urischeme.HTTPS) {
		return false
	}
	if before, _ := utf8.DecodeLastRuneInString(r.src[:r.at]); r.at > 0 && (unicode.IsLetter(before) || unicode.IsDigit(before)) {
		return false
	}
	end := strings.IndexFunc(rest, func(x rune) bool {
		return unicode.IsSpace(x) || unwritable(x) || strings.ContainsRune("<>[]`|\\", x)
	})
	if end < 0 {
		end = len(rest)
	}
	s := rest[:end]
	for {
		cut := strings.TrimRight(s, trailing)
		if strings.HasSuffix(cut, ")") && strings.Count(cut, ")") > strings.Count(cut, "(") {
			cut = cut[:len(cut)-1]
		}
		if cut == s {
			break
		}
		s = cut
	}
	l, ok := autolink(s)
	if !ok {
		return false
	}
	r.pieces = append(r.pieces, piece{text: s, style: Style{Link: l}})
	r.at += len(s)
	return true
}

// The marks around a link to a note, and between its name and its text.
const (
	noteOpen  = "[["
	noteClose = "]]"
	noteText  = "|"
	// noteEnds are the bytes its text holds only behind a backslash.
	noteEnds = "[]"
)

// note reads a link to a note: its name, and after a bar its text.
func (r *inlineReader) note(rest string) bool {
	if !strings.HasPrefix(rest, noteOpen) {
		return false
	}
	at := len(noteOpen)
	n := strings.IndexAny(rest[at:], noteBanned+"\n")
	if n < 0 {
		return false
	}
	name := rest[at : at+n]
	at += n
	shown := name
	if strings.HasPrefix(rest[at:], noteText) {
		at += len(noteText)
		from := at
		for at < len(rest) && strings.IndexByte(noteEnds+"\n", rest[at]) < 0 {
			if rest[at] == '\\' && at+1 < len(rest) && punctuation(rest[at+1]) {
				at++
			}
			at++
		}
		shown = unescaped(rest[from:min(at, len(rest))])
	}
	l, err := NoteLink(name)
	if err != nil || shown == "" || at > len(rest) || !strings.HasPrefix(rest[at:], noteClose) {
		return false
	}
	r.pieces = append(r.pieces, piece{text: shown, style: Style{Link: l}})
	r.at += at + len(noteClose)
	return true
}

func (r *inlineReader) bracket(s string, picture bool) {
	r.open = append(r.open, len(r.pieces))
	r.pieces = append(r.pieces, piece{text: s, bracket: true, picture: picture})
	r.at += len(s)
}

// closeBracket ends the text of a link or a picture where its address
// follows.
func (r *inlineReader) closeBracket() bool {
	if len(r.open) == 0 {
		return false
	}
	i := r.open[len(r.open)-1]
	r.open = r.open[:len(r.open)-1]
	if r.pieces[i].dead {
		return false
	}
	target, title, n, ok := destination(r.src[r.at+1:])
	if !ok {
		return false
	}
	l, err := LinkTo(target)
	if err != nil {
		return false
	}
	l.title = title
	picture := r.pieces[i].picture
	if picture {
		l.kind = pictureLink
	}
	r.emphasis(i + 1)
	linked := false
	for j := i + 1; j < len(r.pieces); j++ {
		p := &r.pieces[j]
		p.style.Link = l
		p.tag, p.bracket = "", false
		linked = linked || p.text != "" || p.n > 0
	}
	if !linked {
		if !picture {
			return false
		}
		r.pieces = append(r.pieces, piece{text: l.Shown(), style: Style{Link: l}})
	}
	r.pieces[i] = piece{}
	if !picture {
		for _, o := range r.open {
			r.pieces[o].dead = r.pieces[o].dead || !r.pieces[o].picture
		}
	}
	r.at += 1 + n
	return true
}

// destination reads what follows a link's text: its address and its title
// in parentheses, n bytes long.
func destination(s string) (target, title string, n int, ok bool) {
	if !strings.HasPrefix(s, "(") {
		return "", "", 0, false
	}
	at := 1
	skip := func() {
		at += len(s[at:]) - len(strings.TrimLeft(s[at:], " \t\r\n"))
	}
	skip()
	from := at
	if at < len(s) && s[at] == '<' {
		at++
		for ; at < len(s) && s[at] != '>'; at++ {
			switch {
			case s[at] == '\n' || s[at] == '<':
				return "", "", 0, false
			case s[at] == '\\' && at+1 < len(s) && punctuation(s[at+1]):
				at++
			}
		}
		if at >= len(s) {
			return "", "", 0, false
		}
		target = unescaped(s[from+1 : at])
		at++
	} else {
		deep := 0
		for ; at < len(s) && s[at] > ' '; at++ {
			switch c := s[at]; {
			case c == '\\' && at+1 < len(s) && punctuation(s[at+1]):
				at++
			case c == '(':
				deep++
			case c == ')':
				deep--
			}
			if deep < 0 {
				break
			}
		}
		target = unescaped(s[from:min(at, len(s))])
	}
	spaced := at
	skip()
	if at < len(s) && at > spaced && strings.IndexByte("\"'(", s[at]) >= 0 {
		end := s[at]
		if end == '(' {
			end = ')'
		}
		from := at + 1
		for at++; at < len(s) && s[at] != end; at++ {
			if s[at] == '\\' && at+1 < len(s) && punctuation(s[at+1]) {
				at++
			}
		}
		if at >= len(s) {
			return "", "", 0, false
		}
		title = onOneLine(unescaped(s[from:at]))
		at++
		skip()
	}
	if at >= len(s) || s[at] != ')' {
		return "", "", 0, false
	}
	return target, title, at + 1, true
}

// unescaped is s without the backslashes before its punctuation.
func unescaped(s string) string {
	if !strings.Contains(s, "\\") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) && punctuation(s[i+1]) {
			i++
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// escaped is s with a backslash before each byte of set.
func escaped(s, set string) string {
	if !strings.ContainsAny(s, set) {
		return s
	}
	var b strings.Builder
	for i := range len(s) {
		if strings.IndexByte(set, s[i]) >= 0 {
			b.WriteByte('\\')
		}
		b.WriteByte(s[i])
	}
	return b.String()
}
