// Command configref writes what the config types generate for the
// repository: the config reference of the manual and the JSON Schema that
// lys-shell embeds.
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/settingslocale"
	"github.com/stubbedev/lys/lib/atomicfile"
	"github.com/stubbedev/lys/lib/srcroot"
	"github.com/stubbedev/lys/shell/internal/configdocs"
	"github.com/stubbedev/lys/shell/schema"
)

func main() {
	if err := run("."); err != nil {
		fmt.Fprintln(os.Stderr, "configref:", err)
		os.Exit(1)
	}
}

// run writes the pages and the schema of the source tree dir is in.
func run(dir string) error {
	root, _, err := srcroot.Module(dir)
	if err != nil {
		return err
	}
	if err := configdocs.Generate(filepath.Join(root, configdocs.Dir)); err != nil {
		return err
	}
	return atomicfile.WriteFile(filepath.Join(root, schema.File), []byte(config.GenerateSchema(settingslocale.English)), 0o644)
}
