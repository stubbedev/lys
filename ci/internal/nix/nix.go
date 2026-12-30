// Package nix reads the repository's Nix files as far as its CI tools
// need: which bytes are code, strings or comments, the attribute
// bindings and their values, and the Go packages a package builds.
package nix

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// FlakeFile is the flake, which names every Nix file it is made of.
const FlakeFile = "flake.nix"

type byteKind uint8

const (
	codeByte byteKind = iota
	stringByte
	commentByte
)

// Span is the byte range [Start, End) of a string's contents.
type Span struct {
	Start, End int
}

// File is a Nix file's source, each byte classified as code, string or
// comment.
type File struct {
	Path    string
	Src     []byte
	kind    []byteKind
	strings []Span
}

// Read reads and classifies the Nix file at file in fsys.
func Read(fsys fs.FS, file string) (*File, error) {
	src, err := fs.ReadFile(fsys, file)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", file, err)
	}
	kind, spans, err := classify(src)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	return &File{Path: file, Src: src, kind: kind, strings: spans}, nil
}

type frame uint8

const (
	codeFrame frame = iota
	doubleQuoted
	indented
)

func classify(src []byte) ([]byteKind, []Span, error) {
	kind := make([]byteKind, len(src))
	stack := []frame{codeFrame}
	depth := []int{0}
	var spans []Span
	var open []int
	push := func(f frame, start int) {
		stack, depth = append(stack, f), append(depth, 0)
		if f != codeFrame {
			open = append(open, start)
		}
	}
	pop := func(end int) {
		if stack[len(stack)-1] != codeFrame {
			spans = append(spans, Span{Start: open[len(open)-1], End: end})
			open = open[:len(open)-1]
		}
		stack, depth = stack[:len(stack)-1], depth[:len(depth)-1]
	}
	mark := func(i, n int, k byteKind) {
		for j := i; j < i+n && j < len(src); j++ {
			kind[j] = k
		}
	}
	for i := 0; i < len(src); {
		top := stack[len(stack)-1]
		rest := src[i:]
		switch top {
		case codeFrame:
			switch {
			case rest[0] == '#':
				end := bytes.IndexByte(rest, '\n')
				if end < 0 {
					end = len(rest)
				}
				mark(i, end, commentByte)
				i += end
			case bytes.HasPrefix(rest, []byte("/*")):
				end := bytes.Index(rest[2:], []byte("*/"))
				if end < 0 {
					return nil, nil, errors.New("an unterminated /* comment")
				}
				mark(i, end+4, commentByte)
				i += end + 4
			case rest[0] == '"':
				push(doubleQuoted, i+1)
				i++
			case bytes.HasPrefix(rest, []byte("''")):
				push(indented, i+2)
				i += 2
			case rest[0] == '{':
				depth[len(depth)-1]++
				i++
			case rest[0] == '}':
				if depth[len(depth)-1] == 0 && len(stack) > 1 {
					pop(i)
				} else {
					depth[len(depth)-1]--
				}
				i++
			default:
				i++
			}
		case doubleQuoted:
			switch {
			case rest[0] == '\\':
				mark(i, 2, stringByte)
				i += 2
			case rest[0] == '"':
				pop(i)
				i++
			case bytes.HasPrefix(rest, []byte("${")):
				push(codeFrame, i)
				i += 2
			default:
				kind[i] = stringByte
				i++
			}
		case indented:
			switch {
			case bytes.HasPrefix(rest, []byte("'''")), bytes.HasPrefix(rest, []byte("''$")), bytes.HasPrefix(rest, []byte("''\\")):
				mark(i, 3, stringByte)
				i += 3
			case bytes.HasPrefix(rest, []byte("''")):
				pop(i)
				i += 2
			case bytes.HasPrefix(rest, []byte("${")):
				push(codeFrame, i)
				i += 2
			default:
				kind[i] = stringByte
				i++
			}
		}
	}
	if len(stack) != 1 {
		return nil, nil, errors.New("an unterminated string or interpolation")
	}
	slices.SortFunc(spans, func(a, b Span) int { return a.Start - b.Start })
	return kind, spans, nil
}

// Line is the 1-based line of the byte at offset.
func (f *File) Line(offset int) int {
	return 1 + bytes.Count(f.Src[:offset], []byte("\n"))
}

// Code reports whether the byte at offset is code.
func (f *File) Code(offset int) bool {
	return f.kind[offset] == codeByte
}

// Text is the source from start to end without comments, each run of
// code whitespace one space.
func (f *File) Text(start, end int) string {
	var b strings.Builder
	space := false
	for i := start; i < end; i++ {
		c := f.Src[i]
		if f.kind[i] == commentByte {
			continue
		}
		if f.kind[i] == codeByte && (c == ' ' || c == '\t' || c == '\n' || c == '\r') {
			space = true
			continue
		}
		if space && b.Len() > 0 {
			b.WriteByte(' ')
		}
		space = false
		b.WriteByte(c)
	}
	return b.String()
}

