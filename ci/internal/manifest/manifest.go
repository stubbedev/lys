// Package manifest finds the list of the repository's components, which
// each CI tool reads the part of that it works on.
package manifest

import (
	"fmt"
	"io/fs"
)

// File is the list, under the module root.
const File = "ci/components.json"

// Read is the list as tree has it.
func Read(tree fs.FS) ([]byte, error) {
	data, err := fs.ReadFile(tree, File)
	if err != nil {
		return nil, fmt.Errorf("read the components: %w", err)
	}
	return data, nil
}
