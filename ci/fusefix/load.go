package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/stubbedev/lys/ci/internal/target"
)

const targetArch = target.ARM64

type listedPackage struct {
	ImportPath string
	Dir        string
	GoFiles    []string
	Imports    []string
	ImportMap  map[string]string
	DepOnly    bool
	Error      *struct{ Err string }
}

type sourceFile struct {
	path string
	perm os.FileMode
	src  []byte
	ast  *ast.File
}

type checkedPackage struct {
	fset  *token.FileSet
	types *types.Package
	info  *types.Info
	files []sourceFile
}

type result struct {
	ready   chan struct{}
	checked checkedPackage
	err     error
}

var errDependency = errors.New("a dependency failed to type-check")

func load(patterns []string) ([]checkedPackage, error) {
	listed, err := list(patterns)
	if err != nil {
		return nil, err
	}
	fset := token.NewFileSet()
	sizes := types.SizesFor("gc", string(targetArch))
	results := make(map[string]*result, len(listed))
	for _, p := range listed {
		results[p.ImportPath] = &result{ready: make(chan struct{})}
	}
	slots := make(chan struct{}, runtime.GOMAXPROCS(0))
	var wg sync.WaitGroup
	for _, p := range listed {
		wg.Go(func() {
			r := results[p.ImportPath]
			defer close(r.ready)
			imp, err := awaitImports(p, results)
			if err != nil {
				r.err = err
				return
			}
			slots <- struct{}{}
			defer func() { <-slots }()
			r.checked, r.err = check(fset, sizes, p, imp)
		})
	}
	wg.Wait()
	var targets []checkedPackage
	var errs []error
	for _, p := range listed {
		r := results[p.ImportPath]
		switch {
		case errors.Is(r.err, errDependency):
		case r.err != nil:
			errs = append(errs, r.err)
		case !p.DepOnly:
			targets = append(targets, r.checked)
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return targets, nil
}

func list(patterns []string) ([]listedPackage, error) {
	args := append([]string{"list", "-deps", "-json=ImportPath,Dir,GoFiles,Imports,ImportMap,DepOnly,Error", "--"}, patterns...)
	cmd := exec.Command("go", args...) //nolint:gosec // the go tool, listing the patterns the recipe names
	cmd.Env = append(os.Environ(), targetArch.Env()...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list %s for %s/%s: %w: %s", strings.Join(patterns, " "), target.OS, targetArch, err, bytes.TrimSpace(stderr.Bytes()))
	}
	var listed []listedPackage
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var p listedPackage
		err := dec.Decode(&p)
		if errors.Is(err, io.EOF) {
			return listed, nil
		}
		if err != nil {
			return nil, fmt.Errorf("decode the output of go list %s: %w", strings.Join(patterns, " "), err)
		}
		if p.Error != nil {
			return nil, fmt.Errorf("go list %s: %s", p.ImportPath, p.Error.Err)
		}
		listed = append(listed, p)
	}
}

type listImporter struct {
	pkg      listedPackage
	packages map[string]*types.Package
}

func awaitImports(p listedPackage, results map[string]*result) (listImporter, error) {
	imp := listImporter{pkg: p, packages: make(map[string]*types.Package, len(p.Imports))}
	for _, path := range p.Imports {
		dep, ok := results[path]
		if !ok {
			return listImporter{}, fmt.Errorf("%s imports %s, which go list did not list", p.ImportPath, path)
		}
		<-dep.ready
		if dep.err != nil {
			return listImporter{}, errDependency
		}
		imp.packages[path] = dep.checked.types
	}
	return imp, nil
}

func (imp listImporter) Import(path string) (*types.Package, error) {
	if mapped, ok := imp.pkg.ImportMap[path]; ok {
		path = mapped
	}
	if pkg, ok := imp.packages[path]; ok {
		return pkg, nil
	}
	return nil, fmt.Errorf("%s imports %s, which go list did not list among its imports", imp.pkg.ImportPath, path)
}

func check(fset *token.FileSet, sizes types.Sizes, p listedPackage, imp listImporter) (checkedPackage, error) {
	if p.ImportPath == "unsafe" {
		return checkedPackage{types: types.Unsafe}, nil
	}
	files := make([]sourceFile, 0, len(p.GoFiles))
	syntax := make([]*ast.File, 0, len(p.GoFiles))
	for _, name := range p.GoFiles {
		f, err := parseFile(fset, filepath.Join(p.Dir, name))
		if err != nil {
			return checkedPackage{}, err
		}
		files = append(files, f)
		syntax = append(syntax, f.ast)
	}
	var errs []error
	conf := types.Config{
		Importer:         imp,
		Sizes:            sizes,
		IgnoreFuncBodies: p.DepOnly,
		Error:            func(err error) { errs = append(errs, err) },
	}
	info := &types.Info{}
	if !p.DepOnly {
		info.Types = make(map[ast.Expr]types.TypeAndValue)
		info.Defs = make(map[*ast.Ident]types.Object)
		info.Uses = make(map[*ast.Ident]types.Object)
	}
	pkg, _ := conf.Check(p.ImportPath, fset, syntax, info)
	if len(errs) > 0 {
		return checkedPackage{}, fmt.Errorf("type-check %s: %w", p.ImportPath, errors.Join(errs...))
	}
	if p.DepOnly {
		files = nil
	}
	return checkedPackage{fset: fset, types: pkg, info: info, files: files}, nil
}

func parseFile(fset *token.FileSet, path string) (sourceFile, error) {
	f, err := os.Open(path) //nolint:gosec // a source file go list names
	if err != nil {
		return sourceFile{}, fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		return sourceFile{}, fmt.Errorf("stat %s: %w", path, err)
	}
	src, err := io.ReadAll(f)
	if err != nil {
		return sourceFile{}, fmt.Errorf("read %s: %w", path, err)
	}
	syntax, err := parser.ParseFile(fset, path, src, parser.SkipObjectResolution)
	if err != nil {
		return sourceFile{}, fmt.Errorf("parse %s: %w", path, err)
	}
	return sourceFile{path: path, perm: stat.Mode().Perm(), src: src, ast: syntax}, nil
}
