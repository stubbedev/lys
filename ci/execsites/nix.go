package main

import (
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/stubbedev/lys/ci/internal/nix"
)

const flakeFile = "flake.nix"

var relativeNix = regexp.MustCompile(`(?:^|[^A-Za-z0-9_./'-])(\.\.?/[A-Za-z0-9_./-]+\.nix)\b`)

var checkImport = regexp.MustCompile(`\(\s*checks\s+"[^"]*"\s+(\./[A-Za-z0-9_./-]+\.nix)\s*\)`)

func references(f *nix.File) []string {
	checks := map[int]bool{}
	for _, m := range checkImport.FindAllSubmatchIndex(f.Src, -1) {
		checks[m[2]] = true
	}
	var refs []string
	for _, m := range relativeNix.FindAllSubmatchIndex(f.Src, -1) {
		if !f.Code(m[2]) || checks[m[2]] {
			continue
		}
		refs = append(refs, path.Join(path.Dir(f.Path), string(f.Src[m[2]:m[3]])))
	}
	return refs
}

var devShellsAttr = regexp.MustCompile(`\bdevShells\b`)

func definesDevShells(f *nix.File) bool {
	for _, m := range devShellsAttr.FindAllIndex(f.Src, -1) {
		if f.Code(m[0]) {
			return true
		}
	}
	return false
}

func runtimeNix(fsys fs.FS) ([]*nix.File, error) {
	var files []*nix.File
	seen := map[string]bool{flakeFile: true}
	queue := []string{flakeFile}
	for len(queue) > 0 {
		file := queue[0]
		queue = queue[1:]
		f, err := nix.Read(fsys, file)
		if err != nil {
			return nil, err
		}
		if file != flakeFile && definesDevShells(f) {
			continue
		}
		files = append(files, f)
		for _, ref := range references(f) {
			if !seen[ref] {
				seen[ref] = true
				queue = append(queue, ref)
			}
		}
	}
	slices.SortFunc(files, func(a, b *nix.File) int { return strings.Compare(a.Path, b.Path) })
	return files, nil
}
