// Command issueforms writes the issue forms' area dropdown and the
// labeler's map from each area to its label from the issue-areas of
// ci/components.json, through the templates it embeds, once the
// pull request labeler gives exactly the areas' labels. With -check it
// fails where a written file differs from what it would write; with
// -labels it prints the gh commands that create each area's label.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/lys/ci/internal/manifest"
	"github.com/stubbedev/lys/lib/atomicfile"
	"github.com/stubbedev/lys/lib/srcroot"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "issueforms:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("issueforms", flag.ContinueOnError)
	check := flags.Bool("check", false, "fail where a written file differs from what "+manifest.File+" gives, instead of writing it")
	labels := flags.Bool("labels", false, "print the gh commands that create each issue area's label, instead of writing the files")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || (*check && *labels) {
		return errors.New("usage: issueforms [-check | -labels]")
	}
	root, _, err := srcroot.Module(".")
	if err != nil {
		return err
	}
	tree := os.DirFS(root)
	areas, err := loadAreas(tree)
	if err != nil {
		return err
	}
	if err := checkPRLabeler(tree, areas); err != nil {
		return err
	}
	if *labels {
		for _, argv := range labelCommands(areas) {
			if _, err := fmt.Fprintln(stdout, shellWords(argv)); err != nil {
				return fmt.Errorf("print the label commands: %w", err)
			}
		}
		return nil
	}
	files, err := render(areas)
	if err != nil {
		return err
	}
	if *check {
		if names := stale(tree, files); len(names) > 0 {
			return fmt.Errorf("%s do not match the issue-areas of %s: run just issue-forms", strings.Join(names, ", "), manifest.File)
		}
		return nil
	}
	for _, name := range sortedKeys(files) {
		if err := atomicfile.WriteFile(filepath.Join(root, name), files[name], 0o644); err != nil {
			return err
		}
	}
	return nil
}

func sortedKeys[V any](m map[string]V) []string {
	return slices.Sorted(maps.Keys(m))
}
