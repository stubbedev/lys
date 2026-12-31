package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var testPackages = []struct{ path, src string }{
	{path: "example.com/units", src: "package units\n\ntype Meter float64\n"},
	{path: "example.com/geo", src: "package geo\n\nimport \"example.com/units\"\n\ntype Point struct{ X, Y units.Meter }\n"},
}

type testImporter map[string]*types.Package

func (imp testImporter) Import(path string) (*types.Package, error) {
	if pkg, ok := imp[path]; ok {
		return pkg, nil
	}
	return nil, fmt.Errorf("no test package %s", path)
}

func newTestImporter(t *testing.T, fset *token.FileSet) testImporter {
	t.Helper()
	imp := testImporter{}
	for _, p := range testPackages {
		f, err := parser.ParseFile(fset, p.path+".go", p.src, 0)
		if err != nil {
			t.Fatal(err)
		}
		pkg, err := (&types.Config{Importer: imp}).Check(p.path, fset, []*ast.File{f}, nil)
		if err != nil {
			t.Fatal(err)
		}
		imp[p.path] = pkg
	}
	return imp
}

func fixSource(t *testing.T, src string) (fixed, error) {
	t.Helper()
	fset := token.NewFileSet()
	syntax, err := parser.ParseFile(fset, "p.go", src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("parse:\n%s\n%v", src, err)
	}
	info := &types.Info{
		Types: make(map[ast.Expr]types.TypeAndValue),
		Defs:  make(map[*ast.Ident]types.Object),
		Uses:  make(map[*ast.Ident]types.Object),
	}
	conf := types.Config{Importer: newTestImporter(t, fset), Sizes: types.SizesFor("gc", string(targetArch))}
	pkg, err := conf.Check("example.com/p", fset, []*ast.File{syntax}, info)
	if err != nil {
		t.Fatalf("type-check:\n%s\n%v", src, err)
	}
	files, err := fixPackage(checkedPackage{fset: fset, types: pkg, info: info, files: []sourceFile{{path: "p.go", src: []byte(src), ast: syntax}}})
	if err != nil || len(files) == 0 {
		return fixed{src: []byte(src)}, err
	}
	return files[0].fixed, nil
}

