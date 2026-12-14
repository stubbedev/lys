package header

import (
	"bytes"
	"strings"
	"unicode/utf8"
)

const (
	MaxHeader = 64 << 10
	maxIDs    = 1000
	maxIDLen  = 998
)

func MessageID(s string) (string, bool) {
	s = strings.TrimSpace(s)
	s = strings.TrimSuffix(strings.TrimPrefix(s, "<"), ">")
	if s == "" || len(s) > maxIDLen || !utf8.ValidString(s) {
		return "", false
	}
	for _, r := range s {
		if r <= ' ' || r == '<' || r == '>' || r == 0x7f {
			return "", false
		}
	}
	return s, true
}

func MessageIDs(v string) []string {
	var out []string
	for len(out) < maxIDs {
		open := strings.IndexByte(v, '<')
		if open < 0 {
			break
		}
		end := strings.IndexByte(v[open+1:], '>')
		if end < 0 {
			break
		}
		if id, ok := MessageID(v[open+1 : open+1+end]); ok {
			out = append(out, id)
		}
		v = v[open+1+end+1:]
	}
	return out
}

func Field(header []byte, name string) string {
	if len(header) > MaxHeader {
		header = header[:MaxHeader]
	}
	var value []byte
	in := false
	for line := range bytes.Lines(header) {
		line = bytes.TrimRight(line, "\r\n")
		if len(line) == 0 {
			break
		}
		if line[0] == ' ' || line[0] == '\t' {
			if in {
				value = append(append(value, ' '), bytes.TrimSpace(line)...)
			}
			continue
		}
		if in {
			break
		}
		key, rest, ok := bytes.Cut(line, []byte(":"))
		if ok && strings.EqualFold(string(bytes.TrimSpace(key)), name) {
			in = true
			value = append(value[:0], bytes.TrimSpace(rest)...)
		}
	}
	return string(value)
}

func References(header []byte) []string {
	return MessageIDs(Field(header, "References"))
}
