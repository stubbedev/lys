package locale

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/i18ntest"
	"github.com/stubbedev/lys/lib/testbuild"
)

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

func TestTheCataloguesAreComplete(t *testing.T) {
	i18ntest.CheckAssets(t, Assets(), "ctl-summary")
}

func german(t *testing.T) *i18n.Loader {
	t.Helper()
	l, err := i18n.Select(Assets(), []i18n.LangID{i18n.MustLangID("de")})
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestATextIsInTheLanguageOfItsLoader(t *testing.T) {
	de := german(t)
	for _, tc := range []struct {
		name          string
		text          Text
		english, want string
	}{
		{"a key", Key("ctl-yes"), "yes", "ja"},
		{"a message with arguments, without isolation marks", Say("ctl-error-missing", Str("name", "LEVEL")), "LEVEL is missing", "LEVEL fehlt"},
		{"a message said inside another", Say("ctl-error-nobody-to-ask", Said("question", Key("ctl-yes")), Str("flag", "--yes")), "yes There is nobody to ask; --yes says yes", "ja Niemand ist da, um zu antworten; --yes sagt Ja"},
		{"somebody else's words", Verbatim("Built-in Speakers"), "Built-in Speakers", "Built-in Speakers"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.text.In(English()); got != tc.english {
				t.Errorf("in English %q, want %q", got, tc.english)
			}
			if got := tc.text.In(de); got != tc.want {
				t.Errorf("in German %q, want %q", got, tc.want)
			}
		})
	}
	if got := In(nil, de); got != "" {
		t.Errorf("no text says %q", got)
	}
}

func TestAnErrorIsInEnglishAsAnErrorAndInAnyLanguageAsText(t *testing.T) {
	errCause := errors.New("org.freedesktop.DBus.Error.Failed: broken")
	de := german(t)
	err := Wrap(Fail("ctl-error-empty"), "ctl-error-read-answer")
	if got, want := err.Error(), "read the answer: it is empty"; got != want {
		t.Errorf("Error() is %q, want %q", got, want)
	}
	if got, want := ErrorIn(err, de), "die Antwort lesen: es ist leer"; got != want {
		t.Errorf("in German %q, want %q", got, want)
	}
	wrapped := Wrap(errCause, "ctl-error-read-answer")
	if !errors.Is(wrapped, errCause) {
		t.Error("a wrapped error is not its cause")
	}
	if got, want := ErrorIn(wrapped, de), "die Antwort lesen: "+errCause.Error(); got != want {
		t.Errorf("a cause that is no Text keeps its own words: %q, want %q", got, want)
	}
	if got := ErrorIn(errCause, de); got != errCause.Error() {
		t.Errorf("an error that is no Text says %q", got)
	}
}

func TestEveryKeyTheSourcesNameIsInTheCatalogue(t *testing.T) {
	keyLike := regexp.MustCompile(`^([a-z]+)(-[a-z0-9]+)+$`)
	// notKeys are the literals shaped as a key that name something else: the
	// dialogs lysctl portal shows.
	notKeys := []string{"app-chooser"}
	english, err := Assets().Source(i18n.Fallback.String())
	if err != nil {
		t.Fatal(err)
	}
	prefixes := map[string]bool{}
	for line := range strings.SplitSeq(english, "\n") {
		if m := keyLike.FindStringSubmatch(strings.TrimSpace(strings.SplitN(line, "=", 2)[0])); m != nil && strings.Contains(line, "=") {
			prefixes[m[1]] = true
		}
	}
	files := token.NewFileSet()
	named := 0
	seen := map[string]bool{}
	for _, root := range []string{"..", filepath.Join("..", "..", "mcp")} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			file, err := parser.ParseFile(files, path, nil, 0)
			if err != nil {
				return err
			}
			ast.Inspect(file, func(node ast.Node) bool {
				lit, ok := node.(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					return true
				}
				text, err := strconv.Unquote(lit.Value)
				m := keyLike.FindStringSubmatch(text)
				if err != nil || m == nil || !prefixes[m[1]] {
					return true
				}
				if slices.Contains(notKeys, text) {
					seen[text] = true
					return true
				}
				named++
				if !English().Has(text) {
					t.Errorf("%s: %s is no message of the catalogue", files.Position(lit.Pos()), text)
				}
				return true
			})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if named == 0 {
		t.Fatal("the sources name no key")
	}
	for _, text := range notKeys {
		if !seen[text] {
			t.Errorf("%s is listed as no key, but no source names it", text)
		}
	}
}

func TestNoErrorOfLysctlIsWrittenInEnglishLiterals(t *testing.T) {
	makers := map[string]bool{"fmt.Errorf": true, "errors.New": true}
	files := token.NewFileSet()
	read := 0
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() && path == filepath.Join("..", "reference") {
			return filepath.SkipDir
		}
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || strings.Contains(path, "test/") {
			return err
		}
		file, err := parser.ParseFile(files, path, nil, 0)
		if err != nil {
			return err
		}
		read++
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			if fn, ok := call.Fun.(*ast.Ident); ok && fn.Name == "panic" {
				return false
			}
			maker, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if from, ok := maker.X.(*ast.Ident); ok && makers[from.Name+"."+maker.Sel.Name] {
				t.Errorf("%s: %s.%s makes an error a person reads in English only; make it a message of the catalogue", files.Position(call.Pos()), from.Name, maker.Sel.Name)
			}
			return true
		})
		return nil
	})
	if err != nil || read == 0 {
		t.Fatalf("read %d files: %v", read, err)
	}
}
