// Package schemadoc extracts the config schema descriptions from the
// config package's doc comments: a type's description is its doc after
// the first paragraph (the Go sentence naming the type, which revive
// requires), a field's is its whole doc, and an enum variant's is its
// constant's doc. The text is kept verbatim (markdown), one leading
// space stripped per line.
//
// Generate renders the result as schemadoc_gen.go; `go generate
// ./config` writes it and config's tests fail when it is stale.
package schemadoc

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/build"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// OutputName is the generated file's name inside the package dir.
const OutputName = "schemadoc_gen.go"

// enumHomes are the packages whose enumerations the config package has
// fields of, seen from its directory.
var enumHomes = []string{"../service/wallpaper/wallpapermode"}

// Extract reads every non-test Go file of the package in dir, and of the
// packages its enumerations come from, and returns the description map:
// "Type" for types, "Type.Field" for struct fields, "Type=value" for
// string enum constants.
func Extract(dir string) (map[string]string, error) {
	docs := map[string]string{}
	if err := extractPackage(dir, docs); err != nil {
		return nil, err
	}
	for _, home := range enumHomes {
		if err := extractPackage(filepath.Join(dir, home), docs); err != nil {
			return nil, err
		}
	}
	return docs, nil
}

func extractPackage(dir string, docs map[string]string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	fset := token.NewFileSet()
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") || name == OutputName {
			continue
		}
		file, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, parser.ParseComments)
		if err != nil {
			return err
		}
		for _, decl := range file.Decls {
			gd, ok := decl.(*ast.GenDecl)
			if !ok {
				continue
			}
			switch gd.Tok {
			case token.TYPE:
				extractTypes(gd, docs)
			case token.CONST:
				if err := extractConsts(gd, dir, file.Imports, docs); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func extractTypes(gd *ast.GenDecl, docs map[string]string) {
	for _, spec := range gd.Specs {
		ts, ok := spec.(*ast.TypeSpec)
		if !ok {
			continue
		}
		doc := ts.Doc
		if doc == nil && len(gd.Specs) == 1 {
			doc = gd.Doc
		}
		if text := typeDescription(ts.Name.Name, commentText(doc)); text != "" {
			docs[ts.Name.Name] = text
		}
		st, ok := ts.Type.(*ast.StructType)
		if !ok {
			continue
		}
		for _, field := range st.Fields.List {
			text := commentText(field.Doc)
			if text == "" {
				continue
			}
			for _, n := range field.Names {
				docs[ts.Name.Name+"."+n.Name] = text
			}
			if ident, ok := field.Type.(*ast.Ident); ok && len(field.Names) == 0 {
				// An embedded field is named after its type.
				docs[ts.Name.Name+"."+ident.Name] = text
			}
		}
	}
}

// extractConsts records the enum constants gd declares in a file of the
// package in dir with imports.
func extractConsts(gd *ast.GenDecl, dir string, imports []*ast.ImportSpec, docs map[string]string) error {
	for _, spec := range gd.Specs {
		vs, ok := spec.(*ast.ValueSpec)
		if !ok {
			continue
		}
		ident, ok := vs.Type.(*ast.Ident)
		if !ok || len(vs.Values) != 1 || vs.Doc == nil {
			continue
		}
		literal := converted(vs.Values[0])
		if sel, ok := literal.(*ast.SelectorExpr); ok {
			var err error
			if literal, err = importedConst(sel, dir, imports); err != nil {
				return fmt.Errorf("the value of %s: %w", vs.Names[0].Name, err)
			}
		}
		lit, ok := literal.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			continue
		}
		value, err := strconv.Unquote(lit.Value)
		if err != nil {
			continue
		}
		if text := commentText(vs.Doc); text != "" {
			docs[ident.Name+"="+value] = text
		}
	}
	return nil
}

// converted is the operand of value if that converts one, else value.
func converted(value ast.Expr) ast.Expr {
	if call, ok := value.(*ast.CallExpr); ok && len(call.Args) == 1 {
		return call.Args[0]
	}
	return value
}

// importedConst is what the constant sel names is declared as, in one of
// imports.
func importedConst(sel *ast.SelectorExpr, dir string, imports []*ast.ImportSpec) (ast.Expr, error) {
	pkg, ok := sel.X.(*ast.Ident)
	if !ok {
		return nil, fmt.Errorf("%s is no constant of a package", sel.Sel.Name)
	}
	for _, spec := range imports {
		importPath, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			return nil, err
		}
		name := path.Base(importPath)
		if spec.Name != nil {
			name = spec.Name.Name
		}
		if name != pkg.Name {
			continue
		}
		home, err := build.Import(importPath, dir, 0)
		if err != nil {
			return nil, err
		}
		for _, file := range home.GoFiles {
			parsed, err := parser.ParseFile(token.NewFileSet(), filepath.Join(home.Dir, file), nil, 0)
			if err != nil {
				return nil, err
			}
			if value := constIn(parsed, sel.Sel.Name); value != nil {
				return value, nil
			}
		}
	}
	return nil, fmt.Errorf("no import declares the constant %s.%s", pkg.Name, sel.Sel.Name)
}

func constIn(file *ast.File, name string) ast.Expr {
	for _, decl := range file.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.CONST {
			continue
		}
		for _, spec := range gd.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			if i := slices.IndexFunc(vs.Names, func(n *ast.Ident) bool { return n.Name == name }); i >= 0 && i < len(vs.Values) {
				return vs.Values[i]
			}
		}
	}
	return nil
}

// commentText returns a comment group's lines verbatim, "//" and one
// following space removed, surrounding blank lines trimmed.
func commentText(g *ast.CommentGroup) string {
	if g == nil {
		return ""
	}
	lines := make([]string, 0, len(g.List))
	for _, c := range g.List {
		text := c.Text
		if !strings.HasPrefix(text, "//") {
			continue
		}
		text = strings.TrimPrefix(text, "//")
		text = strings.TrimPrefix(text, " ")
		if strings.HasPrefix(text, "nolint") || strings.HasPrefix(text, "go:") {
			continue
		}
		lines = append(lines, text)
	}
	return strings.Trim(strings.Join(lines, "\n"), "\n")
}

// typeDescription drops the Go-convention first paragraph ("Name is
// ...") and returns the rest.
func typeDescription(name, doc string) string {
	first, rest, _ := strings.Cut(doc, "\n\n")
	if strings.HasPrefix(first, name+" ") {
		return strings.Trim(rest, "\n")
	}
	return doc
}

// Generate renders the description map as the package's generated
// Go file.
func Generate(dir, pkg string) ([]byte, error) {
	docs, err := Extract(dir)
	if err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(docs))
	for k := range docs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b bytes.Buffer
	b.WriteString("// Code generated by go generate (config/internal/schemadoc); DO NOT EDIT.\n\n")
	fmt.Fprintf(&b, "package %s\n\n", pkg)
	b.WriteString("// schemaDocs holds the schema descriptions extracted from the doc\n// comments, sorted by key: \"Type\", \"Type.Field\" or \"Type=variant\".\n")
	b.WriteString("var schemaDocs = [...]schemaDocEntry{\n")
	for _, k := range keys {
		fmt.Fprintf(&b, "\t{%s, %s},\n", strconv.Quote(k), strconv.Quote(docs[k]))
	}
	b.WriteString("}\n")
	return format.Source(b.Bytes())
}
