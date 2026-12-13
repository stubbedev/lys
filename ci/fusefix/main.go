// Command fusefix converts every float product that reaches an addition
// or a subtraction to its own type, float64(x*y) + z, so the arm64
// compiler cannot fuse the two into an FMA that rounds once where amd64
// rounds twice. It reads the packages the patterns name as no-fused
// compiles them, for linux/arm64 without cgo and without tests, and
// rewrites their files in place. With -check it changes nothing and
// fails, naming each product, where it would rewrite one.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/stubbedev/lys/lib/atomicfile"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "fusefix:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("fusefix", flag.ContinueOnError)
	check := flags.Bool("check", false, "fail, naming each product, where a file would change, instead of rewriting it")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() == 0 {
		return errors.New("usage: fusefix [-check] <package patterns>")
	}
	pkgs, err := load(flags.Args())
	if err != nil {
		return err
	}
	var pending int
	for _, pkg := range pkgs {
		files, err := fixPackage(pkg)
		if err != nil {
			return err
		}
		for _, f := range files {
			if *check {
				for _, s := range f.sites {
					fmt.Fprintln(stdout, s)
				}
				pending += len(f.sites)
				continue
			}
			if err := atomicfile.WriteFile(f.file.path, f.src, f.file.perm); err != nil {
				return fmt.Errorf("write %s: %w", f.file.path, err)
			}
		}
	}
	if pending > 0 {
		return fmt.Errorf("%d float products reach an addition or subtraction unrounded, which the arm64 compiler may fuse into an FMA: run just fmt", pending)
	}
	return nil
}
