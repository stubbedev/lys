package linetest

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/identity"
	"github.com/stubbedev/lys/ctl/ops"
)

var (
	fences = regexp.MustCompile("(?s)```.*?\n(.*?)```")
	spans  = regexp.MustCompile("`([^`]+)`")
)

// codeOf is the code of a page of the manual: its blocks, then the spans in
// its text.
func codeOf(page string) []string {
	var code []string
	for _, block := range fences.FindAllStringSubmatch(page, -1) {
		code = append(code, block[1])
	}
	for _, span := range spans.FindAllStringSubmatch(fences.ReplaceAllString(page, ""), -1) {
		code = append(code, strings.ReplaceAll(span[1], "\n", " "))
	}
	return code
}

func TestLysctlTakesEveryCommandOfItsGuide(t *testing.T) {
	const manual = "../../../docs/ctl"
	pages, err := filepath.Glob(filepath.Join(manual, "guide", "*.md"))
	if err != nil || len(pages) == 0 {
		t.Fatalf("the guide has the pages %q, %v", pages, err)
	}
	for _, page := range append(pages, filepath.Join(manual, "index.md")) {
		t.Run(filepath.Base(page), func(t *testing.T) {
			text, err := os.ReadFile(page)
			if err != nil {
				t.Fatal(err)
			}
			var lines []string
			for _, code := range codeOf(string(text)) {
				lines = append(lines, Lines(code)...)
			}
			Require(t, lines)
		})
	}
}

func TestLysctlTakesEveryExampleOfItsHelp(t *testing.T) {
	for _, noun := range ops.Nouns(dial.New()) {
		for _, operation := range noun.Operations() {
			command := identity.Name + " " + strings.Join(operation.Path(), " ")
			for _, example := range operation.Examples {
				Require(t, Lines(command+" "+example.Args))
			}
		}
	}
}

func TestLinesAreTheCommandsInCode(t *testing.T) {
	const page = "Run `lysctl audio\nstatus`, or:\n\n```sh\n" +
		"lysctl audio status --json | jq '.a; .b'\n" +
		"x=$(lysctl notification ask \"Now; or > never?\" --action yes=Yes) && lysctl session reboot --yes\n" +
		"lysctl wifi connect Home \\\n  --passphrase - < key\n" +
		"```\n\n```yaml\n  action: exec lysctl audio volume +5\n  flags: [locked]\n```\n"
	want := []string{
		"lysctl audio status --json",
		`lysctl notification ask "Now; or > never?" --action yes=Yes`,
		"lysctl session reboot --yes",
		"lysctl wifi connect Home    --passphrase -",
		"lysctl audio volume +5",
		"lysctl audio status",
	}
	var got []string
	for _, code := range codeOf(page) {
		got = append(got, Lines(code)...)
	}
	if !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}