func TestFixRoundsProductsThatReachAnAdditionOrSubtraction(t *testing.T) {
	cases := []struct {
		name, in, out string
	}{
		{
			name: "direct operand",
			in:   "func f(a, b, c float64) float64 { return a*b + c }",
			out:  "func f(a, b, c float64) float64 { return float64(a*b) + c }",
		},
		{
			name: "both operands of a subtraction",
			in:   "func f(a, b, c, d float64) float64 { return a*b - c*d }",
			out:  "func f(a, b, c, d float64) float64 { return float64(a*b) - float64(c*d) }",
		},
		{
			name: "nested product",
			in:   "func f(a, b, c, d float64) float64 { return a*b*c + d }",
			out:  "func f(a, b, c, d float64) float64 { return float64(a*b*c) + d }",
		},
		{
			name: "product inside a product's operand",
			in:   "func f(a, b, c, d float64) float64 { return (a*b + c) * d }",
			out:  "func f(a, b, c, d float64) float64 { return (float64(a*b) + c) * d }",
		},
		{
			name: "float32",
			in:   "func f(a, b, c float32) float32 { return c - a*b }",
			out:  "func f(a, b, c float32) float32 { return c - float32(a*b) }",
		},
		{
			name: "compound addition",
			in:   "func f(a, b float64) float64 {\n\tvar s float64\n\ts += a * b\n\treturn s\n}",
			out:  "func f(a, b float64) float64 {\n\tvar s float64\n\ts += float64(a * b)\n\treturn s\n}",
		},
		{
			name: "compound subtraction",
			in:   "func f(a, b, s float64) float64 {\n\ts -= a / 4\n\treturn s\n}",
			out:  "func f(a, b, s float64) float64 {\n\ts -= float64(a / 4)\n\treturn s\n}",
		},
		{
			name: "division by a power of two",
			in:   "func f(a, c float64) float64 { return a/2 + c/0.25 + 1 }",
			out:  "func f(a, c float64) float64 { return float64(a/2) + float64(c/0.25) + 1 }",
		},
		{
			name: "negated product",
			in:   "func f(a, b, c float64) float64 { return -(a * b) + c }",
			out:  "func f(a, b, c float64) float64 { return -float64(a*b) + c }",
		},
		{
			name: "product of a negation",
			in:   "func f(a, b, c float64) float64 { return -a*b + c }",
			out:  "func f(a, b, c float64) float64 { return float64(-a*b) + c }",
		},
		{
			name: "local assigned a product",
			in:   "func f(a, b, c float64) float64 {\n\tp := a * b\n\treturn p + c\n}",
			out:  "func f(a, b, c float64) float64 {\n\tp := float64(a * b)\n\treturn p + c\n}",
		},
		{
			name: "local declared with a product",
			in:   "func f(a, b, c float64) float64 {\n\tvar p = a * b\n\treturn c - p\n}",
			out:  "func f(a, b, c float64) float64 {\n\tvar p = float64(a * b)\n\treturn c - p\n}",
		},
		{
			name: "local copied before it is added",
			in:   "func f(a, b, c float64) float64 {\n\tp := a * b\n\tq := -p\n\treturn q + c\n}",
			out:  "func f(a, b, c float64) float64 {\n\tp := float64(a * b)\n\tq := -p\n\treturn q + c\n}",
		},
		{
			name: "local added through a compound addition",
			in:   "func f(a, b, c float64) float64 {\n\tp := a * b\n\tp += c\n\treturn p\n}",
			out:  "func f(a, b, c float64) float64 {\n\tp := float64(a * b)\n\tp += c\n\treturn p\n}",
		},
		{
			name: "local incremented",
			in:   "func f(a, b float64) float64 {\n\tp := a * b\n\tp++\n\treturn p\n}",
			out:  "func f(a, b float64) float64 {\n\tp := float64(a * b)\n\tp++\n\treturn p\n}",
		},
		{
			name: "local assigned in a branch the other side of which returns",
			in:   "func f(a, b, c float64) float64 {\n\tvar p float64\n\tif c > 0 {\n\t\tp = a * b\n\t} else {\n\t\treturn 0\n\t}\n\treturn p + c\n}",
			out:  "func f(a, b, c float64) float64 {\n\tvar p float64\n\tif c > 0 {\n\t\tp = float64(a * b)\n\t} else {\n\t\treturn 0\n\t}\n\treturn p + c\n}",
		},
		{
			name: "local assigned and added in one loop iteration",
			in:   "func f(xs []float64, c float64) (s float64) {\n\tfor _, x := range xs {\n\t\tp := x * c\n\t\ts = p + s\n\t}\n\treturn s\n}",
			out:  "func f(xs []float64, c float64) (s float64) {\n\tfor _, x := range xs {\n\t\tp := float64(x * c)\n\t\ts = p + s\n\t}\n\treturn s\n}",
		},
		{
			name: "compound product of a local later added",
			in:   "func f(a, b, c float64) float64 {\n\tt := a\n\tt *= b\n\treturn t + c\n}",
			out:  "func f(a, b, c float64) float64 {\n\tt := a\n\tt = float64(t * b)\n\treturn t + c\n}",
		},
		{
			name: "compound product by a sum",
			in:   "func f(a, b, c float64) float64 {\n\tt := a\n\tt *= b + c\n\treturn t - 1\n}",
			out:  "func f(a, b, c float64) float64 {\n\tt := a\n\tt = float64(t * (b + c))\n\treturn t - 1\n}",
		},
		{
			name: "local added in a closure",
			in:   "func f(a, b, c float64) float64 {\n\tp := a * b\n\tadd := func(x float64) float64 { return p + x }\n\treturn add(c)\n}",
			out:  "func f(a, b, c float64) float64 {\n\tp := float64(a * b)\n\tadd := func(x float64) float64 { return p + x }\n\treturn add(c)\n}",
		},
		{
			name: "product a function returns",
			in:   "func sq(x float64) float64 { return x * x }\n\nfunc f(a, c float64) float64 { return sq(a) + c }",
			out:  "func sq(x float64) float64 { return float64(x * x) }\n\nfunc f(a, c float64) float64 { return sq(a) + c }",
		},
		{
			name: "product a method returns through a local",
			in:   "type v struct{ x float64 }\n\nfunc (p v) sq() float64 {\n\ts := p.x * p.x\n\treturn s\n}\n\nfunc f(p v, c float64) float64 { return c - p.sq() }",
			out:  "type v struct{ x float64 }\n\nfunc (p v) sq() float64 {\n\ts := float64(p.x * p.x)\n\treturn s\n}\n\nfunc f(p v, c float64) float64 { return c - p.sq() }",
		},
		{
			name: "product a closure returns",
			in:   "func f(a, b, c float64) float64 {\n\tmul := func(x, y float64) float64 { return x * y }\n\treturn mul(a, b) - c\n}",
			out:  "func f(a, b, c float64) float64 {\n\tmul := func(x, y float64) float64 { return float64(x * y) }\n\treturn mul(a, b) - c\n}",
		},
		{
			name: "product doubled, which the compiler adds to itself",
			in:   "func f(a, b float64) float64 { return a * b * 2 }",
			out:  "func f(a, b float64) float64 { return float64(a*b) * 2 }",
		},
		{
			name: "local doubled",
			in:   "func f(a, b float64) float64 {\n\tp := a * b\n\treturn 2 * p\n}",
			out:  "func f(a, b float64) float64 {\n\tp := float64(a * b)\n\treturn 2 * p\n}",
		},
		{
			name: "named type",
			in:   "type unit float64\n\nfunc f(a, b, c unit) unit { return a*b + c }",
			out:  "type unit float64\n\nfunc f(a, b, c unit) unit { return unit(a*b) + c }",
		},
		{
			name: "imported named type",
			in:   "import \"example.com/units\"\n\nfunc f(a, b, c units.Meter) units.Meter { return a*b + c }",
			out:  "import \"example.com/units\"\n\nfunc f(a, b, c units.Meter) units.Meter { return units.Meter(a*b) + c }",
		},
		{
			name: "imported named type under another name",
			in:   "import u \"example.com/units\"\n\nfunc f(a, b, c u.Meter) u.Meter { return a*b + c }",
			out:  "import u \"example.com/units\"\n\nfunc f(a, b, c u.Meter) u.Meter { return u.Meter(a*b) + c }",
		},
		{
			name: "alias of float64",
			in:   "type real = float64\n\nfunc f(a, b, c real) real { return a*b + c }",
			out:  "type real = float64\n\nfunc f(a, b, c real) real { return float64(a*b) + c }",
		},
		{
			name: "type parameter",
			in:   "func f[F float32 | float64](a, b, c F) F { return a*b + c }",
			out:  "func f[F float32 | float64](a, b, c F) F { return F(a*b) + c }",
		},
		{
			name: "comments kept",
			in:   "func f(a, b, c float64) float64 {\n\t// the sum\n\treturn a*b + /* c */ c // done\n}",
			out:  "func f(a, b, c float64) float64 {\n\t// the sum\n\treturn float64(a*b) + /* c */ c // done\n}",
		},
		{
			name: "package-level initializer",
			in:   "var a, b = 1.5, 2.5\n\nvar c = a*b + 1",
			out:  "var a, b = 1.5, 2.5\n\nvar c = float64(a*b) + 1",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := fixSource(t, "package p\n\n"+tc.in+"\n")
			if err != nil {
				t.Fatal(err)
			}
			want := "package p\n\n" + tc.out + "\n"
			if string(got.src) != want {
				t.Fatalf("fixed\n%s\nas\n%s\nwant\n%s", tc.in, got.src, want)
			}
			again, err := fixSource(t, string(got.src))
			if err != nil {
				t.Fatal(err)
			}
			if len(again.sites) != 0 {
				t.Fatalf("a second pass over\n%s\nrounds %v again", got.src, again.sites)
			}
		})
	}
}

