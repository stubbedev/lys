package main

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/stubbedev/lys/ci/internal/manifest"
)

// prLabeler is actions/labeler's configuration, which gives pull requests
// the labels of the areas their files belong to.
const prLabeler = ".github/labeler.yml"

// checkPRLabeler fails unless the labels of labelPrefix that prLabeler in
// tree gives pull requests are exactly the areas' labels.
func checkPRLabeler(tree fs.FS, areas []area) error {
	data, err := fs.ReadFile(tree, prLabeler)
	if err != nil {
		return fmt.Errorf("read the pull request labels: %w", err)
	}
	var rules map[string]yaml.Node
	if err := yaml.Unmarshal(data, &rules); err != nil {
		return fmt.Errorf("parse %s: %w", prLabeler, err)
	}
	given := map[string]bool{}
	for label := range rules {
		if strings.HasPrefix(label, labelPrefix) {
			given[label] = true
		}
	}
	wanted := map[string]bool{}
	for _, a := range areas {
		wanted[a.Label] = true
	}
	var errs []error
	for _, label := range slices.Sorted(maps.Keys(given)) {
		if !wanted[label] {
			errs = append(errs, fmt.Errorf("%s gives pull requests %s, which no issue area of %s has", prLabeler, label, manifest.File))
		}
	}
	for _, label := range slices.Sorted(maps.Keys(wanted)) {
		if !given[label] {
			errs = append(errs, fmt.Errorf("%s gives no pull request %s, the label of an issue area of %s", prLabeler, label, manifest.File))
		}
	}
	return errors.Join(errs...)
}
