package files

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/gitignore"
	"github.com/stubbedev/lys/mcp"
)

const (
	defaultHits = 100
	maxHits     = 1_000
	maxHitLine  = 300
	// maxSearched is the largest file that is searched.
	maxSearched = 8 << 20
)

type searchArgs struct {
	Pattern    string `json:"pattern,omitempty" doc:"A regular expression (RE2) to find in the lines of files. Without one the names of the files are listed."`
	Path       string `json:"path,omitempty" doc:"The file or directory to search; the workspace unless given."`
	Files      string `json:"files,omitempty" doc:"Search only files that this pattern of gitignore matches, like *.go or src/**/*.ts."`
	IgnoreCase bool   `json:"ignore_case,omitempty" doc:"Take upper and lower case for the same."`
	Names      bool   `json:"names_only,omitempty" doc:"Give only the names of the files that match."`
	Ignored    bool   `json:"include_ignored,omitempty" doc:"Search the files that git ignores too."`
	Limit      int    `json:"limit,omitempty" doc:"How many results to give; 100 unless given, at most 1000."`
}

func (f files) search() tool.Tool {
	return tool.Define(tool.Spec{
		Name: "search", Description: "Search the contents of files by a regular expression, or find files by name. " +
			"Files that git ignores and binary files are left out.",
		Parallel: true, Repeatable: true, Public: mcp.Public{Arguments: []string{"pattern", "path", "files"}},
	}, func(_ context.Context, args searchArgs) (tool.Plan, error) {
		path, err := f.resolve(cmp.Or(args.Path, "."))
		if err != nil {
			return tool.Plan{}, err
		}
		if args.Limit < 0 {
			return tool.Plan{}, errors.New("limit cannot be negative")
		}
		s := search{files: f, all: args.Ignored, names: args.Names || args.Pattern == "", limit: min(cmp.Or(args.Limit, defaultHits), maxHits)}
		if args.Files != "" {
			if s.only = gitignore.Parse(args.Files); len(s.only) != 1 {
				return tool.Plan{}, fmt.Errorf("files: %q is not a pattern of gitignore", args.Files)
			}
		}
		if args.Pattern != "" {
			flags := "(?m)"
			if args.IgnoreCase {
				flags = "(?mi)"
			}
			if s.pattern, err = regexp.Compile(flags + args.Pattern); err != nil {
				return tool.Plan{}, fmt.Errorf("pattern: %w", err)
			}
		}
		action := f.act("agents-list", path)
		if args.Pattern != "" {
			action = f.act("agents-search", path, i18n.Str("pattern", strconv.Quote(args.Pattern)))
		}
		return tool.Plan{Action: action, Claims: []tool.Claim{f.bounds.ReadClaim(path)}, Run: func(ctx context.Context, _ func(string)) (tool.Output, error) {
			text, err := s.run(ctx, path)
			return tool.Output{Text: text, Detail: agentsapi.Detail{Path: path}}, err
		}}, nil
	})
}

// search is one search as it runs.
type search struct {
	files
	pattern *regexp.Regexp
	only    gitignore.Patterns
	all     bool
	names   bool
	limit   int

	root   string
	out    strings.Builder
	hits   int
	unread int
}

// errEnough ends a search that has all it may give.
var errEnough = errors.New("enough")

func (s *search) run(ctx context.Context, path string) (string, error) {
	info, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "", s.missing(path)
	case err != nil:
		return "", err
	case !info.IsDir():
		s.root = filepath.Dir(path)
		err = s.file(path)
	default:
		s.root = path
		var tree *gitignore.Tree
		if tree, err = gitignore.Open(path); err == nil {
			err = s.walk(ctx, tree, path)
		}
	}
	if err != nil && !errors.Is(err, errEnough) {
		return "", err
	}
	if s.hits == 0 {
		s.out.WriteString("Nothing matches.")
	}
	if errors.Is(err, errEnough) {
		fmt.Fprintf(&s.out, "\n[There is more than these %s; narrow the search or raise limit.]", count(s.hits, "result"))
	}
	if s.unread > 0 {
		fmt.Fprintf(&s.out, "\n[%s could not be searched: too large, or not to be read.]", count(s.unread, "file"))
	}
	return s.out.String(), nil
}

func (s *search) walk(ctx context.Context, tree *gitignore.Tree, dir string) error {
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		s.unread++
		return nil //nolint:nilerr // It is counted among what could not be searched.
	}
	for _, e := range entries {
		path := filepath.Join(dir, e.Name())
		if e.IsDir() {
			if e.Name() == gitignore.Dir || !s.all && tree.Ignored(path, true) {
				continue
			}
			below, err := tree.Below(path)
			if err == nil {
				err = s.walk(ctx, below, path)
			}
			if err != nil {
				return err
			}
			continue
		}
		if !e.Type().IsRegular() || !s.all && tree.Ignored(path, false) {
			continue
		}
		if err := s.file(path); err != nil {
			return err
		}
	}
	return nil
}

func (s *search) hit(text string) error {
	if s.hits == s.limit {
		return errEnough
	}
	s.hits++
	s.out.WriteString(text)
	s.out.WriteByte('\n')
	return nil
}

func (s *search) file(path string) error {
	below, err := filepath.Rel(s.root, path)
	if err != nil {
		return err
	}
	if s.only != nil && !s.only.Match(filepath.ToSlash(below), false) {
		return nil
	}
	name := s.shown(path)
	if s.pattern == nil {
		return s.hit(name)
	}
	info, err := os.Stat(path)
	if err != nil || info.Size() > maxSearched {
		s.unread++
		return nil //nolint:nilerr // It is counted among what could not be searched.
	}
	data, err := os.ReadFile(path)
	if err != nil {
		s.unread++
		return nil //nolint:nilerr // It is counted among what could not be searched.
	}
	if binary(data) || !s.pattern.Match(data) {
		return nil
	}
	if s.names {
		return s.hit(name)
	}
	lines := bufio.NewScanner(bytes.NewReader(data))
	lines.Buffer(nil, len(data)+1)
	for n := 1; lines.Scan(); n++ {
		if !s.pattern.Match(lines.Bytes()) {
			continue
		}
		line := Shorten(strings.TrimRight(strings.ToValidUTF8(lines.Text(), string(utf8.RuneError)), "\r"), maxHitLine)
		if err := s.hit(fmt.Sprintf("%s:%d: %s", name, n, line)); err != nil {
			return err
		}
	}
	return lines.Err()
}
