// Command literals holds the tree to one declaration of every literal that
// names a fact: a bus name, an environment variable, a path, a media type, an
// icon or a program is a constant that one package exports and every other
// imports, and no constant is declared in two packages.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/stubbedev/lys/lib/atomicfile"
	"github.com/stubbedev/lys/lib/srcroot"
)

const shrinkCommand = "`just literals-shrink` takes it off the list"

func main() {
	if err := run(os.Args[1:], os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "literals:", err)
		os.Exit(1)
	}
}

func run(args []string, stderr io.Writer) error {
	flags := flag.NewFlagSet("literals", flag.ContinueOnError)
	shrink := flags.Bool("shrink", false, "take what the tree no longer writes out off "+backlogFile)
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return errors.New("usage: literals [-shrink]")
	}
	root, module, err := srcroot.Module(".")
	if err != nil {
		return err
	}
	allowed, err := read[allowlist](root, allowlistFile)
	if err != nil {
		return err
	}
	if err := allowed.check(); err != nil {
		return err
	}
	old, err := read[backlog](root, backlogFile)
	if err != nil {
		return err
	}
	found, err := scan(os.DirFS(root), module)
	if err != nil {
		return err
	}
	findings := judgeAll(found)
	if *shrink {
		old = old.shrunk(allowed.owed(findings))
		text, err := old.text()
		if err != nil {
			return err
		}
		if err := atomicfile.WriteFile(filepath.Join(root, backlogFile), text, 0o644); err != nil {
			return fmt.Errorf("write the shrunk list: %w", err)
		}
	}
	problems := check(findings, allowed, old)
	for _, p := range problems {
		if _, err := fmt.Fprintln(stderr, p); err != nil {
			return fmt.Errorf("print %q: %w", p, err)
		}
	}
	if len(problems) > 0 {
		return fmt.Errorf("%d literals are declared elsewhere, or their lists are out of date", len(problems))
	}
	return nil
}

func read[T any](root, name string) (T, error) {
	text, err := os.ReadFile(filepath.Join(root, name)) //nolint:gosec // a list of this repository
	if err != nil {
		var none T
		return none, fmt.Errorf("read %s: %w", name, err)
	}
	return parse[T](name, text)
}
