// Command appicons writes the icons of the desktop's parts to the manual and
// to the packages that install them, and with -check fails while one differs.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

func main() {
	check := flag.Bool("check", false, "fail while an icon differs instead of writing it")
	flag.Parse()
	act := write
	if *check {
		act = verify
	}
	if err := each(".", act); err != nil {
		fmt.Fprintln(os.Stderr, "appicons:", err)
		os.Exit(1)
	}
}

func each(root string, act func(path, svg string) error) error {
	var errs []error
	for _, i := range icons {
		for _, path := range i.paths() {
			errs = append(errs, act(filepath.Join(root, path), i.svg()))
		}
	}
	return errors.Join(errs...)
}

func write(path, svg string) error {
	return os.WriteFile(path, []byte(svg), 0o644) //nolint:gosec // an icon anyone may read, at a path of the table
}

func verify(path, svg string) error {
	got, err := os.ReadFile(path) //nolint:gosec // a path of the table
	if err != nil {
		return err
	}
	if string(got) != svg {
		return fmt.Errorf("%s differs from ci/appicons: run go run ./ci/appicons", path)
	}
	return nil
}
