// Package gitignore tells which files git ignores, by the patterns of
// gitignore(5).
package gitignore

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/sys/unix"
)

const (
	// File is the name of the files that hold patterns.
	File = ".gitignore"
	// Dir is where git keeps a repository.
	Dir = ".git"
)

type pattern struct {
	match *regexp.Regexp
	keep  bool
	dirs  bool
}

// Patterns are the patterns of one file, which hold for what is below the
// directory of the file.
type Patterns []pattern

// Parse reads the lines of a file of patterns. A line that is no pattern
// matches nothing, as with git.
func Parse(text string) Patterns {
	var out Patterns
	for line := range strings.Lines(text) {
		if p, ok := parse(strings.TrimRight(line, "\r\n")); ok {
			out = append(out, p)
		}
	}
	return out
}

func parse(line string) (p pattern, ok bool) {
	for strings.HasSuffix(line, " ") && !strings.HasSuffix(line, `\ `) {
		line = line[:len(line)-1]
	}
	if line == "" || line[0] == '#' {
		return pattern{}, false
	}
	line, p.keep = strings.CutPrefix(line, "!")
	line, p.dirs = strings.CutSuffix(line, "/")
	if line == "" {
		return pattern{}, false
	}
	anywhere := !strings.Contains(line, "/")
	line = strings.TrimPrefix(line, "/")
	expression, err := translate(line)
	if err != nil {
		return pattern{}, false
	}
	if anywhere {
		expression = "(?:.*/)?" + expression
	}
	p.match, err = regexp.Compile("(?s)^" + expression + "$")
	return p, err == nil
}

var errNoPattern = errors.New("no pattern")

// translate is the regular expression of a pattern.
func translate(glob string) (string, error) {
	var out strings.Builder
	for i := 0; i < len(glob); i++ {
		switch c := glob[i]; c {
		case '*':
			begins := i == 0 || glob[i-1] == '/'
			switch rest := glob[i:]; {
			case begins && strings.HasPrefix(rest, "**/"):
				out.WriteString("(?:.*/)?")
				i += 2
			case begins && rest == "**":
				out.WriteString(".+")
				i++
			default:
				out.WriteString("[^/]*")
				for i+1 < len(glob) && glob[i+1] == '*' {
					i++
				}
			}
		case '?':
			out.WriteString("[^/]")
		case '[':
			set, length, err := bracket(glob[i:])
			if err != nil {
				return "", err
			}
			out.WriteString(set)
			i += length - 1
		case '\\':
			if i++; i == len(glob) {
				return "", errNoPattern
			}
			out.WriteString(regexp.QuoteMeta(glob[i : i+1]))
		default:
			out.WriteString(regexp.QuoteMeta(glob[i : i+1]))
		}
	}
	return out.String(), nil
}

// special are the bytes that mean something in a set.
const special = `[]^-\`

// bracket translates the set glob begins with, length bytes long.
func bracket(glob string) (set string, length int, err error) {
	var out strings.Builder
	out.WriteByte('[')
	i := 1
	if i < len(glob) && (glob[i] == '!' || glob[i] == '^') {
		out.WriteString("^/")
		i++
	}
	for first := true; i < len(glob); first, i = false, i+1 {
		switch c := glob[i]; {
		case c == ']' && !first:
			out.WriteByte(']')
			return out.String(), i + 1, nil
		case c == '[' && strings.HasPrefix(glob[i:], "[:"):
			end := strings.Index(glob[i:], ":]")
			if end < 0 {
				return "", 0, errNoPattern
			}
			out.WriteString(glob[i : i+end+2])
			i += end + 1
		case c == '\\':
			if i++; i == len(glob) {
				return "", 0, errNoPattern
			}
			if strings.IndexByte(special, glob[i]) >= 0 {
				out.WriteByte('\\')
			}
			out.WriteByte(glob[i])
		case strings.IndexByte(`[]^`, c) >= 0:
			out.WriteString(`\` + glob[i:i+1])
		default:
			out.WriteByte(c)
		}
	}
	return "", 0, errNoPattern
}

// says is what the last pattern that matches says of a path below the
// directory of the patterns.
func (ps Patterns) says(name string, dir bool) (ignored, known bool) {
	for _, p := range slices.Backward(ps) {
		if p := p; (dir || !p.dirs) && p.match.MatchString(name) {
			return !p.keep, true
		}
	}
	return false, false
}

// Match reports whether the patterns ignore a path below their directory,
// which is written with slashes.
func (ps Patterns) Match(name string, dir bool) bool {
	ignored, _ := ps.says(name, dir)
	return ignored
}

// Tree is what git ignores in a directory, with what the directories above
// it say.
type Tree struct {
	above *Tree
	// dir is the absolute path of the directory.
	dir   string
	rules Patterns
}

// Open reads what holds in dir, an absolute path: the patterns of the
// directories from its repository down to it, and those the repository keeps
// for itself. Outside a repository only those of dir hold.
func Open(dir string) (*Tree, error) {
	above := []string{dir}
	repository := false
	for at := dir; ; at = filepath.Dir(at) {
		if at != dir {
			above = append(above, at)
		}
		if _, err := os.Lstat(filepath.Join(at, Dir)); err == nil {
			repository = true
			break
		}
		if at == filepath.Dir(at) {
			break
		}
	}
	if !repository {
		return (*Tree)(nil).Below(dir)
	}
	root := above[len(above)-1]
	excludes, err := read(filepath.Join(root, Dir, "info", "exclude"))
	if err != nil {
		return nil, err
	}
	tree := &Tree{dir: root, rules: excludes}
	for _, a := range slices.Backward(above) {
		if tree, err = tree.Below(a); err != nil {
			return nil, err
		}
	}
	return tree, nil
}

// Below is what holds in dir, a directory of t.
func (t *Tree) Below(dir string) (*Tree, error) {
	rules, err := read(filepath.Join(dir, File))
	if err != nil {
		return nil, err
	}
	if len(rules) == 0 && t != nil {
		return t, nil
	}
	return &Tree{above: t, dir: dir, rules: rules}, nil
}

func read(name string) (Patterns, error) {
	data, err := os.ReadFile(name) //nolint:gosec // The file is one git itself reads.
	switch {
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, unix.ENOTDIR), errors.Is(err, unix.EISDIR):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("read what git ignores: %w", err)
	}
	return Parse(string(data)), nil
}

// Ignored reports whether git ignores the file or directory at an absolute
// path in the directory of t, given that it does not ignore the directory.
// The repository itself counts as ignored.
func (t *Tree) Ignored(name string, dir bool) bool {
	if path.Base(filepath.ToSlash(name)) == Dir {
		return true
	}
	for at := t; at != nil; at = at.above {
		below, err := filepath.Rel(at.dir, name)
		if err != nil {
			continue
		}
		if ignored, known := at.rules.says(filepath.ToSlash(below), dir); known {
			return ignored
		}
	}
	return false
}
