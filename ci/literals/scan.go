package main

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/stubbedev/lys/ci/internal/gograph"
)

const thirdParty = "third_party"

type position struct {
	file string
	line int
}

func (p position) String() string { return fmt.Sprintf("%s:%d", p.file, p.line) }

func (p position) dir() string { return path.Dir(p.file) }

// spelling is one place that writes a value out: a literal, or a constant put
// together with one.
type spelling struct {
	at   position
	test bool
	// constant is the name of the constant it declares, "" for any other use.
	constant string
	// importable is a constant that other packages can import, unless it is
	// below an internal directory of another part of the tree.
	importable bool
}

// spellings is every place that spells each value.
type spellings map[string][]spelling

type sourceFile struct {
	path      string
	syntax    *ast.File
	generated bool
	imports   map[string]string
}

type constant struct {
	expr ast.Expr
	file *sourceFile
}

type scanner struct {
	module string
	fset   *token.FileSet
	// constants is the constants of each package, by its directory.
	constants map[string]map[string]constant
	found     spellings
}

func scan(fsys fs.FS, module string) (spellings, error) {
	var names []string
	err := fs.WalkDir(fsys, ".", func(name string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && name != "." && (gograph.SkippedDir(d.Name()) || d.Name() == thirdParty):
			return fs.SkipDir
		case !d.IsDir() && path.Ext(name) == ".go":
			names = append(names, name)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("list the Go files: %w", err)
	}
	s := &scanner{module: module, fset: token.NewFileSet(), constants: map[string]map[string]constant{}, found: spellings{}}
	files, err := s.parse(fsys, names)
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		s.declare(f)
	}
	for _, f := range files {
		s.read(f)
	}
	return s.found, nil
}

func (s *scanner) parse(fsys fs.FS, names []string) ([]*sourceFile, error) {
	files, errs := make([]*sourceFile, len(names)), make([]error, len(names))
	var parsers sync.WaitGroup
	next := make(chan int)
	for range runtime.GOMAXPROCS(0) {
		parsers.Go(func() {
			for i := range next {
				files[i], errs[i] = s.parseFile(fsys, names[i])
			}
		})
	}
	for i := range names {
		next <- i
	}
	close(next)
	parsers.Wait()
	return files, errors.Join(errs...)
}

func (s *scanner) parseFile(fsys fs.FS, name string) (*sourceFile, error) {
	text, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, err
	}
	syntax, err := parser.ParseFile(s.fset, name, text, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	f := &sourceFile{path: name, syntax: syntax, generated: ast.IsGenerated(syntax), imports: map[string]string{}}
	for _, imported := range syntax.Imports {
		from, err := strconv.Unquote(imported.Path.Value)
		if err != nil {
			return nil, fmt.Errorf("%s: the import %s: %w", name, imported.Path.Value, err)
		}
		dir, own := strings.CutPrefix(from, s.module+"/")
		if !own {
			continue
		}
		as := path.Base(dir)
		if imported.Name != nil {
			as = imported.Name.Name
		}
		f.imports[as] = dir
	}
	return f, nil
}

func (f *sourceFile) test() bool { return strings.HasSuffix(f.path, "_test.go") }

// each calls do with every constant that decl gives a value, and its value.
func each(decl ast.Node, do func(name *ast.Ident, value ast.Expr)) {
	group, ok := decl.(*ast.GenDecl)
	if !ok || group.Tok != token.CONST {
		return
	}
	for _, spec := range group.Specs {
		values, ok := spec.(*ast.ValueSpec)
		if !ok {
			continue
		}
		for i, value := range values.Values {
			if i < len(values.Names) {
				do(values.Names[i], value)
			}
		}
	}
}

func (s *scanner) declare(f *sourceFile) {
	dir := path.Dir(f.path)
	if s.constants[dir] == nil {
		s.constants[dir] = map[string]constant{}
	}
	for _, decl := range f.syntax.Decls {
		each(decl, func(name *ast.Ident, value ast.Expr) { s.constants[dir][name.Name] = constant{expr: value, file: f} })
	}
}

// read notes what f spells. A generated file spells nothing by hand, but the
// constants it exports are there to import.
func (s *scanner) read(f *sourceFile) {
	exported := map[*ast.Ident]bool{}
	for _, decl := range f.syntax.Decls {
		each(decl, func(name *ast.Ident, _ ast.Expr) {
			exported[name] = name.IsExported() && !f.test() && f.syntax.Name.Name != "main"
		})
	}
	declared := map[ast.Expr]bool{}
	ast.Inspect(f.syntax, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.ImportSpec:
			return false
		case *ast.Field:
			if n.Tag != nil {
				declared[n.Tag] = true
			}
		case *ast.GenDecl:
			each(n, func(name *ast.Ident, value ast.Expr) {
				declared[value] = true
				if f.generated && !exported[name] || !spells(value) {
					return
				}
				if text, ok := s.value(f, value, nil); ok {
					s.note(f, text, spelling{at: s.at(value), constant: name.Name, importable: exported[name]})
				}
			})
		case *ast.BasicLit:
			if n.Kind != token.STRING || declared[n] || f.generated {
				return true
			}
			if text, err := strconv.Unquote(n.Value); err == nil {
				s.note(f, text, spelling{at: s.at(n)})
			}
		}
		return true
	})
}

func (s *scanner) at(n ast.Node) position {
	at := s.fset.Position(n.Pos())
	return position{file: at.Filename, line: at.Line}
}

func (s *scanner) note(f *sourceFile, text string, at spelling) {
	at.test = f.test()
	if !utf8.ValidString(text) {
		text = strconv.Quote(text) // as the lists, which are JSON, can hold it
	}
	s.found[text] = append(s.found[text], at)
}

// spells reports whether a constant's value is written out in part at least,
// not another constant's under a second name.
func spells(value ast.Expr) bool {
	written := false
	ast.Inspect(value, func(n ast.Node) bool {
		lit, ok := n.(*ast.BasicLit)
		written = written || ok && lit.Kind == token.STRING
		return !written
	})
	return written
}

// value is the string that expr, a constant expression of f, comes to; pending
// is the constants that it is worked out for.
func (s *scanner) value(f *sourceFile, expr ast.Expr, pending []ast.Expr) (string, bool) {
	if slices.Contains(pending, expr) {
		return "", false
	}
	pending = append(pending, expr)
	named := func(dir, name string) (string, bool) {
		c, ok := s.constants[dir][name]
		if !ok {
			return "", false
		}
		return s.value(c.file, c.expr, pending)
	}
	switch e := expr.(type) {
	case *ast.BasicLit:
		text, err := strconv.Unquote(e.Value)
		return text, err == nil && e.Kind == token.STRING
	case *ast.ParenExpr:
		return s.value(f, e.X, pending)
	case *ast.BinaryExpr:
		left, ok := s.value(f, e.X, pending)
		right, also := s.value(f, e.Y, pending)
		return left + right, ok && also && e.Op == token.ADD
	case *ast.Ident:
		return named(path.Dir(f.path), e.Name)
	case *ast.SelectorExpr:
		pkg, ok := e.X.(*ast.Ident)
		if !ok {
			return "", false
		}
		dir, own := f.imports[pkg.Name]
		if !own {
			return "", false
		}
		return named(dir, e.Sel.Name)
	case *ast.CallExpr:
		if to, ok := e.Fun.(*ast.Ident); ok && to.Name == "len" || len(e.Args) != 1 {
			return "", false
		}
		return s.value(f, e.Args[0], pending)
	default:
		return "", false
	}
}
