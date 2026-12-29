package memory

import (
	"bufio"
	"errors"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/stubbedev/lys/lib/gitignore"
)

// maxConfig is how much of what git keeps of a project is read.
const maxConfig = 1 << 20

// Project names the project at root for the memories: by where its origin is,
// so that its clones and worktrees share them, or by its path. One that is
// not trusted is always named by its path, as it could give itself the origin
// of another.
func Project(root string, trusted bool) (string, error) {
	if !trusted {
		return root, nil
	}
	config, err := configOf(root)
	if err != nil || config == "" {
		return root, err
	}
	file, err := os.Open(config)
	if errors.Is(err, fs.ErrNotExist) {
		return root, nil
	}
	if err != nil {
		return "", err
	}
	defer file.Close()
	if origin := clean(originIn(io.LimitReader(file, maxConfig))); origin != "" {
		return origin, nil
	}
	return root, nil
}

// configOf is the configuration that git keeps of the project that root is
// in, "" for none. In a worktree, .git is a file that names its directory.
func configOf(root string) (string, error) {
	for dir := root; ; dir = filepath.Dir(dir) {
		at := filepath.Join(dir, gitignore.Dir)
		info, err := os.Stat(at)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			if dir == filepath.Dir(dir) {
				return "", nil
			}
			continue
		case err != nil:
			return "", err
		case info.IsDir():
			return filepath.Join(at, "config"), nil
		}
		from, err := line(at)
		if err != nil {
			return "", err
		}
		from, ok := strings.CutPrefix(from, "gitdir:")
		if !ok {
			return "", nil
		}
		kept := below(dir, strings.TrimSpace(from))
		common, err := line(filepath.Join(kept, "commondir"))
		if errors.Is(err, fs.ErrNotExist) {
			return filepath.Join(kept, "config"), nil
		}
		return filepath.Join(below(kept, common), "config"), err
	}
}

func below(dir, path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(dir, path)
}

func line(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxConfig))
	first, _, _ := strings.Cut(string(data), "\n")
	return strings.TrimSpace(first), err
}

func originIn(config io.Reader) string {
	within := false
	lines := bufio.NewScanner(config)
	for lines.Scan() {
		text := strings.TrimSpace(lines.Text())
		if strings.HasPrefix(text, "[") {
			within = text == `[remote "origin"]`
			continue
		}
		if name, value, ok := strings.Cut(text, "="); ok && within && strings.EqualFold(strings.TrimSpace(name), "url") {
			return strings.Trim(strings.TrimSpace(value), `"`)
		}
	}
	return ""
}

// clean is origin without the way to it, who asks and .git, "" for one that
// is no address.
func clean(origin string) string {
	host, path := "", ""
	if u, err := url.Parse(origin); err == nil && u.Host != "" {
		host, path = u.Hostname(), u.Path
	} else if before, after, ok := strings.Cut(origin, ":"); ok && !strings.ContainsAny(before, "/ ") {
		host, path = before[strings.LastIndex(before, "@")+1:], after
	}
	path = strings.TrimSuffix(strings.Trim(path, "/"), ".git")
	if host == "" || path == "" {
		return ""
	}
	return strings.ToLower(host) + "/" + path
}