func TestFixLeavesWhatCannotFuseAlone(t *testing.T) {
	cases := []struct {
		name, src string
	}{
		{name: "rounded already", src: "func f(a, b, c float64) float64 { return float64(a*b) + c }"},
		{name: "converted from another float type", src: "func f(a, b float32, c float64) float64 { return float64(a*b) + c }"},
		{name: "integers", src: "func f(a, b, c int) int { return a*b + c }"},
		{name: "complex numbers", src: "func f(a, b, c complex128) complex128 { return a*b + c }"},
		{name: "constant expression", src: "const k = 0.5\n\nfunc f(c float64) float64 { return c + k*3 + 3.14159/4 }"},
		{name: "sum doubled", src: "func f(a, b float64) float64 { return (a + b) * 2 }"},
		{name: "product by a constant the compiler folds", src: "func f(a, c float64) float64 { return a*2 + a*1 + a*-1 + c }"},
		{name: "division by a constant not a power of two", src: "func f(a, c float64) float64 { return a/3 + a/0.5 + a/1 + c }"},
		{name: "division by a variable", src: "func f(a, b, c float64) float64 { return a/b + c }"},
		{name: "product not added", src: "func f(a, b float64) float64 { return a * b }"},
		{name: "product compared", src: "func f(a, b, c float64) bool { return a*b < c }"},
		{name: "product passed on", src: "func g(float64) float64 { return 0 }\n\nfunc f(a, b, c float64) float64 { return g(a*b) + c }"},
		{name: "local reassigned before the addition", src: "func f(a, b, c float64) float64 {\n\tp := a * b\n\tp = c\n\treturn p + c\n}"},
		{name: "local from two branches", src: "func f(a, b, c float64) float64 {\n\tp := a * b\n\tif c > 0 {\n\t\tp = c\n\t}\n\treturn p + c\n}"},
		{name: "local assigned in the loop it is added in", src: "func f(xs []float64, c float64) (s float64) {\n\tm := c * c\n\tfor _, x := range xs {\n\t\ts = s + m\n\t\tm = x * c\n\t}\n\treturn s\n}"},
		{name: "local multiplied in the loop it is added after", src: "func f(n int, a, c float64) float64 {\n\tt := a\n\tfor range n {\n\t\tt *= c\n\t}\n\treturn t + c\n}"},
		{name: "product a function returns from one of two returns", src: "func g(a, b float64) float64 {\n\tif a == 0 {\n\t\treturn a * b\n\t}\n\treturn 0\n}\n\nfunc f(a, b, c float64) float64 { return g(a, b) + c }"},
		{name: "result of a function returning a product, multiplied", src: "func sq(x float64) float64 { return x * x }\n\nfunc f(a, c float64) float64 { return sq(a) * c }"},
		{name: "local added in a closure after it is reassigned", src: "func f(a, b, c float64) func() float64 {\n\tp := a * b\n\tp = c\n\treturn func() float64 { return p + c }\n}"},
		{name: "local a closure assigns", src: "func f(a, b, c float64) float64 {\n\tp := a * b\n\tfunc() { p = c }()\n\treturn p + c\n}"},
		{name: "local whose address is taken", src: "func g(*float64) {}\n\nfunc f(a, b, c float64) float64 {\n\tp := a * b\n\tg(&p)\n\treturn p + c\n}"},
		{name: "local from every case of a switch", src: "func f(a, b, c float64, k int) float64 {\n\tvar p float64\n\tswitch k {\n\tcase 0:\n\t\tp = a * b\n\tdefault:\n\t\tp = a * c\n\t}\n\treturn p + c\n}"},
		{name: "local from a switch case that breaks", src: "func f(a, b, c float64, k int) float64 {\n\tp := c\n\tswitch k {\n\tcase 0:\n\t\tif a > 0 {\n\t\t\tbreak\n\t\t}\n\t\tp = a * b\n\tdefault:\n\t\treturn 0\n\t}\n\treturn p + c\n}"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := "package p\n\n" + tc.src + "\n"
			got, err := fixSource(t, src)
			if err != nil {
				t.Fatal(err)
			}
			if len(got.sites) != 0 {
				t.Fatalf("rounded %v in\n%s", got.sites, src)
			}
		})
	}
}

