// Command reference writes what is said of the operations elsewhere than in
// their declarations: the reference of lysctl in the manual,
// docs/ctl/reference, a page for each noun with what help and the manual page
// show and the fields of the JSON results, and a page of the commands that
// lysctl took over; the page of the tools that lys-mcp makes of them; and the
// names of those tools, for the settings app. With -check it fails where a
// file differs from what it would write.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/lys/ctl/cli"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/identity"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/ops"
	"github.com/stubbedev/lys/desktop/formercommand"
	"github.com/stubbedev/lys/lib/atomicfile"
	"github.com/stubbedev/lys/lib/srcroot"
	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/mcp/toollist"
)

const (
	manual = "docs"
	pages  = "/ctl/reference/"
	tools  = "docs/mcp/tools.md"
)

// referenceDir holds nothing but written pages.
var referenceDir = path.Join(manual, pages)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "reference:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	flags := flag.NewFlagSet("reference", flag.ContinueOnError)
	check := flags.Bool("check", false, "fail where a file differs from what the operations declare, instead of writing it")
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
	want := written()
	stale, err := staleFiles(root, want)
	if err != nil {
		return err
	}
	if !*check {
		return write(root, want, stale)
	}
	if len(stale) > 0 {
		return fmt.Errorf("%s do not match what the operations declare: run just ctl::reference", strings.Join(stale, ", "))
	}
	return nil
}

// written is every file this writes, by its path in the source tree.
func written() map[string][]byte {
	nouns := ops.Nouns(dial.New())
	files := map[string][]byte{path.Join(referenceDir, formerPage+".md"): former(formercommand.Commands, formercommand.Renames, formercommand.WithoutSuccessor)}
	for name, page := range cli.Reference(cli.Program{Name: identity.Name, Summary: identity.Summary, Nouns: nouns, Words: locale.English()}, pages) {
		files[path.Join(referenceDir, name)] = page
	}
	groups := mcp.NounGroups(nouns, os.Getenv)
	files[tools] = toolPage(groups)
	files[toollist.File] = toollist.Format(toolNames(groups))
	return files
}

// staleFiles is the files under root that differ from want, those that are
// missing and those in referenceDir that want has not among them, sorted.
func staleFiles(root string, want map[string][]byte) ([]string, error) {
	pages, err := os.ReadDir(filepath.Join(root, referenceDir))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("read the pages: %w", err)
	}
	var stale []string
	for _, page := range pages {
		if name := path.Join(referenceDir, page.Name()); want[name] == nil {
			stale = append(stale, name)
		}
	}
	for name, content := range want {
		have, err := os.ReadFile(filepath.Join(root, name)) //nolint:gosec // a file of the tree this writes
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("read what was written: %w", err)
		}
		if err != nil || !bytes.Equal(have, content) {
			stale = append(stale, name)
		}
	}
	slices.Sort(stale)
	return stale, nil
}

func write(root string, want map[string][]byte, stale []string) error {
	for _, name := range stale {
		file := filepath.Join(root, name)
		content, wanted := want[name]
		if !wanted {
			if err := os.Remove(file); err != nil {
				return fmt.Errorf("remove the page of a noun that is gone: %w", err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil { //nolint:gosec // the source tree
			return fmt.Errorf("write the files: %w", err)
		}
		if err := atomicfile.WriteFile(file, content, 0o644); err != nil {
			return err
		}
	}
	return nil
}
