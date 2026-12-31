package config

import (
	"strings"
)

// pathKey escapes key for use as one segment of an sjson/gjson path.
func pathKey(key string) string {
	var b strings.Builder
	for _, r := range key {
		switch r {
		case '.', '*', '?', '\\', '|', '#', '@':
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// RecentModelsPath is the config path of the recent-models list for a
// model type.
func RecentModelsPath(modelType SelectedModelType) string {
	return "recent_models." + pathKey(string(modelType))
}
