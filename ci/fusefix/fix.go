package main

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/format"
	"go/token"
	"go/types"
	"slices"
	"strconv"
	"strings"
)

type site struct {
	at   token.Position
	expr string
	conv string
}

func (s site) String() string {
	return fmt.Sprintf("%s: round %s as %s(...)", s.at, s.expr, s.conv)
}

type fixed struct {
	src   []byte
	sites []site
}

type span struct {
	start, end int
	skip       int
	prefix     string
	suffix     string
}

type fixedFile struct {
	file sourceFile
	fixed
}

func fixPackage(pkg checkedPackage) ([]fixedFile, error) {
	syntax := make([]*ast.File, len(pkg.files))
	for i, file := range pkg.files {
		syntax[i] = file.ast
	}
	found := analyze(pkg.info, syntax)
	var out []fixedFile
	for _, file := range pkg.files {
		in := func(n ast.Node) bool { return file.ast.FileStart <= n.Pos() && n.Pos() < file.ast.FileEnd }
		products := slices.DeleteFunc(slices.Clone(found.products), func(e ast.Expr) bool { return !in(e) })
		compounds := slices.DeleteFunc(slices.Clone(found.compounds), func(s *ast.AssignStmt) bool { return !in(s) })
		if len(products) == 0 && len(compounds) == 0 {
			continue
		}
		fixed, err := fixFile(pkg.fset, pkg.types, pkg.info, file, products, compounds)
		if err != nil {
			return nil, err
		}
		out = append(out, fixedFile{file: file, fixed: fixed})
	}
	return out, nil
}

func fixFile(fset *token.FileSet, pkg *types.Package, info *types.Info, file sourceFile, products []ast.Expr, compounds []*ast.AssignStmt) (fixed, error) {
	tf := fset.File(file.ast.Pos())
	offset := func(p token.Pos) int { return tf.Offset(p) }
	text := func(n ast.Node) string { return string(file.src[offset(n.Pos()):offset(n.End())]) }
	spans := make([]span, 0, len(products)+len(compounds))
	sites := make([]site, 0, cap(spans))
	for _, p := range products {
		conv, err := typeName(pkg, info, file.ast, p)
		if err != nil {
			return fixed{}, fmt.Errorf("%s: %w", fset.Position(p.Pos()), err)
		}
		if _, ok := p.(*ast.ParenExpr); ok {
			spans = append(spans, span{start: offset(p.Pos()), end: offset(p.Pos()), prefix: conv})
		} else {
			spans = append(spans, span{start: offset(p.Pos()), end: offset(p.End()), prefix: conv + "(", suffix: ")"})
		}
		sites = append(sites, site{at: fset.Position(p.Pos()), expr: text(ast.Unparen(p)), conv: conv})
	}
	for _, a := range compounds {
		conv, err := typeName(pkg, info, file.ast, a.Lhs[0])
		if err != nil {
			return fixed{}, fmt.Errorf("%s: %w", fset.Position(a.Pos()), err)
		}
		op := strings.TrimSuffix(a.Tok.String(), "=")
		prefix, suffix := "= "+conv+"("+text(a.Lhs[0])+" "+op+" ", ")"
		if _, ok := ast.Unparen(a.Rhs[0]).(*ast.BinaryExpr); ok {
			prefix, suffix = prefix+"(", ")"+suffix
		}
		spans = append(spans, span{start: offset(a.TokPos), end: offset(a.End()), skip: len(a.Tok.String()), prefix: prefix, suffix: suffix})
		sites = append(sites, site{at: fset.Position(a.Pos()), expr: text(a), conv: conv})
	}
	slices.SortFunc(sites, func(a, b site) int { return cmp.Compare(a.at.Offset, b.at.Offset) })
	edited := apply(file.src, spans)
	src, err := format.Source(edited)
	if err != nil {
		return fixed{}, fmt.Errorf("format %s after rounding its products: %w", file.path, err)
	}
	return fixed{src: src, sites: sites}, nil
}

func apply(src []byte, spans []span) []byte {
	type event struct {
		at    int
		close bool
		order int
		text  string
		skip  int
	}
	events := make([]event, 0, 2*len(spans))
	for _, s := range spans {
		events = append(events,
			event{at: s.start, order: -s.end, text: s.prefix, skip: s.skip},
			event{at: s.end, close: true, order: -s.start, text: s.suffix})
	}
	slices.SortStableFunc(events, func(a, b event) int {
		if c := cmp.Compare(a.at, b.at); c != 0 {
			return c
		}
		if a.close != b.close {
			if a.close {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.order, b.order)
	})
	var out strings.Builder
	out.Grow(len(src) + 16*len(events))
	last := 0
	for _, e := range events {
		out.Write(src[last:e.at])
		out.WriteString(e.text)
		last = e.at + e.skip
	}
	out.Write(src[last:])
	return []byte(out.String())
}

func typeName(pkg *types.Package, info *types.Info, file *ast.File, e ast.Expr) (string, error) {
	t := types.Unalias(info.TypeOf(e))
	scope := pkg.Scope().Innermost(e.Pos())
	if scope == nil {
		scope = pkg.Scope()
	}
	visible := func(name string, obj types.Object) bool {
		_, found := scope.LookupParent(name, e.Pos())
		return found == obj
	}
	switch t := t.(type) {
	case *types.Basic:
		obj := types.Universe.Lookup(t.Name())
		if !visible(t.Name(), obj) {
			return "", fmt.Errorf("%s is shadowed, so the product cannot be converted to it", t.Name())
		}
		return t.Name(), nil
	case *types.TypeParam:
		if !visible(t.Obj().Name(), t.Obj()) {
			return "", fmt.Errorf("the type parameter %s is not in scope", t.Obj().Name())
		}
		return t.Obj().Name(), nil
	case *types.Named:
		obj := t.Obj()
		if t.TypeArgs().Len() > 0 {
			return "", fmt.Errorf("the product is of the instantiated type %s, which fusefix does not name", t)
		}
		if obj.Pkg() == pkg {
			if !visible(obj.Name(), obj) {
				return "", fmt.Errorf("the type %s is shadowed, so the product cannot be converted to it", obj.Name())
			}
			return obj.Name(), nil
		}
		return importedName(scope, file, e.Pos(), obj)
	}
	return "", fmt.Errorf("the product is of the type %s, which fusefix does not name", t)
}

func importedName(scope *types.Scope, file *ast.File, pos token.Pos, obj *types.TypeName) (string, error) {
	for _, spec := range file.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil || path != obj.Pkg().Path() {
			continue
		}
		name := obj.Pkg().Name()
		if spec.Name != nil {
			name = spec.Name.Name
		}
		switch name {
		case "_":
			continue
		case ".":
			return obj.Name(), nil
		}
		if _, found := scope.LookupParent(name, pos); found != nil {
			if pn, ok := found.(*types.PkgName); ok && pn.Imported() == obj.Pkg() {
				return name + "." + obj.Name(), nil
			}
		}
		return "", fmt.Errorf("the package %s is shadowed, so the product cannot be converted to %s.%s", name, name, obj.Name())
	}
	return "", fmt.Errorf("the product is of the type %s.%s, which this file does not import", obj.Pkg().Path(), obj.Name())
}
