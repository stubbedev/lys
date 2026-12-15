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
	root, _, err := srcroot.Module(".")
	if err != nil {
		return err
	}
	components, err := filepath.Glob(filepath.Join(root, "*", configName))
	if err != nil {
		return fmt.Errorf("list the components' %s: %w", configName, err)
	}
	paths := append([]string{filepath.Join(root, configName)}, components...)
	configs := make(map[string][]byte, len(paths))
	for _, path := range paths {
		src, err := os.ReadFile(path) //nolint:gosec // a lint config below the module root
		if err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}
		name, err := filepath.Rel(root, path)
		if err != nil {
			return fmt.Errorf("name %s: %w", path, err)
		}
		configs[name] = src
	}
	return disagreement(configs)
}
