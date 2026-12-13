package main

import (
	"fmt"
	"os"

	"github.com/stubbedev/lys/desktop/config"
)

// loadUserConfig is the CLI's one-shot config load: the user's
// config directory with its config and runtime layers, diagnostics on
// stderr, no watcher.
func loadUserConfig() (*config.Service, error) {
	dir, err := config.Dir(os.Getenv)
	if err != nil {
		return nil, fmt.Errorf("failed to load config: %w", err)
	}
	return config.Load(dir, config.StderrDiagnostics), nil
}
