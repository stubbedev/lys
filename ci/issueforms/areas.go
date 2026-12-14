package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"
)

const componentsFile = "ci/components.json"

// unsureArea is the dropdown's last option, for an issue its author cannot
// place: it names no area and the labeler adds no label for it.
const unsureArea = "Not sure"

// maxLabelDescription is the most characters GitHub takes in a label's
// description, which an area's title becomes.
const maxLabelDescription = 100

// area is one entry of the issue forms' area dropdown: the title the forms
// show, the label the labeler adds for it, and the components of
// componentsFile its issues are about.
type area struct {
	Title      string   `json:"title"`
	Label      string   `json:"label"`
	Components []string `json:"components"`
}

type component struct {
	Gates []string `json:"gates"`
}

type source struct {
	Components map[string]component `json:"components"`
	IssueAreas []area               `json:"issue-areas"`
}

// loadAreas reads the issue areas of componentsFile, refusing a list that
// leaves a component with gates out, places one in two areas, names one
// that does not exist, or repeats a title or a label.
func loadAreas(tree fs.FS) ([]area, error) {
	data, err := fs.ReadFile(tree, componentsFile)
	if err != nil {
		return nil, fmt.Errorf("read the components: %w", err)
	}
	var src source
	if err := json.Unmarshal(data, &src); err != nil {
		return nil, fmt.Errorf("parse %s: %w", componentsFile, err)
	}
	if err := validate(src); err != nil {
		return nil, fmt.Errorf("%s: %w", componentsFile, err)
	}
	return src.IssueAreas, nil
}

func validate(src source) error {
	var errs []error
	if len(src.IssueAreas) == 0 {
		errs = append(errs, errors.New("issue-areas is empty"))
	}
	titles := map[string]bool{}
	labels := map[string]bool{}
	placed := map[string]string{}
	for _, a := range src.IssueAreas {
		switch {
		case a.Title == "":
			errs = append(errs, fmt.Errorf("the issue area labelled %q has no title", a.Label))
		case a.Title == unsureArea:
			errs = append(errs, fmt.Errorf("the issue area %q is the forms' own option for no area", a.Title))
		case len([]rune(a.Title)) > maxLabelDescription:
			errs = append(errs, fmt.Errorf("the issue area %q is longer than the %d characters of a label's description", a.Title, maxLabelDescription))
		case titles[a.Title]:
			errs = append(errs, fmt.Errorf("the issue area %q is listed twice", a.Title))
		}
		titles[a.Title] = true
		switch {
		case a.Label == "":
			errs = append(errs, fmt.Errorf("the issue area %q has no label", a.Title))
		case !strings.HasPrefix(a.Label, labelPrefix):
			errs = append(errs, fmt.Errorf("the label %s of the issue area %q does not start with %s", a.Label, a.Title, labelPrefix))
		case labels[a.Label]:
			errs = append(errs, fmt.Errorf("the label %s is given to two issue areas", a.Label))
		}
		labels[a.Label] = true
		for _, name := range a.Components {
			if _, ok := src.Components[name]; !ok {
				errs = append(errs, fmt.Errorf("the issue area %q names %s, which is no component", a.Title, name))
				continue
			}
			if other, ok := placed[name]; ok {
				errs = append(errs, fmt.Errorf("the component %s is in the issue areas %q and %q", name, other, a.Title))
				continue
			}
			placed[name] = a.Title
		}
	}
	for _, name := range slices.Sorted(maps.Keys(src.Components)) {
		if _, ok := placed[name]; !ok && len(src.Components[name].Gates) > 0 {
			errs = append(errs, fmt.Errorf("the component %s has gates and is in no issue area", name))
		}
	}
	return errors.Join(errs...)
}
