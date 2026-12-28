package vt

import "unicode/utf8"

// parserState is where in an escape sequence the stream stands.
type parserState uint8

const (
	ground parserState = iota
	escape
	control
	// skipped is a control sequence that is not one: read to its end.
	skipped
	command
	// device is a device control string, and ignored the strings no
	// terminal acts on (SOS, PM and APC).
	device
	ignored
)

const (
	mostParams        = 32
	mostParam         = 1<<16 - 1
	mostIntermediates = 2
	// mostString bounds the text of an operating system command, which
	// holds a clipboard's worth; a longer one is dropped whole.
	mostString = 1 << 20
)

const (
	bel     = 0x07
	can     = 0x18
	sub     = 0x1a
	esc     = 0x1b
	del     = 0x7f
	special = 0x20
)

// param is one number of a control sequence; sub marks one that a colon
// joined to the number before it, and unset one left out.
type param struct {
	value int
	sub   bool
	unset bool
}

// sequence is an escape or control sequence as read: the private marker
// (one of <=>?) and the intermediates before its final byte.
type sequence struct {
	marker byte
	inter  [mostIntermediates]byte
	inters int
	params []param
}

func (s *sequence) reset() { *s = sequence{params: s.params[:0]} }

// kind is the sequence's marker and intermediates and the final byte,
// as text: what tells one sequence from another.
func (s *sequence) kind(final byte) string {
	var b [mostIntermediates + 2]byte
	out := b[:0]
	if s.marker != 0 {
		out = append(out, s.marker)
	}
	return string(append(append(out, s.inter[:s.inters]...), final))
}

// arg is parameter i, or otherwise where it was left out or zero: how
// the sequences counting something read it.
func (s *sequence) arg(i, otherwise int) int {
	if i >= len(s.params) || s.params[i].value == 0 {
		return otherwise
	}
	return s.params[i].value
}

// digit adds a digit to the parameter being read.
func (s *sequence) digit(d byte) {
	if len(s.params) == 0 {
		s.params = append(s.params, param{})
	}
	p := &s.params[len(s.params)-1]
	p.unset = false
	p.value = min(p.value*10+int(d-'0'), mostParam)
}

// separate ends the parameter being read, reporting false for one too
// many.
func (s *sequence) separate(colon bool) bool {
	if len(s.params) == 0 {
		s.params = append(s.params, param{unset: true})
	}
	if len(s.params) == mostParams {
		return false
	}
	s.params = append(s.params, param{sub: colon, unset: true})
	return true
}

// parser cuts a stream of bytes into text, controls and sequences and
// hands them to the terminal.
type parser struct {
	state parserState
	seq   sequence
	// text is the operating system or device command being read, over
	// one dropped for its length.
	text []byte
	over bool
	// partial is a rune the stream was cut in.
	partial  [utf8.UTFMax]byte
	partials int
}

// Write has the terminal act on p, which may end anywhere, within a
// sequence or a rune. It never fails.
func (t *Terminal) Write(p []byte) (int, error) {
	n := len(p)
	for len(p) > 0 {
		if t.state == ground {
			p = t.readText(p)
			continue
		}
		t.step(p[0])
		p = p[1:]
	}
	return n, nil
}

// readText reads from p up to the next escape and returns the rest.
func (t *Terminal) readText(p []byte) []byte {
	if t.partials > 0 {
		return t.finishRune(p)
	}
	for i := 0; i < len(p); {
		c := p[i]
		switch {
		case c == esc:
			t.enter(escape)
			return p[i+1:]
		case c < special:
			t.execute(c)
			i++
		case c < utf8.RuneSelf:
			if c != del {
				t.put(rune(c))
			}
			i++
		default:
			if !utf8.FullRune(p[i:]) {
				t.partials = copy(t.partial[:], p[i:])
				return nil
			}
			size := runeLen(p[i:])
			r, _ := utf8.DecodeRune(p[i : i+size])
			t.put(r)
			i += size
		}
	}
	return nil
}

// finishRune adds the bytes of p to the rune the stream was cut in.
func (t *Terminal) finishRune(p []byte) []byte {
	for t.partials < utf8.UTFMax && len(p) > 0 && !utf8.FullRune(t.partial[:t.partials]) {
		if utf8.RuneStart(p[0]) {
			t.partials = 0
			t.put(utf8.RuneError)
			return p
		}
		t.partial[t.partials] = p[0]
		t.partials++
		p = p[1:]
	}
	if !utf8.FullRune(t.partial[:t.partials]) {
		return p
	}
	r, _ := utf8.DecodeRune(t.partial[:t.partials])
	t.partials = 0
	t.put(r)
	return p
}

// runeLen is how many bytes of p its first rune takes, or the start of
// one that never ends, which shows as one bad rune.
func runeLen(p []byte) int {
	n := 1
	for n < len(p) && !utf8.FullRune(p[:n]) && !utf8.RuneStart(p[n]) {
		n++
	}
	return n
}

func (t *Terminal) enter(s parserState) {
	t.state = s
	switch s {
	case escape:
		t.seq.reset()
	case command, device:
		t.text, t.over = t.text[:0], false
	case ground, control, skipped, ignored:
	}
}

// step reads one byte of a sequence.
func (t *Terminal) step(c byte) {
	switch c {
	case can, sub:
		t.enter(ground)
		return
	case esc:
		t.finishString()
		t.enter(escape)
		return
	}
	switch t.state {
	case escape:
		t.stepEscape(c)
	case control, skipped:
		t.stepControl(c)
	case command, device:
		if c == bel && t.state == command {
			t.finishString()
			t.enter(ground)
			return
		}
		if len(t.text) == mostString {
			t.over = true
			return
		}
		t.text = append(t.text, c)
	case ground, ignored:
	}
}

func (t *Terminal) stepEscape(c byte) {
	switch {
	case c < special:
		t.execute(c)
	case c < '0':
		if t.seq.inters < mostIntermediates {
			t.seq.inter[t.seq.inters] = c
			t.seq.inters++
		}
	case t.seq.inters > 0:
		t.enter(ground)
		t.escaped(t.seq.kind(c))
	case c == '[':
		t.enter(control)
	case c == ']':
		t.enter(command)
	case c == 'P':
		t.enter(device)
	case c == 'X' || c == '^' || c == '_':
		t.enter(ignored)
	default:
		t.enter(ground)
		t.escaped(t.seq.kind(c))
	}
}

func (t *Terminal) stepControl(c byte) {
	switch {
	case c < special:
		t.execute(c)
	case c >= '@' && c < del:
		skip := t.state == skipped
		t.enter(ground)
		if !skip {
			t.controlled(c)
		}
	case t.state == skipped || c >= del:
	case c < '0':
		if t.seq.inters == mostIntermediates {
			t.state = skipped
			return
		}
		t.seq.inter[t.seq.inters] = c
		t.seq.inters++
	case t.seq.inters > 0:
		t.state = skipped
	case c <= '9':
		t.seq.digit(c)
	case c == ':' || c == ';':
		if !t.seq.separate(c == ':') {
			t.state = skipped
		}
	case t.seq.marker == 0 && len(t.seq.params) == 0:
		t.seq.marker = c
	default:
		t.state = skipped
	}
}

// finishString acts on the string the stream just ended, if it was in
// one.
func (t *Terminal) finishString() {
	if t.over {
		return
	}
	switch t.state {
	case command:
		t.commanded(string(t.text))
	case device:
		t.requested(string(t.text))
	case ground, escape, control, skipped, ignored:
	}
}
