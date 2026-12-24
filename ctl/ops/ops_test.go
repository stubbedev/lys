package ops

import (
	"encoding/json/v2"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/identity"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/testbuild"
)

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

func TestEveryNounIsDeclaredInFull(t *testing.T) {
	// What an output or a sound device is called elsewhere, and never here.
	otherWords := regexp.MustCompile(`(?i)\b(monitor|display|sink|source)s?\b`)
	word := regexp.MustCompile(`^[a-z]+(-[a-z]+)*$`)
	summary := func(where, text string) {
		if text == "" || strings.HasSuffix(text, ".") || strings.Contains(text, "\n") {
			t.Errorf("%s: the summary %q is not one line without a full stop", where, text)
		}
	}
	name := func(where, name string, taken *[]string) {
		if !word.MatchString(name) || slices.Contains(*taken, name) {
			t.Errorf("%s: the name %q is taken, or not lowercase words", where, name)
		}
		*taken = append(*taken, name)
	}
	var nouns []string
	for _, noun := range Nouns(dial.New()) {
		name(identity.Name, noun.Name, &nouns)
		summary(noun.Name, noun.Summary)
		var verbs []string
		for _, operation := range noun.Operations() {
			where := strings.Join(operation.Path(), " ")
			name(noun.Name, operation.Verb, &verbs)
			summary(where, operation.Summary)
			if operation.Effect == 0 {
				t.Errorf("%s: has no effect", where)
			}
			call := operation.Call()
			if _, err := json.Marshal(call.Schema()); err != nil {
				t.Errorf("%s: the schema: %v", where, err)
			}
			params := []string{"json", "help", "yes"}
			letters := []string{"h", "y"}
			texts := []string{operation.Summary, operation.Help}
			optional := false
			for i := range call.Params {
				p := &call.Params[i]
				name(where, p.Name, &params)
				summary(where+" "+p.Label(), p.Help)
				texts = append(texts, p.Name, p.Help)
				if p.Shorthand != "" {
					name(where, p.Shorthand, &letters)
				}
				if p.Positional {
					if p.Required && optional || p.Repeats && i+1 < len(call.Params) && call.Params[i+1].Positional {
						t.Errorf("%s: no command line can tell %s from the argument beside it", where, p.Label())
					}
					optional = !p.Required
				}
			}
			for _, text := range texts {
				if other := otherWords.FindString(text); other != "" {
					t.Errorf("%s: %q says %q", where, text, other)
				}
			}
		}
	}
}

func TestAnAreaIsNamed(t *testing.T) {
	for _, area := range op.Areas() {
		if area.String() == "" {
			t.Errorf("area %d has no name", area)
		}
	}
}

// TestAnOperationTellsWhichFilesItChanges holds every operation that takes a
// file and does more than to read to telling which files it changes: what
// guards a file, as the MCP server does with its policy, goes by that.
func TestAnOperationTellsWhichFilesItChanges(t *testing.T) {
	left := map[string]string{
		"app start":          "hands the file to the app",
		"file open":          "hands the file to its app",
		"file reveal":        "shows the file",
		"icon export":        "writes images named after their icons and nothing else",
		"icon import":        "reads the images",
		"login apply-config": "reads the file; what it changes belongs to the system",
		"mail compose":       "attaches the file",
		"mail save-draft":    "attaches the file",
		"mail send":          "attaches the file",
		"mail send-forward":  "attaches the file",
		"mail send-reply":    "attaches the file",
		"portal show-dialog": "shows the image",
		"wallpaper cycle":    "shows the images",
		"wallpaper set":      "shows the image",
		"wm upgrade":         "runs the program",
	}
	for _, noun := range Nouns(dial.New()) {
		for _, operation := range noun.Operations() {
			where := strings.Join(operation.Path(), " ")
			changes := operation.Effect != op.Read && slices.ContainsFunc(operation.Call().Params, func(p op.Param) bool { return p.Files })
			_, excused := left[where]
			delete(left, where)
			switch {
			case changes && !operation.ChangesFiles && !excused:
				t.Errorf("%s takes a file and does not tell whether it changes it", where)
			case excused && (operation.ChangesFiles || !changes):
				t.Errorf("%s needs no excuse", where)
			}
		}
	}
	for where := range left {
		t.Errorf("%s is no operation", where)
	}
}
