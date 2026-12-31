package bridge

import (
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/tui/common"
	"github.com/stubbedev/lys/agents/internal/tui/message"
	"github.com/stubbedev/lys/lib/xdg"
)

// maxNamed is how many pictures one message shows of those it names.
const maxNamed = 10

// named finds what may be the path of a file in a text: the target of a link,
// what is quoted, and each word, in which a backslash keeps a space.
var named = regexp.MustCompile("\\]\\(<?([^)>\\n]+)>?\\)|`([^`\\n]+)`|\"([^\"\\n]+)\"|'([^'\\n]+)'|((?:\\\\ |[^\\s`\"'<>()\\[\\],;])+)")

// picturesIn are the pictures that a text names by their paths, which begin at
// dir or home when they are not absolute.
func picturesIn(text, dir, home string) []message.ReferencedImage {
	var out []message.ReferencedImage
	seen := map[string]bool{}
	for _, m := range named.FindAllStringSubmatch(text, -1) {
		name := strings.Join(m[1:], "")
		name = strings.TrimRight(strings.TrimPrefix(name, "@"), ".:!?")
		if !common.IsImagePath(name) {
			continue
		}
		path := pathOf(name, dir, home)
		if path == "" || seen[path] {
			continue
		}
		seen[path] = true
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() > agentsapi.MaxFile {
			continue
		}
		out = append(out, message.ReferencedImage{Name: filepath.Base(path), Path: path})
		if len(out) == maxNamed {
			break
		}
	}
	return out
}

// pathOf is the file that name names, "" for one that is not on this machine.
func pathOf(name, dir, home string) string {
	if strings.Contains(name, "://") {
		at, err := url.Parse(name)
		if err != nil || at.Scheme != "file" || at.Host != "" {
			return ""
		}
		return filepath.Clean(at.Path)
	}
	name = xdg.ExpandHome(strings.ReplaceAll(name, `\ `, " "), home)
	if filepath.IsAbs(name) {
		return filepath.Clean(name)
	}
	return filepath.Join(dir, name)
}
