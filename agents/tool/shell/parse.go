package shell

import (
	"errors"
	"strings"
)

// errUnclear is a command whose effect is not told from its text: what it
// runs, or on which files, is only known to the shell.
var errUnclear = errors.New("not told from the text of the command")

// word is an argument as the shell passes it on.
type word struct {
	text string
	// glob is where in text its first unquoted wildcard is, -1 for none.
	glob int
}

// simple is one program with its arguments and where its output goes.
type simple struct {
	words  []word
	reads  []word
	writes []word
	// after is the operator before it, "" for the first.
	after string
}

// parser reads the part of the shell's language whose effect is plain: simple
// commands with quoted and unquoted words, joined by operators, with
// redirections to named files. It gives up on all else.
type parser struct {
	in   string
	at   int
	done []simple
	now  simple
}

// parse splits a command into the programs it runs.
func parse(command string) ([]simple, error) {
	p := parser{in: command}
	for {
		p.blanks()
		if p.at == len(p.in) {
			return p.end()
		}
		if operator := p.operator(); operator != "" {
			if err := p.next(operator); err != nil {
				return nil, err
			}
			continue
		}
		if p.in[p.at] == '#' {
			for p.at < len(p.in) && p.in[p.at] != '\n' {
				p.at++
			}
			continue
		}
		redirected, err := p.redirection()
		if err != nil {
			return nil, err
		}
		if redirected {
			continue
		}
		w, err := p.word()
		if err != nil {
			return nil, err
		}
		p.now.words = append(p.now.words, w)
	}
}

func (p *parser) blanks() {
	for p.at < len(p.in) {
		switch {
		case p.in[p.at] == ' ' || p.in[p.at] == '\t':
			p.at++
		case strings.HasPrefix(p.in[p.at:], "\\\n"):
			p.at += 2
		default:
			return
		}
	}
}

const (
	andThen   = "&&"
	orElse    = "||"
	pipe      = "|"
	alongside = "&"
	then      = ";"
)

func (p *parser) operator() string {
	rest := p.in[p.at:]
	if strings.HasPrefix(rest, "&>") {
		return ""
	}
	if rest[0] == '\n' {
		p.at++
		return then
	}
	for _, o := range []string{andThen, orElse, pipe, alongside, then} {
		if strings.HasPrefix(rest, o) {
			p.at += len(o)
			return o
		}
	}
	return ""
}

func (p *parser) empty() bool { return len(p.now.words)+len(p.now.reads)+len(p.now.writes) == 0 }

// next begins the program after operator.
func (p *parser) next(operator string) error {
	if p.empty() {
		if operator == then && (p.now.after == "" || p.now.after == then || p.now.after == alongside) {
			return nil
		}
		return errUnclear
	}
	p.done = append(p.done, p.now)
	p.now = simple{after: operator}
	return nil
}

func (p *parser) end() ([]simple, error) {
	switch p.now.after {
	case andThen, orElse, pipe:
		if p.empty() {
			return nil, errUnclear
		}
	}
	if !p.empty() {
		p.done = append(p.done, p.now)
	}
	return p.done, nil
}

// redirection reads one like >file, 2>>file, <file or 2>&1.
func (p *parser) redirection() (bool, error) {
	at := p.at
	for at < len(p.in) && p.in[at] >= '0' && p.in[at] <= '9' {
		at++
	}
	rest := p.in[at:]
	var operator string
	for _, o := range []string{"&>>", "&>", ">>", ">|", ">&", ">", "<"} {
		if strings.HasPrefix(rest, o) {
			operator = o
			break
		}
	}
	if operator == "" {
		return false, nil
	}
	p.at = at + len(operator)
	if operator == "<" && p.at < len(p.in) && strings.IndexByte("<>&(", p.in[p.at]) >= 0 {
		return false, errUnclear
	}
	p.blanks()
	target, err := p.word()
	switch {
	case err != nil:
		return false, err
	case target.glob >= 0 || target.text == "":
		return false, errUnclear
	case operator == ">&":
		if strings.Trim(target.text, "0123456789") != "" && target.text != "-" {
			return false, errUnclear
		}
	case operator == "<":
		p.now.reads = append(p.now.reads, target)
	default:
		p.now.writes = append(p.now.writes, target)
	}
	return true, nil
}

// word reads one word. An expansion makes it unclear.
func (p *parser) word() (word, error) {
	var out strings.Builder
	w := word{glob: -1}
	begin := p.at
	for p.at < len(p.in) {
		switch c := p.in[p.at]; c {
		case ' ', '\t', '\n', ';', '&', '|', '<', '>':
			w.text = out.String()
			if p.at == begin {
				return w, errUnclear
			}
			return w, nil
		case '$', '`', '(', ')', '{', '}', '!', 0:
			return w, errUnclear
		case '~':
			if p.at == begin {
				return w, errUnclear
			}
			out.WriteByte(c)
		case '*', '?', '[':
			if w.glob < 0 {
				w.glob = out.Len()
			}
			out.WriteByte(c)
		case '\'':
			end := strings.IndexByte(p.in[p.at+1:], '\'')
			if end < 0 {
				return w, errUnclear
			}
			out.WriteString(p.in[p.at+1 : p.at+1+end])
			p.at += end + 1
		case '"':
			if err := p.double(&out); err != nil {
				return w, err
			}
		case '\\':
			if p.at++; p.at == len(p.in) {
				return w, errUnclear
			}
			if p.in[p.at] != '\n' {
				out.WriteByte(p.in[p.at])
			}
		default:
			out.WriteByte(c)
		}
		p.at++
	}
	w.text = out.String()
	if p.at == begin {
		return w, errUnclear
	}
	return w, nil
}

// double reads to the quote that closes the one at p.at.
func (p *parser) double(out *strings.Builder) error {
	for p.at++; p.at < len(p.in); p.at++ {
		switch c := p.in[p.at]; c {
		case '"':
			return nil
		case '$', '`', 0:
			return errUnclear
		case '\\':
			p.at++
			if p.at == len(p.in) {
				return errUnclear
			}
			switch escaped := p.in[p.at]; escaped {
			case '"', '\\', '$', '`':
				out.WriteByte(escaped)
			case '\n':
			default:
				out.WriteByte('\\')
				out.WriteByte(escaped)
			}
		default:
			out.WriteByte(c)
		}
	}
	return errUnclear
}
