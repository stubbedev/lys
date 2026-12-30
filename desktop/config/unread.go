package config

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	agentsidentity "github.com/stubbedev/lys/agents/identity"
	"github.com/stubbedev/lys/desktop/configfile"
	mcpidentity "github.com/stubbedev/lys/mcp/identity"
)

// movedFile is a file that a program had its own settings in, which are at
// path in the config now.
type movedFile struct{ program, name, path string }

// movedFiles are read by nothing. One that is there is reported, so that no
// setting is dropped without a word.
var movedFiles = []movedFile{
	{mcpidentity.Name, configfile.Main, MCPPath},
	{agentsidentity.Name, "mcp.json", AgentMCPServersPath},
	{agentsidentity.Name, "hooks.json", AgentHooksPath},
	{agentsidentity.Name, "lsp.json", AgentLanguageServersPath},
}

// of is where the file is for the config in dir.
func (m movedFile) of(dir string) string {
	return filepath.Join(filepath.Dir(dir), m.program, m.name)
}

func (m movedFile) diagnostic(dir string) Diagnostic {
	d := Diagnostic{Kind: DiagnosticError, Title: "former config file"}.
		field("File", m.of(dir)).
		field("Reason", "it is no longer read: its settings are at "+m.path)
	d.Hint = fmt.Sprintf("write them under %s in %s, then delete the file", m.path, DiscoverMain(dir))
	return d
}

// movedFilesIn are those that are there beside the config in dir.
func movedFilesIn(dir string) []movedFile {
	return slices.DeleteFunc(slices.Clone(movedFiles), func(m movedFile) bool { return !fileExists(m.of(dir)) })
}

// unreadFiles is why the files could not be read when they last were, nil for
// one that was.
type unreadFiles struct{ main, runtime error }

func (s *Service) setUnread(file *error, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	*file = err
}

// Unread is why something that the user's files set at path, or under it, is
// not in effect, nil when all of it is. A program whose settings keep something
// from happening asks for it, since the config then has a default in the place
// of a rule.
func (s *Service) Unread(path string) error {
	s.mu.Lock()
	now, problems := *s.cur.Load(), []error{s.unread.main, s.unread.runtime}
	s.mu.Unlock()
	for _, r := range slices.Concat(now.configRefused, now.refused) {
		if atOrUnder(r.path, path) || atOrUnder(path, r.path) {
			problems = append(problems, r.why())
		}
	}
	for _, m := range movedFilesIn(s.dir) {
		if atOrUnder(m.path, path) || atOrUnder(path, m.path) {
			problems = append(problems, m.diagnostic(s.dir))
		}
	}
	return errors.Join(problems...)
}

// Whole reads the part of the config at path that at picks out, an error while
// something the user's files set there is not in effect.
func Whole[T any](s *Service, path string, at func(*Config) T) func() (T, error) {
	return func() (T, error) {
		held := at(s.Config())
		if err := s.Unread(path); err != nil {
			return held, fmt.Errorf("read %s of the configuration: %w", path, err)
		}
		return held, nil
	}
}

func atOrUnder(path, section string) bool {
	return path == section || strings.HasPrefix(path, section+".")
}

// why is the error of the value that was refused.
func (r refusal) why() error {
	switch {
	case r.err != nil:
		return r.err
	case r.removed != nil:
		return r.removed.setError(r.path)
	}
	return noFieldError(r.path)
}
