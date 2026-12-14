package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/stubbedev/lys/lib/srcroot"
)

const configName = ".golangci.yml"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "formatters:", err)
		os.Exit(1)
	}
}

func run() error {
	root, module, err := srcroot.Module(".")
	if err != nil {
		return err
	}
	paths, err := filepath.Glob(filepath.Join(root, "*", configName))
	if err != nil {
		return fmt.Errorf("list the components' %s: %w", configName, err)
	}
	configs := make(map[string][]byte, len(paths))
	for _, path := range paths {
		src, err := os.ReadFile(path) //nolint:gosec // a component's lint config below the module root
		if err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}
		configs[filepath.Base(filepath.Dir(path))] = src
	}
	return disagreement(module, configs)
}