func identByte(c byte) bool {
	return c == '_' || c == '\'' || c == '-' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// Word is the identifier that starts at at.
func (f *File) Word(at int) string {
	end := at
	for end < len(f.Src) && f.Code(end) && identByte(f.Src[end]) {
		end++
	}
	return string(f.Src[at:end])
}

// WordStart reports whether an identifier can start at at.
func (f *File) WordStart(at int) bool {
	return at == 0 || !f.Code(at-1) || !identByte(f.Src[at-1])
}

// SkipSpace is the offset of the first byte from at that is neither
// whitespace nor comment.
func (f *File) SkipSpace(at int) int {
	for at < len(f.Src) && (f.kind[at] == commentByte || f.Code(at) && strings.IndexByte(" \t\r\n", f.Src[at]) >= 0) {
		at++
	}
	return at
}

// ExpressionEnd is the offset of the ; or closing bracket that ends
// the expression starting at start.
func (f *File) ExpressionEnd(start int) (int, error) {
	depth := 0
	pending := map[int]int{}
	for i := start; i < len(f.Src); i++ {
		if !f.Code(i) {
			continue
		}
		c := f.Src[i]
		switch {
		case c == '(' || c == '[' || c == '{':
			depth++
		case c == ')' || c == ']' || c == '}':
			if depth == 0 {
				return i, nil
			}
			depth--
		case c == ';':
			if pending[depth] > 0 {
				pending[depth]--
				continue
			}
			if depth == 0 {
				return i, nil
			}
		case f.WordStart(i) && identByte(c):
			switch f.Word(i) {
			case "let":
				depth++
			case "in":
				depth--
			case "with", "assert":
				pending[depth]++
			}
		}
	}
	return 0, fmt.Errorf("%s:%d: the expression has no end", f.Path, f.Line(start))
}

func (f *File) attrPathBefore(eq int) (string, int) {
	end := eq
	for end > 0 && f.Code(end-1) && (f.Src[end-1] == ' ' || f.Src[end-1] == '\t') {
		end--
	}
	start := end
	for start > 0 && f.Code(start-1) && (identByte(f.Src[start-1]) || f.Src[start-1] == '.') {
		start--
	}
	return string(f.Src[start:end]), start
}

// Binding is an attribute binding: its attribute path Key at At, and
// its value from ValueStart to ValueEnd.
type Binding struct {
	Key        string
	At         int
	ValueStart int
	ValueEnd   int
}

// Bindings are the file's attribute bindings in order.
func (f *File) Bindings() ([]Binding, error) {
	var out []Binding
	for i := 0; i < len(f.Src); i++ {
		if !f.Code(i) || f.Src[i] != '=' {
			continue
		}
		if i+1 < len(f.Src) && f.Src[i+1] == '=' || i > 0 && strings.IndexByte("=!<>", f.Src[i-1]) >= 0 {
			i++
			continue
		}
		key, at := f.attrPathBefore(i)
		if key == "" {
			continue
		}
		start := f.SkipSpace(i + 1)
		end, err := f.ExpressionEnd(start)
		if err != nil {
			return nil, err
		}
		out = append(out, Binding{Key: key, At: at, ValueStart: start, ValueEnd: end})
	}
	return out, nil
}

var subPackagesList = regexp.MustCompile(`^\[([^\]]*)\]$`)

// SubPackages are the package directories the subPackages bindings of
// files list.
func SubPackages(files []*File) ([]string, error) {
	var out []string
	var errs []error
	for _, f := range files {
		bindings, err := f.Bindings()
		if err != nil {
			return nil, err
		}
		for _, b := range bindings {
			if b.Key != "subPackages" {
				continue
			}
			m := subPackagesList.FindStringSubmatch(string(f.Src[b.ValueStart:b.ValueEnd]))
			if m == nil {
				errs = append(errs, fmt.Errorf("%s:%d: subPackages is not a list of package directories", f.Path, f.Line(b.At)))
				continue
			}
			for field := range strings.FieldsSeq(m[1]) {
				dir, err := strconv.Unquote(field)
				if err != nil {
					errs = append(errs, fmt.Errorf("%s:%d: subPackages element %s: %w", f.Path, f.Line(b.At), field, err))
					continue
				}
				out = append(out, dir)
			}
		}
	}
	return out, errors.Join(errs...)
}

// OuterStrings are the file's strings that lie in no other string.
func (f *File) OuterStrings() []Span {
	var out []Span
	for _, s := range f.strings {
		if len(out) > 0 && s.Start < out[len(out)-1].End {
			continue
		}
		out = append(out, s)
	}
	return out
}
