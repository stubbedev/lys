// Package library finds what the user and their projects wrote for the agents
// to work by: skills and commands, as Markdown files. A project's are read
// only once the user trusts it, and never from outside of it. All of them are
// text: nothing here starts anything.
package library

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/lib/frontmatter"
	"github.com/stubbedev/lys/lib/xdg"
)

const (
	// maxDocument is how large a file may be, and maxFound how many a
	// directory may hold.
	maxDocument = 256 << 10
	maxFound    = 500
	// maxDescription is how much of a description is told.
	maxDescription = 1_024
	maxHint        = 200

	extension = ".md"
)

// shared are the directories that agents of any make look in, below the home
// folder and below a project.
var shared = []string{".agents", ".claude"}

// plain is a name that a prompt and a rule can hold.
var plain = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// Library is what the user of env and the projects they trust have.
type Library struct{ env xdg.Env }

// New is the library of the user of env.
func New(env xdg.Env) Library { return Library{env} }

// Project is a workspace as far as a library reads it.
type Project struct {
	Root    string
	Trusted bool
}

// source is a directory that holds documents of a kind.
type source struct {
	files fs.FS
	dir   string
	// project is one that the project brings, not the user.
	project bool
}

// each hands do every directory called kind there is to look in. The user's
// come first: what they hold is not taken the name of by a project.
func (l Library) each(p Project, kind string, do func(source) error) error {
	var dirs []string
	if dir, ok := l.env.ConfigDir(agentsapi.Program); ok {
		dirs = append(dirs, filepath.Join(dir, kind))
	}
	home, atHome := l.env.Home()
	if atHome {
		for _, in := range shared {
			dirs = append(dirs, filepath.Join(home, in, kind))
		}
	}
	for _, dir := range dirs {
		if err := do(source{files: os.DirFS(dir), dir: dir}); err != nil {
			return err
		}
	}
	if !p.Trusted || atHome && filepath.Clean(home) == p.Root {
		return nil
	}
	root, err := os.OpenRoot(p.Root)
	if err != nil {
		return fmt.Errorf("look for the %s of the project: %w", kind, err)
	}
	defer func() { _ = root.Close() }()
	for _, in := range shared {
		files, err := fs.Sub(root.FS(), path.Join(in, kind))
		if err != nil {
			return err
		}
		if err := do(source{files: files, dir: filepath.Join(p.Root, in, kind), project: true}); err != nil {
			return err
		}
	}
	return nil
}

// absent reports a file or a directory that is not there.
func absent(err error) bool { return errors.Is(err, fs.ErrNotExist) || errors.Is(err, unix.ENOTDIR) }

// words is text that YAML may take for a list, as it does "[path]".
type words string

// UnmarshalYAML implements yaml.Unmarshaler.
func (w *words) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind != yaml.SequenceNode {
		return node.Decode((*string)(w))
	}
	var list []string
	if err := node.Decode(&list); err != nil {
		return err
	}
	*w = words("[" + strings.Join(list, ", ") + "]")
	return nil
}

// line is text as one line of at most most characters.
func line(text string, most int) string {
	text = strings.Join(strings.Fields(text), " ")
	if utf8.RuneCountInString(text) <= most {
		return text
	}
	return string([]rune(text)[:most-1]) + "…"
}

// read is the text of a file.
func read(files fs.FS, name string) (string, error) {
	info, err := fs.Stat(files, name)
	switch {
	case err != nil:
		return "", err
	case !info.Mode().IsRegular():
		return "", errors.New("it is no regular file")
	case info.Size() > maxDocument:
		return "", fmt.Errorf("it is larger than %d bytes", maxDocument)
	}
	data, err := fs.ReadFile(files, name)
	if err != nil {
		return "", err
	}
	if !utf8.Valid(data) || strings.ContainsRune(string(data), 0) {
		return "", errors.New("it is no text")
	}
	return string(data), nil
}

// document is the file name with its settings in what into points to.
func document(files fs.FS, name string, into any) (string, error) {
	text, err := read(files, name)
	if err != nil {
		return "", err
	}
	if err := frontmatter.Read(text, into); err != nil {
		return "", err
	}
	_, body, _ := frontmatter.Cut(text)
	return strings.TrimSpace(body), nil
}
