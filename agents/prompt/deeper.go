package prompt

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/stubbedev/lys/lib/gitignore"
)

// Deeper is what the project says of the folders below root that touched, by
// absolute paths, is in, without what was told before. What git ignores, as
// dependencies are, has nothing to say. What could be read is given with an
// error too.
func Deeper(root string, touched []string, told []Instruction) ([]Instruction, error) {
	r := reader{left: maxAllInstructions}
	for _, i := range told {
		r.left -= min(r.left, len(i.Text))
	}
	known := slices.Clone(projectFiles)
	for i, name := range known {
		known[i] = filepath.Join(root, name)
	}
	for _, i := range told {
		known = append(known, i.Path)
	}
	for _, path := range known {
		if info, err := os.Stat(path); err == nil {
			r.read = append(r.read, info)
		}
	}
	folders, err := foldersOf(root, touched)
	errs := []error{err}
	for _, folder := range folders {
		for _, name := range projectFiles {
			errs = append(errs, r.add(filepath.Join(folder, name)))
		}
	}
	return r.out, errors.Join(errs...)
}

// foldersOf are the folders below root that hold what is touched and are the
// project's own, each after the one it is in.
func foldersOf(root string, touched []string) ([]string, error) {
	below := map[string]bool{}
	for _, path := range touched {
		for at := path; ; at = filepath.Dir(at) {
			rel, err := filepath.Rel(root, at)
			if err != nil || !filepath.IsLocal(rel) || rel == "." || below[at] {
				break
			}
			below[at] = true
		}
	}
	if len(below) == 0 {
		return nil, nil
	}
	top, err := gitignore.Open(root)
	if err != nil {
		return nil, err
	}
	rules := map[string]*gitignore.Tree{root: top}
	var out []string
	for _, path := range slices.Sorted(maps.Keys(below)) {
		above, ours := rules[filepath.Dir(path)]
		if !ours || above.Ignored(path, true) {
			continue
		}
		info, err := os.Stat(path)
		if errors.Is(err, fs.ErrNotExist) || err == nil && !info.IsDir() {
			continue
		}
		if err != nil {
			return out, err
		}
		if rules[path], err = above.Below(path); err != nil {
			return out, err
		}
		out = append(out, path)
	}
	return out, nil
}
