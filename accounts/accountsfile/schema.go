package accountsfile

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"

	"github.com/stubbedev/lys/lib/atomicfile"
	"github.com/stubbedev/lys/lib/typeschema"
)

const (
	// SchemaName is the schema's file beside the accounts.
	SchemaName = "accounts.schema.json"
	// schemaLine is how an editor finds the schema.
	schemaLine = "# yaml-language-server: $schema=./" + SchemaName + "\n"
	schemaID   = "https://github.com/stubbedev/lys/blob/main/accounts/schema/" + SchemaName
)

// Schema is the JSON Schema of the file.
func Schema() ([]byte, error) {
	schema, _ := typeschema.Object(reflect.TypeFor[rawConfig](), "yaml")
	schema["$schema"], schema["$id"] = typeschema.Dialect, schemaID
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(schema); err != nil {
		return nil, fmt.Errorf("write the schema of the accounts: %w", err)
	}
	return out.Bytes(), nil
}

// KeepSchema has the schema beside the file for an editor.
func (s Store) KeepSchema() error {
	schema, err := Schema()
	if err != nil {
		return err
	}
	path := filepath.Join(filepath.Dir(s.File), SchemaName)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := atomicfile.Keep(path, string(schema), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}
