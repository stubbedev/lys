// Command reference writes the reference of lysctl in the manual,
// docs/ctl/reference, a page for each noun: what help and the manual page
// show, and the fields of the JSON results; and a page of the commands that
// lysctl took over. With -check it fails where a
// page differs from what it would write.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/lys/ctl/cli"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/identity"
	"github.com/stubbedev/lys/ctl/ops"
	"github.com/stubbedev/lys/desktop/formercommand"
	"github.com/stubbedev/lys/lib/atomicfile"
	"github.com/stubbedev/lys/lib/srcroot"
)

const (
	manual = "docs"
	pages  = "/ctl/reference/"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "reference:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	flags := flag.NewFlagSet("reference", flag.ContinueOnError)
	check := flags.Bool("check", false, "fail where a page differs from what lysctl declares, instead of writing it")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("usage: reference [-check]")
	}
	root, _, err := srcroot.Module(".")
	if err != nil {
		return err
	}
	dir := filepath.Join(root, manual, filepath.FromSlash(pages))
	want := cli.Reference(cli.Program{Name: identity.Name, Summary: identity.Summary, Nouns: ops.Nouns(dial.New())}, pages)
	want[formerPage+".md"] = former(formercommand.Commands, formercommand.WithoutSuccessor)
	stale, err := stalePages(dir, want)
	if err != nil {
		return err
	}
	if !*check {
		return write(dir, want, stale)
	}
	if len(stale) > 0 {
		return fmt.Errorf("%s in %s do not match what lysctl declares: run just ctl::reference", strings.Join(stale, ", "), dir)
	}
	return nil
}

// stalePages is the names of the pages that differ between dir and want,
// those that only one of them has among them, sorted.
func stalePages(dir string, want map[string][]byte) ([]string, error) {
	have := map[string][]byte{}
	files, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read the pages: %w", err)
	}
	for _, file := range files {
		if have[file.Name()], err = os.ReadFile(filepath.Join(dir, file.Name())); err != nil { //nolint:gosec // a page of the tree this writes
			return nil, fmt.Errorf("read a page: %w", err)
		}
	}
	all := maps.Clone(have)
	maps.Copy(all, want)
	return slices.DeleteFunc(slices.Sorted(maps.Keys(all)), func(name string) bool {
		written, isWritten := have[name]
		wanted, isWanted := want[name]
		return isWritten && isWanted && bytes.Equal(written, wanted)
	}), nil
}

func write(dir string, want map[string][]byte, stale []string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil { //nolint:gosec // the docs tree
		return fmt.Errorf("write the pages: %w", err)
	}
	for _, name := range stale {
		path := filepath.Join(dir, name)
		page, wanted := want[name]
		if !wanted {
			if err := os.Remove(path); err != nil {
				return fmt.Errorf("remove the page of a noun that is gone: %w", err)
			}
			continue
		}
		if err := atomicfile.WriteFile(path, page, 0o644); err != nil {
			return err
		}
	}
	return nil
}
