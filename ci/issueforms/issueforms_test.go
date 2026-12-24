package main

import (
	"encoding/json"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"go.yaml.in/yaml/v3"

	"github.com/stubbedev/lys/ci/internal/manifest"
	"github.com/stubbedev/lys/lib/srcroot"
)

const (
	bugForm     = ".github/ISSUE_TEMPLATE/bug_report.yml"
	featureForm = ".github/ISSUE_TEMPLATE/feature_request.yml"
	labeler     = ".github/workflows/issue-labeler.yml"
)

func repositoryAreas(t *testing.T) []area {
	t.Helper()
	root, _, err := srcroot.Module(".")
	if err != nil {
		t.Fatal(err)
	}
	areas, err := loadAreas(os.DirFS(root))
	if err != nil {
		t.Fatal(err)
	}
	return areas
}

func mustRender(t *testing.T, areas []area) map[string][]byte {
	t.Helper()
	files, err := render(areas)
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func titles(areas []area) []string {
	names := make([]string, len(areas))
	for i, a := range areas {
		names[i] = a.Title
	}
	return names
}

func TestAFileThatDriftedOrIsMissingIsStale(t *testing.T) {
	files := mustRender(t, repositoryAreas(t))
	tree := fstest.MapFS{}
	for name, data := range files {
		tree[name] = &fstest.MapFile{Data: data}
	}
	if names := stale(tree, files); names != nil {
		t.Fatalf("the files just rendered are stale: %v", names)
	}
	tree[bugForm] = &fstest.MapFile{Data: []byte(strings.Replace(string(files[bugForm]), "Compositor (lys-wm)", "Compositor (lys-wn)", 1))}
	delete(tree, labeler)
	if names, want := stale(tree, files), []string{bugForm, labeler}; !slices.Equal(names, want) {
		t.Errorf("stale %v, want %v", names, want)
	}
}

type issueForm struct {
	Body []struct {
		Type       string `yaml:"type"`
		ID         string `yaml:"id"`
		Attributes struct {
			Options yaml.Node `yaml:"options"`
		} `yaml:"attributes"`
	} `yaml:"body"`
}

func TestEveryFormOffersEveryAreaInOrderThenNoArea(t *testing.T) {
	areas := repositoryAreas(t)
	files := mustRender(t, areas)
	want := append(titles(areas), unsureArea)
	for _, name := range []string{bugForm, featureForm} {
		var form issueForm
		if err := yaml.Unmarshal(files[name], &form); err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		var dropdowns int
		for _, field := range form.Body {
			if field.Type != "dropdown" {
				continue
			}
			dropdowns++
			var options []string
			if err := field.Attributes.Options.Decode(&options); err != nil {
				t.Fatalf("%s: dropdown %q: %v", name, field.ID, err)
			}
			if field.ID != "area" || !slices.Equal(options, want) {
				t.Errorf("%s: dropdown %q offers %q, want area offering %q", name, field.ID, options, want)
			}
		}
		if dropdowns != 1 {
			t.Errorf("%s has %d dropdowns, want the one of the areas", name, dropdowns)
		}
	}
}

type workflow struct {
	Jobs map[string]struct {
		Steps []struct {
			With map[string]string `yaml:"with"`
		} `yaml:"steps"`
	} `yaml:"jobs"`
}

func labelerScript(t *testing.T, data []byte) string {
	t.Helper()
	var wf workflow
	if err := yaml.Unmarshal(data, &wf); err != nil {
		t.Fatalf("parse %s: %v", labeler, err)
	}
	var scripts []string
	for _, job := range wf.Jobs {
		for _, step := range job.Steps {
			if script, ok := step.With["script"]; ok {
				scripts = append(scripts, script)
			}
		}
	}
	if len(scripts) != 1 {
		t.Fatalf("%s has %d scripts, want one", labeler, len(scripts))
	}
	return scripts[0]
}

func TestTheLabelerGivesEveryAreaItsLabelAndNoAreaNone(t *testing.T) {
	areas := repositoryAreas(t)
	script := labelerScript(t, mustRender(t, areas)[labeler])
	const opening, closing = "const map = ", "};"
	_, rest, ok := strings.Cut(script, opening)
	literal, _, closed := strings.Cut(rest, closing)
	if !ok || !closed {
		t.Fatalf("the labeler's script has no map:\n%s", script)
	}
	var got map[string]string
	if err := json.Unmarshal([]byte(literal+"}"), &got); err != nil {
		t.Fatalf("the labeler's map is no JSON object: %v\n%s", err, literal)
	}
	want := map[string]string{}
	for _, a := range areas {
		want[a.Title] = a.Label
	}
	if !maps.Equal(got, want) {
		t.Errorf("the labeler maps %v, want %v", got, want)
	}
	if _, ok := got[unsureArea]; ok {
		t.Errorf("the labeler gives %q a label", unsureArea)
	}
	if quoted, _ := quote(unsureArea); !strings.Contains(script, "area === "+quoted+") return;") {
		t.Errorf("the labeler does not pass over %q:\n%s", unsureArea, script)
	}
}

func validSource() source {
	return source{
		Components: map[string]component{
			"shell":      {Gates: []string{"vet"}},
			"lib":        {Gates: []string{"vet"}},
			"desktop":    {Gates: []string{"vet"}},
			"repository": {},
		},
		IssueAreas: []area{
			{Title: "Shell", Label: "component:shell", Components: []string{"shell"}},
			{Title: "Libraries", Label: "component:lib", Components: []string{"lib", "desktop"}},
			{Title: "Documentation", Label: "component:docs"},
		},
	}
}

func TestAreasThatPlaceEveryComponentWithGatesOnceAreValid(t *testing.T) {
	if err := validate(validSource()); err != nil {
		t.Errorf("validate: %v", err)
	}
}

func TestAreasThatContradictTheComponentsAreRefused(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*source)
		want   string
	}{
		{"none", func(s *source) { s.IssueAreas = nil }, "issue-areas is empty"},
		{"a gated component left out", func(s *source) { s.IssueAreas[1].Components = []string{"lib"} }, "the component desktop has gates and is in no issue area"},
		{"a component in two areas", func(s *source) { s.IssueAreas[2].Components = []string{"lib"} }, `the component lib is in the issue areas "Libraries" and "Documentation"`},
		{"an unknown component", func(s *source) { s.IssueAreas[2].Components = []string{"docs"} }, `the issue area "Documentation" names docs, which is no component`},
		{"a title twice", func(s *source) { s.IssueAreas[2].Title = "Shell" }, `the issue area "Shell" is listed twice`},
		{"a label twice", func(s *source) { s.IssueAreas[2].Label = "component:lib" }, "the label component:lib is given to two issue areas"},
		{"no title", func(s *source) { s.IssueAreas[2].Title = "" }, `the issue area labelled "component:docs" has no title`},
		{"no label", func(s *source) { s.IssueAreas[2].Label = "" }, `the issue area "Documentation" has no label`},
		{"a label of another kind", func(s *source) { s.IssueAreas[2].Label = "documentation" }, `the label documentation of the issue area "Documentation" does not start with component:`},
		{"the forms' own option", func(s *source) { s.IssueAreas[2].Title = unsureArea }, `the issue area "Not sure" is the forms' own option for no area`},
		{"a title too long for a label", func(s *source) { s.IssueAreas[2].Title = strings.Repeat("é", maxLabelDescription+1) }, "longer than the 100 characters of a label's description"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := validSource()
			src.IssueAreas = slices.Clone(src.IssueAreas)
			tc.change(&src)
			err := validate(src)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("validate: %v, want %q", err, tc.want)
			}
		})
	}
}

