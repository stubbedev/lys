// Command literals holds the tree to one declaration of every literal that
// names a fact: a bus name, an environment variable, a path, a media type, an
// icon or a program is a constant that one package exports and every other
// imports, and no constant is declared in two packages.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/stubbedev/lys/lib/srcroot"
)

func main() {
	if err := run(os.Args[1:], os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "literals:", err)
		os.Exit(1)
	}
}

func run(args []string, stderr io.Writer) error {
	if len(args) > 0 {
		return errors.New("usage: literals")
	}
	root, module, err := srcroot.Module(".")
	if err != nil {
		return err
	}
	text, err := os.ReadFile(filepath.Join(root, allowlistFile)) //nolint:gosec // a list of this repository
	if err != nil {
		return fmt.Errorf("read %s: %w", allowlistFile, err)
	}
	allowed, err := parse(text)
	if err != nil {
		return err
	}
	if err := allowed.check(); err != nil {
		return err
	}
	found, err := scan(os.DirFS(root), module)
	if err != nil {
		return err
	}
	problems := check(judgeAll(found), allowed)
	for _, p := range problems {
		if _, err := fmt.Fprintln(stderr, p); err != nil {
			return fmt.Errorf("print %q: %w", p, err)
		}
	}
	if len(problems) > 0 {
		return fmt.Errorf("%d literals are declared elsewhere, or %s is out of date", len(problems), allowlistFile)
	}
	return nil
}
