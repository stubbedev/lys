package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/stubbedev/lys/ci/internal/target"
)

// toolchain is what plan asks of the go command and git: the packages
// mains link, the files of the tree git tracks or would, and the files
// of a module outside the repository, by its directory.
type toolchain interface {
	Packages(mains []string) ([]goPackage, error)
	Tracked() ([]string, error)
	ModuleFiles(dir string) fs.FS
}

// goPackage is a package go list -deps names for one of the
// architectures a release has, with its files on all of them: a standard
// one, or one of a module, its directory relative to the repository's
// root when the module is the repository's own.
type goPackage struct {
	ImportPath string
	Standard   bool
	Dir        string
	GoFiles    []string
	Module     string
	ModuleDir  string
}

// goTools is the toolchain of the go command and git, run in root, the
// root of the module module.
type goTools struct {
	root, module string
}

const goListFormat = "{{.ImportPath}}\t{{.Standard}}\t{{.Dir}}\t{{join .GoFiles \" \"}}\t{{with .Module}}{{.Path}}\t{{.Dir}}{{end}}"

func (g goTools) Packages(mains []string) ([]goPackage, error) {
	archs := target.Architectures()
	listed := make([][]goPackage, len(archs))
	errs := make([]error, len(archs))
	var wg sync.WaitGroup
	for i, arch := range archs {
		wg.Go(func() { listed[i], errs[i] = g.packagesFor(arch, mains) })
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	var pkgs []goPackage
	at := map[string]int{}
	for _, some := range listed {
		for _, p := range some {
			i, known := at[p.ImportPath]
			if !known {
				at[p.ImportPath] = len(pkgs)
				pkgs = append(pkgs, p)
				continue
			}
			for _, f := range p.GoFiles {
				if !slices.Contains(pkgs[i].GoFiles, f) {
					pkgs[i].GoFiles = append(pkgs[i].GoFiles, f)
				}
			}
		}
	}
	return pkgs, nil
}

func (g goTools) packagesFor(arch target.Arch, mains []string) ([]goPackage, error) {
	out, err := g.output(arch.Env(), "go", append([]string{"list", "-deps", "-f", goListFormat}, mains...)...)
	if err != nil {
		return nil, fmt.Errorf("for %s: %w", arch, err)
	}
	var pkgs []goPackage
	for line := range strings.SplitSeq(strings.TrimSpace(string(out)), "\n") {
		f := strings.Split(line, "\t")
		if len(f) < 4 {
			continue
		}
		p := goPackage{ImportPath: f[0], Standard: f[1] == "true", Dir: f[2], GoFiles: strings.Fields(f[3])}
		if len(f) >= 6 {
			p.Module, p.ModuleDir = f[4], f[5]
		}
		if p.Module == g.module {
			rel, err := filepath.Rel(g.root, p.Dir)
			if err != nil {
				return nil, fmt.Errorf("the directory of %s: %w", p.ImportPath, err)
			}
			p.Dir = filepath.ToSlash(rel)
		}
		pkgs = append(pkgs, p)
	}
	return pkgs, nil
}

func (g goTools) Tracked() ([]string, error) {
	out, err := g.output(nil, "git", "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if err != nil {
		return nil, err
	}
	var files []string
	for p := range strings.SplitSeq(string(out), "\x00") {
		if p != "" {
			files = append(files, p)
		}
	}
	return files, nil
}

func (goTools) ModuleFiles(dir string) fs.FS { return os.DirFS(dir) }

func (g goTools) output(env []string, name string, args ...string) ([]byte, error) {
	cmd := exec.Command(name, args...) //nolint:gosec // go and git on the packages and files of this repository
	cmd.Dir = g.root
	cmd.Env = append(os.Environ(), env...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("%s %s in %s: %w: %s", name, strings.Join(args, " "), g.root, err, bytes.TrimSpace(stderr.Bytes()))
	}
	return out, nil
}