func TestATitleOfAsManyCharactersAsALabelDescriptionTakesIsValid(t *testing.T) {
	src := validSource()
	src.IssueAreas[2].Title = strings.Repeat("é", maxLabelDescription)
	if err := validate(src); err != nil {
		t.Errorf("validate: %v", err)
	}
}

func TestComponentsJSONThatIsNoJSONIsRefused(t *testing.T) {
	_, err := loadAreas(fstest.MapFS{manifest.File: &fstest.MapFile{Data: []byte("{")}})
	if err == nil || !strings.Contains(err.Error(), "parse "+manifest.File) {
		t.Errorf("loadAreas: %v, want a parse error naming %s", err, manifest.File)
	}
}

func TestEveryAreaGetsALabelCommandWithItsTitleAsDescription(t *testing.T) {
	areas := validSource().IssueAreas
	got := labelCommands(areas)
	if len(got) != len(areas) {
		t.Fatalf("%d commands for %d areas", len(got), len(areas))
	}
	want := []string{"gh", "label", "create", "component:lib", "--color", labelColor, "--description", "Libraries", "--force"}
	if !slices.Equal(got[1], want) {
		t.Errorf("command %q, want %q", got[1], want)
	}
}

func TestShellWordsQuoteWhatAShellWouldSplit(t *testing.T) {
	got := shellWords([]string{"gh", "component:shell", "Shell: bar, OSD", "it's", ""})
	if want := `gh component:shell 'Shell: bar, OSD' 'it'\''s' ''`; got != want {
		t.Errorf("shellWords %s, want %s", got, want)
	}
}

func TestCheckAndLabelsTogetherAreAUsageError(t *testing.T) {
	for _, args := range [][]string{{"-check", "-labels"}, {"extra"}} {
		var out strings.Builder
		if err := run(args, &out); err == nil || !strings.Contains(err.Error(), "usage") || out.Len() != 0 {
			t.Errorf("run %q: %v, printed %q", args, err, out.String())
		}
	}
}

func prLabelerTree(labels ...string) fstest.MapFS {
	var config strings.Builder
	for _, label := range labels {
		config.WriteString(strconv.Quote(label) + ":\n    - changed-files:\n          - any-glob-to-any-file: \"x/**\"\n")
	}
	return fstest.MapFS{prLabeler: &fstest.MapFile{Data: []byte(config.String())}}
}

func TestThePullRequestLabelerMayGiveTheAreasLabelsAndOthersOfItsOwn(t *testing.T) {
	tree := prLabelerTree("component:shell", "component:lib", "component:docs", "ci")
	if err := checkPRLabeler(tree, validSource().IssueAreas); err != nil {
		t.Errorf("checkPRLabeler: %v", err)
	}
}

func TestThePullRequestLabelerMustGiveExactlyTheAreasLabels(t *testing.T) {
	tree := prLabelerTree("component:shell", "component:lib", "component:desktop", "ci")
	err := checkPRLabeler(tree, validSource().IssueAreas)
	for _, want := range []string{
		prLabeler + " gives pull requests component:desktop, which no issue area of " + manifest.File + " has",
		prLabeler + " gives no pull request component:docs, the label of an issue area of " + manifest.File,
	} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("checkPRLabeler: %v, want %q", err, want)
		}
	}
}
