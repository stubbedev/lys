package config

import (
	"slices"
	"strings"
)

// schemaDocEntry is one description of the generated schemaDocs.
type schemaDocEntry struct{ key, text string }

// schemaDoc is the description under key, "" for none.
func schemaDoc(key string) string {
	i, ok := slices.BinarySearchFunc(schemaDocs[:], key, func(e schemaDocEntry, key string) int { return strings.Compare(e.key, key) })
	if !ok {
		return ""
	}
	return schemaDocs[i].text
}