func TestFixRefusesATypeItCannotName(t *testing.T) {
	cases := []struct {
		name, src, err string
	}{
		{
			name: "shadowed float64",
			src:  "func f(a, b, c float64) float64 {\n\tfloat64 := 0\n\t_ = float64\n\treturn a*b + c\n}",
			err:  "float64 is shadowed",
		},
		{
			name: "shadowed named type",
			src:  "type unit float64\n\nfunc f(a, b, c unit) unit {\n\tunit := 0\n\t_ = unit\n\treturn a*b + c\n}",
			err:  "the type unit is shadowed",
		},
		{
			name: "type of a package the file does not import",
			src:  "import \"example.com/geo\"\n\nfunc f(p geo.Point) { _ = p.X*p.Y + p.X }",
			err:  "example.com/units.Meter, which this file does not import",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := fixSource(t, "package p\n\n"+tc.src+"\n")
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Fatalf("got %v, want an error saying %q", err, tc.err)
			}
		})
	}
}

func TestRunRewritesThePackagesAndCheckNamesWhatItWould(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"go.mod":             "module example.com/m\n\ngo 1.25\n",
		"m.go":               "package m\n\nfunc F(a, b, c float64) float64 { return a*b + c }\n",
		"m_test.go":          "package m\n\nfunc g(a, b, c float64) float64 { return a*b + c }\n",
		"amd64/m_amd64.go":   "package amd64\n\nfunc F(a, b, c float64) float64 { return a*b + c }\n",
		"amd64/m_generic.go": "package amd64\n",
	}
	for name, data := range files {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(root)
	var out strings.Builder
	err := run([]string{"-check", "./..."}, &out)
	if err == nil || !strings.Contains(err.Error(), "1 float products") {
		t.Fatalf("check gave %v, want it to fail on one product", err)
	}
	if want := filepath.Join(root, "m.go") + ":3:42: round a*b as float64(...)\n"; out.String() != want {
		t.Fatalf("check printed %q, want %q", out.String(), want)
	}
	if err := run([]string{"./..."}, &out); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"m.go":             "package m\n\nfunc F(a, b, c float64) float64 { return float64(a*b) + c }\n",
		"m_test.go":        files["m_test.go"],
		"amd64/m_amd64.go": files["amd64/m_amd64.go"],
	}
	for name, data := range want {
		got, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != data {
			t.Fatalf("%s is\n%s\nwant\n%s", name, got, data)
		}
	}
	info, err := os.Stat(filepath.Join(root, "m.go"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o640 {
		t.Fatalf("m.go has the mode %v after the rewrite, want 0640", info.Mode().Perm())
	}
	if err := run([]string{"-check", "./..."}, &out); err != nil {
		t.Fatalf("check after the rewrite: %v", err)
	}
}
